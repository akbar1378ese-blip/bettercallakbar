package tgbot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/util/netsafe"
)

const (
	telegramAPIResolveTimeout    = 4 * time.Second
	telegramAPISystemLookupLimit = 2 * time.Second
	telegramAPIDialTimeout       = 10 * time.Second
	telegramAPIPerAddressTimeout = 4 * time.Second
	telegramAPIDoHCacheTTL       = 5 * time.Minute
)

type dohEndpoint struct {
	url      string
	dialAddr string
}

var defaultDoHEndpoints = []dohEndpoint{
	{url: "https://cloudflare-dns.com/dns-query", dialAddr: "1.1.1.1:443"},
	{url: "https://cloudflare-dns.com/dns-query", dialAddr: "1.0.0.1:443"},
	{url: "https://dns.google/resolve", dialAddr: "8.8.8.8:443"},
	{url: "https://dns.google/resolve", dialAddr: "8.8.4.4:443"},
}

type dohCacheEntry struct {
	ips     []net.IP
	expires time.Time
}

/*
telegramAPIDialer dials Telegram API endpoints directly. System DNS results
are used when they are public and reachable; when the resolver returns a
private or hijacked address or the direct connection fails, it falls back to
public DNS over HTTPS. TLS SNI remains the original hostname because fasthttp
performs the TLS handshake on top of the returned connection.
*/
type telegramAPIDialer struct {
	systemLookup func(ctx context.Context, host string) ([]net.IPAddr, error)
	dohLookup    func(ctx context.Context, host string) ([]net.IP, error)
	dialContext  func(ctx context.Context, network, addr string) (net.Conn, error)
	timeout      time.Duration

	mu    sync.Mutex
	cache map[string]dohCacheEntry
}

func newTelegramAPIDialer() *telegramAPIDialer {
	d := &net.Dialer{Timeout: telegramAPIPerAddressTimeout, KeepAlive: 30 * time.Second}
	return &telegramAPIDialer{
		systemLookup: func(ctx context.Context, host string) ([]net.IPAddr, error) {
			return net.DefaultResolver.LookupIPAddr(ctx, host)
		},
		dohLookup:   lookupViaPublicDoH,
		dialContext: d.DialContext,
		timeout:     telegramAPIDialTimeout,
		cache:       make(map[string]dohCacheEntry),
	}
}

func (d *telegramAPIDialer) Dial(addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return d.dialContext(context.Background(), "tcp", addr)
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		ctx, cancel := context.WithTimeout(context.Background(), telegramAPIPerAddressTimeout)
		defer cancel()
		return d.dialContext(ctx, "tcp", addr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), d.timeout)
	defer cancel()

	var (
		lastErr    error
		triedAddrs []string
	)

	dialCandidates := func(ips []net.IP) (net.Conn, bool) {
		for _, ip := range ips {
			if ip == nil || netsafe.IsBlockedIP(ip) {
				continue
			}
			target := net.JoinHostPort(ip.String(), port)
			if containsString(triedAddrs, target) {
				continue
			}
			triedAddrs = append(triedAddrs, target)
			attemptCtx, attemptCancel := context.WithTimeout(ctx, telegramAPIPerAddressTimeout)
			conn, dialErr := d.dialContext(attemptCtx, "tcp", target)
			attemptCancel()
			if dialErr == nil {
				return conn, true
			}
			lastErr = dialErr
		}
		return nil, false
	}

	sysCtx, sysCancel := context.WithTimeout(ctx, telegramAPISystemLookupLimit)
	sysIPs, sysErr := d.systemLookup(sysCtx, host)
	sysCancel()
	if sysErr == nil {
		if conn, ok := dialCandidates(ipAddrsToIPs(sysIPs)); ok {
			return conn, nil
		}
	}

	ips, dohErr := d.cachedDoHLookup(ctx, host)
	if len(ips) > 0 {
		if conn, ok := dialCandidates(ips); ok {
			return conn, nil
		}
	}

	if lastErr != nil {
		return nil, fmt.Errorf("dial %s failed (tried %s): %w", addr, strings.Join(triedAddrs, ", "), lastErr)
	}
	if sysErr != nil && dohErr != nil {
		return nil, fmt.Errorf("resolve %s failed: system DNS: %v; DoH: %w", host, sysErr, dohErr)
	}
	if dohErr != nil {
		return nil, fmt.Errorf("resolve %s via DoH failed: %w", host, dohErr)
	}
	return nil, fmt.Errorf("resolve %s returned no public address", host)
}

func ipAddrsToIPs(in []net.IPAddr) []net.IP {
	out := make([]net.IP, 0, len(in))
	for _, a := range in {
		out = append(out, a.IP)
	}
	return out
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func (d *telegramAPIDialer) cachedDoHLookup(ctx context.Context, host string) ([]net.IP, error) {
	now := time.Now()
	d.mu.Lock()
	entry, ok := d.cache[host]
	d.mu.Unlock()
	if ok && now.Before(entry.expires) && len(entry.ips) > 0 {
		return entry.ips, nil
	}

	ips, err := d.dohLookup(ctx, host)
	if err != nil {
		return nil, err
	}
	public := make([]net.IP, 0, len(ips))
	for _, ip := range ips {
		if ip != nil && !netsafe.IsBlockedIP(ip) {
			public = append(public, ip)
		}
	}
	if len(public) == 0 {
		return nil, fmt.Errorf("no public A records for %s", host)
	}
	d.mu.Lock()
	d.cache[host] = dohCacheEntry{ips: public, expires: time.Now().Add(telegramAPIDoHCacheTTL)}
	d.mu.Unlock()
	return public, nil
}

type dohJSONResponse struct {
	Status int `json:"Status"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

/*
lookupViaPublicDoH queries all configured DoH resolvers concurrently and
returns the first non-empty set of public A records. AAAA is attempted only
if no resolver returns an IPv4 answer.
*/
func lookupViaPublicDoH(parent context.Context, host string) ([]net.IP, error) {
	ctx, cancel := context.WithTimeout(parent, telegramAPIResolveTimeout)
	defer cancel()

	ips, err := queryDoHAll(ctx, host, "A")
	if len(ips) > 0 {
		return ips, nil
	}
	aaaa, aaaaErr := queryDoHAll(ctx, host, "AAAA")
	if len(aaaa) > 0 {
		return aaaa, nil
	}
	if err == nil {
		err = aaaaErr
	}
	if err == nil {
		err = fmt.Errorf("DoH returned no records for %s", host)
	}
	return nil, err
}

func queryDoHAll(ctx context.Context, host, qtype string) ([]net.IP, error) {
	type result struct {
		ips []net.IP
		err error
	}
	results := make(chan result, len(defaultDoHEndpoints))
	for _, endpoint := range defaultDoHEndpoints {
		go func(ep dohEndpoint) {
			ips, err := queryDoH(ctx, ep, host, qtype)
			results <- result{ips: ips, err: err}
		}(endpoint)
	}

	var lastErr error
	var ips []net.IP
	for range defaultDoHEndpoints {
		res := <-results
		if len(res.ips) > 0 {
			ips = append(ips, res.ips...)
			return dedupeIPs(ips), nil
		}
		if res.err != nil && lastErr == nil {
			lastErr = res.err
		}
	}
	return nil, lastErr
}

func queryDoH(ctx context.Context, endpoint dohEndpoint, host, qtype string) ([]net.IP, error) {
	queryURL := endpoint.url + "?name=" + host + "&type=" + qtype
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, queryURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")

	transport := &http.Transport{
		Proxy:               nil,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 3 * time.Second,
		DialContext: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			d := &net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(dialCtx, network, endpoint.dialAddr)
		},
	}
	client := &http.Client{Transport: transport, Timeout: telegramAPIResolveTimeout}
	defer transport.CloseIdleConnections()

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("DoH %s returned HTTP %d", endpoint.dialAddr, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var parsed dohJSONResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode DoH response: %w", err)
	}
	if parsed.Status != 0 {
		return nil, fmt.Errorf("DoH %s returned status %d", endpoint.dialAddr, parsed.Status)
	}
	ips := make([]net.IP, 0, len(parsed.Answer))
	for _, answer := range parsed.Answer {
		if answer.Type != 1 && answer.Type != 28 {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(answer.Data))
		if ip != nil && !netsafe.IsBlockedIP(ip) {
			ips = append(ips, ip)
		}
	}
	return dedupeIPs(ips), nil
}

func dedupeIPs(ips []net.IP) []net.IP {
	seen := make(map[string]struct{}, len(ips))
	out := make([]net.IP, 0, len(ips))
	for _, ip := range ips {
		if ip == nil {
			continue
		}
		key := ip.String()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, ip)
	}
	return out
}
