package tgbot

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestDialer(record *[]string, peerClose *[]net.Conn) *telegramAPIDialer {
	return &telegramAPIDialer{
		timeout: 2 * time.Second,
		dialContext: func(_ context.Context, _ string, addr string) (net.Conn, error) {
			*record = append(*record, addr)
			client, peer := net.Pipe()
			*peerClose = append(*peerClose, peer)
			return client, nil
		},
		cache: make(map[string]dohCacheEntry),
	}
}

func TestTelegramAPIDialerSkipsPoisonedSystemDNSAndUsesDoH(t *testing.T) {
	var dialed []string
	var peers []net.Conn
	d := newTestDialer(&dialed, &peers)
	defer func() {
		for _, peer := range peers {
			_ = peer.Close()
		}
	}()
	d.systemLookup = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("10.10.34.35")}}, nil
	}
	var dohCalls int
	d.dohLookup = func(_ context.Context, _ string) ([]net.IP, error) {
		dohCalls++
		return []net.IP{net.ParseIP("149.154.167.220")}, nil
	}

	conn, err := d.Dial("api.telegram.org:443")
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	_ = conn.Close()
	if dohCalls != 1 {
		t.Fatalf("expected one DoH lookup, got %d", dohCalls)
	}
	if len(dialed) != 1 || dialed[0] != "149.154.167.220:443" {
		t.Fatalf("expected dial to DoH address, got %v", dialed)
	}
}

func TestTelegramAPIDialerPrefersWorkingPublicSystemDNS(t *testing.T) {
	var dialed []string
	var peers []net.Conn
	d := newTestDialer(&dialed, &peers)
	defer func() {
		for _, peer := range peers {
			_ = peer.Close()
		}
	}()
	d.systemLookup = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("149.154.167.220")}}, nil
	}
	d.dohLookup = func(_ context.Context, _ string) ([]net.IP, error) {
		t.Fatal("DoH must not be used when public system DNS works")
		return nil, nil
	}

	conn, err := d.Dial("api.telegram.org:443")
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	_ = conn.Close()
	if len(dialed) != 1 || dialed[0] != "149.154.167.220:443" {
		t.Fatalf("expected system address, got %v", dialed)
	}
}

func TestTelegramAPIDialerFallsBackToDoHWhenSystemDialFails(t *testing.T) {
	var dialed []string
	var peers []net.Conn
	d := newTestDialer(&dialed, &peers)
	defer func() {
		for _, peer := range peers {
			_ = peer.Close()
		}
	}()
	d.systemLookup = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("149.154.167.220")}}, nil
	}
	d.dohLookup = func(_ context.Context, _ string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("149.154.167.221")}, nil
	}
	first := true
	d.dialContext = func(_ context.Context, _ string, addr string) (net.Conn, error) {
		dialed = append(dialed, addr)
		if first {
			first = false
			return nil, context.DeadlineExceeded
		}
		client, peer := net.Pipe()
		peers = append(peers, peer)
		return client, nil
	}

	conn, err := d.Dial("api.telegram.org:443")
	if err != nil {
		t.Fatalf("Dial failed: %v", err)
	}
	_ = conn.Close()
	if len(dialed) != 2 || dialed[0] != "149.154.167.220:443" || dialed[1] != "149.154.167.221:443" {
		t.Fatalf("expected system address then DoH fallback, got %v", dialed)
	}
}

func TestTelegramAPIDialerCachesDoHAnswers(t *testing.T) {
	var dialed []string
	var peers []net.Conn
	d := newTestDialer(&dialed, &peers)
	defer func() {
		for _, peer := range peers {
			_ = peer.Close()
		}
	}()
	d.systemLookup = func(_ context.Context, _ string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("10.10.34.35")}}, nil
	}
	var dohCalls atomic.Int32
	d.dohLookup = func(_ context.Context, _ string) ([]net.IP, error) {
		dohCalls.Add(1)
		return []net.IP{net.ParseIP("149.154.167.220")}, nil
	}

	for i := 0; i < 2; i++ {
		conn, err := d.Dial("api.telegram.org:443")
		if err != nil {
			t.Fatalf("Dial #%d failed: %v", i+1, err)
		}
		_ = conn.Close()
	}
	if got := dohCalls.Load(); got != 1 {
		t.Fatalf("expected cached DoH answer after first lookup, got %d lookups", got)
	}
}

func TestQueryDoHParsesJSONAnswersAndFiltersPrivateIPs(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "api.telegram.org" || r.URL.Query().Get("type") != "A" {
			t.Errorf("unexpected DoH query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/dns-json")
		_, _ = w.Write([]byte(`{"Status":0,"Answer":[{"name":"api.telegram.org","type":1,"TTL":60,"data":"10.10.34.35"},{"name":"api.telegram.org","type":1,"TTL":60,"data":"149.154.167.220"},{"name":"api.telegram.org","type":5,"TTL":60,"data":"example.com."}]}`))
	}))
	defer upstream.Close()

	if !strings.HasPrefix(upstream.URL, "http://") {
		t.Fatalf("unexpected test server URL %q", upstream.URL)
	}
	ep := dohEndpoint{url: upstream.URL, dialAddr: upstream.Listener.Addr().String()}
	ips, err := queryDoH(context.Background(), ep, "api.telegram.org", "A")
	if err != nil {
		t.Fatalf("queryDoH failed: %v", err)
	}
	if len(ips) != 1 || ips[0].String() != "149.154.167.220" {
		t.Fatalf("expected only public A record, got %v", ips)
	}
}
