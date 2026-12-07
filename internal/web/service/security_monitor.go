package service

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const (
	securityStateKey     = "securityMonitorState"
	securityStateVersion = 2

	securityRequestWindow = 10 * time.Second
	securityFlagTTL       = 15 * time.Minute
	securityMaxFlagged    = 200

	securityReasonPanelRequest = "panel_request_flood"
	securityReasonConnection   = "connection_flood"
	securityReasonSyn          = "syn_flood"
)

type SecurityConfig struct {
	Enabled               bool `json:"enabled" form:"enabled"`
	AutoBlock             bool `json:"autoBlock" form:"autoBlock"`
	PanelRequestThreshold int  `json:"panelRequestThreshold" form:"panelRequestThreshold"`
	ConnectionThreshold   int  `json:"connectionThreshold" form:"connectionThreshold"`
	SynRecvThreshold      int  `json:"synRecvThreshold" form:"synRecvThreshold"`
}

type SecurityFlaggedIP struct {
	IP              string `json:"ip"`
	Reason          string `json:"reason"`
	RequestCount    int    `json:"requestCount"`
	ConnectionCount int    `json:"connectionCount"`
	SynRecvCount    int    `json:"synRecvCount"`
	RejectedCount   int64  `json:"rejectedCount"`
	FirstSeen       int64  `json:"firstSeen"`
	LastSeen        int64  `json:"lastSeen"`
	Active          bool   `json:"active"`
	Blocked         bool   `json:"blocked"`
}

type SecurityBlockedIP struct {
	IP        string `json:"ip"`
	Reason    string `json:"reason"`
	BlockedAt int64  `json:"blockedAt"`
	Auto      bool   `json:"auto"`
	Backend   string `json:"backend"`
}

type SecuritySnapshot struct {
	Supported             bool                `json:"supported"`
	Privileged            bool                `json:"privileged"`
	FirewallBackend       string              `json:"firewallBackend"`
	Enabled               bool                `json:"enabled"`
	AutoBlock             bool                `json:"autoBlock"`
	PanelRequestThreshold int                 `json:"panelRequestThreshold"`
	ConnectionThreshold   int                 `json:"connectionThreshold"`
	SynRecvThreshold      int                 `json:"synRecvThreshold"`
	RequestWindowSeconds  int                 `json:"requestWindowSeconds"`
	TotalConnections      int                 `json:"totalConnections"`
	SampledAt             int64               `json:"sampledAt"`
	Flagged               []SecurityFlaggedIP `json:"flagged"`
	Blocked               []SecurityBlockedIP `json:"blocked"`
}

type securityState struct {
	Version int                 `json:"version"`
	Config  SecurityConfig      `json:"config"`
	Blocked []SecurityBlockedIP `json:"blocked"`
}

type securityRequestRecord struct {
	windowStart time.Time
	count       int
	rejected    int64
	lastSeen    time.Time
}

type securityFlag struct {
	ip              string
	reason          string
	requestCount    int
	connectionCount int
	synRecvCount    int
	rejectedCount   int64
	firstSeen       time.Time
	lastSeen        time.Time
}

type connectionCount struct {
	Total       int
	Established int
	SynRecv     int
}

type SecurityMonitor struct {
	mu               sync.Mutex
	loaded           bool
	reapplied        bool
	config           SecurityConfig
	firewall         *linuxFirewall
	requests         map[string]*securityRequestRecord
	flags            map[string]*securityFlag
	blocked          map[string]SecurityBlockedIP
	sampledAt        time.Time
	totalConnections int
}

var defaultSecurityMonitor = newSecurityMonitor()

func GetSecurityMonitor() *SecurityMonitor {
	return defaultSecurityMonitor
}

func newSecurityMonitor() *SecurityMonitor {
	return &SecurityMonitor{
		config:   defaultSecurityConfig(),
		requests: make(map[string]*securityRequestRecord),
		flags:    make(map[string]*securityFlag),
		blocked:  make(map[string]SecurityBlockedIP),
	}
}

func defaultSecurityConfig() SecurityConfig {
	return SecurityConfig{
		Enabled:               true,
		AutoBlock:             false,
		PanelRequestThreshold: 240,
		ConnectionThreshold:   120,
		SynRecvThreshold:      60,
	}
}

func normalizeSecurityConfig(cfg SecurityConfig) SecurityConfig {
	def := defaultSecurityConfig()
	if cfg.PanelRequestThreshold < 10 || cfg.PanelRequestThreshold > 100000 {
		cfg.PanelRequestThreshold = def.PanelRequestThreshold
	}
	if cfg.ConnectionThreshold < 5 || cfg.ConnectionThreshold > 100000 {
		cfg.ConnectionThreshold = def.ConnectionThreshold
	}
	if cfg.SynRecvThreshold < 5 || cfg.SynRecvThreshold > 100000 {
		cfg.SynRecvThreshold = def.SynRecvThreshold
	}
	return cfg
}

func (m *SecurityMonitor) ensureLoadedLocked() {
	if m.loaded {
		return
	}
	m.config = defaultSecurityConfig()
	m.firewall = detectLinuxFirewall()

	db := database.GetDB()
	if db == nil {
		return
	}
	m.loaded = true

	var setting model.Setting
	if err := db.Where("key = ?", securityStateKey).First(&setting).Error; err != nil {
		return
	}

	var state securityState
	if err := json.Unmarshal([]byte(setting.Value), &state); err != nil {
		logger.Warning("security: failed to parse persisted state:", err)
		return
	}

	m.config = normalizeSecurityConfig(state.Config)
	if state.Version < securityStateVersion {
		m.config.Enabled = true
	}
	for _, entry := range state.Blocked {
		addr, ok := normalizeSecurityIP(entry.IP)
		if !ok {
			continue
		}
		entry.IP = addr.String()
		m.blocked[entry.IP] = entry
	}
}

func (m *SecurityMonitor) persistLocked() error {
	db := database.GetDB()
	if db == nil {
		return nil
	}

	blocked := make([]SecurityBlockedIP, 0, len(m.blocked))
	for _, entry := range m.blocked {
		blocked = append(blocked, entry)
	}
	sort.Slice(blocked, func(i, j int) bool {
		return blocked[i].BlockedAt < blocked[j].BlockedAt
	})

	payload, err := json.Marshal(securityState{Version: securityStateVersion, Config: m.config, Blocked: blocked})
	if err != nil {
		return err
	}

	var setting model.Setting
	err = db.Where("key = ?", securityStateKey).First(&setting).Error
	if database.IsNotFound(err) {
		return db.Create(&model.Setting{Key: securityStateKey, Value: string(payload)}).Error
	}
	if err != nil {
		return err
	}
	setting.Value = string(payload)
	return db.Save(&setting).Error
}

func (m *SecurityMonitor) AllowRequest(ip string) bool {
	addr, ok := normalizeSecurityIP(ip)
	if !ok {
		return true
	}
	key := addr.String()
	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked()

	if !m.config.Enabled {
		return true
	}

	record := m.requests[key]
	if record == nil || now.Sub(record.windowStart) >= securityRequestWindow {
		record = &securityRequestRecord{windowStart: now}
		m.requests[key] = record
	}
	record.count++
	record.lastSeen = now

	if record.count <= m.config.PanelRequestThreshold {
		return true
	}

	record.rejected++
	m.noteFlagLocked(key, securityReasonPanelRequest, now, func(flag *securityFlag) {
		flag.requestCount = record.count
		flag.rejectedCount = record.rejected
	})
	if m.config.AutoBlock {
		m.autoBlockLocked(key, now)
	}
	return false
}

func (m *SecurityMonitor) Sample() {
	m.mu.Lock()
	m.ensureLoadedLocked()
	enabled := m.config.Enabled
	m.mu.Unlock()

	if !enabled {
		m.mu.Lock()
		m.sampledAt = time.Now()
		m.totalConnections = 0
		m.mu.Unlock()
		return
	}

	stats, total, err := readLinuxConnectionSample()
	if err != nil {
		logger.Debug("security: connection sampling failed:", err)
	}

	now := time.Now()

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sampledAt = now
	m.totalConnections = total

	if !m.reapplied {
		m.reapplied = true
		m.reapplyBlockedLocked()
	}

	breached := make(map[string]struct{})
	for key, stat := range stats {
		switch {
		case stat.SynRecv >= m.config.SynRecvThreshold:
			m.noteFlagLocked(key, securityReasonSyn, now, func(flag *securityFlag) {
				flag.connectionCount = stat.Total
				flag.synRecvCount = stat.SynRecv
			})
			breached[key] = struct{}{}
		case stat.Total >= m.config.ConnectionThreshold:
			m.noteFlagLocked(key, securityReasonConnection, now, func(flag *securityFlag) {
				flag.connectionCount = stat.Total
				flag.synRecvCount = stat.SynRecv
			})
			breached[key] = struct{}{}
		}
	}

	if m.config.AutoBlock {
		for key := range breached {
			m.autoBlockLocked(key, now)
		}
	}

	m.pruneLocked(now)
}

func (m *SecurityMonitor) noteFlagLocked(ip, reason string, now time.Time, update func(*securityFlag)) {
	flag := m.flags[ip]
	if flag == nil {
		flag = &securityFlag{ip: ip, firstSeen: now}
		m.flags[ip] = flag
	}
	if reasonSeverity(reason) >= reasonSeverity(flag.reason) {
		flag.reason = reason
	}
	flag.lastSeen = now
	if update != nil {
		update(flag)
	}
}

func reasonSeverity(reason string) int {
	switch reason {
	case securityReasonSyn:
		return 3
	case securityReasonConnection:
		return 2
	case securityReasonPanelRequest:
		return 1
	default:
		return 0
	}
}

func (m *SecurityMonitor) autoBlockLocked(ip string, now time.Time) {
	if _, exists := m.blocked[ip]; exists {
		return
	}
	flag := m.flags[ip]
	reason := securityReasonConnection
	if flag != nil && flag.reason != "" {
		reason = flag.reason
	}
	entry, err := m.blockLocked(ip, reason, true, now)
	if err != nil {
		logger.Warning("security: automatic block failed for", ip, err)
		return
	}
	logger.Info("security: automatically blocked", entry.IP, "reason:", reason)
}

func (m *SecurityMonitor) reapplyBlockedLocked() {
	if m.firewall == nil || len(m.blocked) == 0 {
		return
	}
	for _, entry := range m.blocked {
		if _, err := m.firewall.block(entry.IP); err != nil {
			logger.Warning("security: failed to re-apply block for", entry.IP, err)
		}
	}
}

func (m *SecurityMonitor) pruneLocked(now time.Time) {
	for key, record := range m.requests {
		if now.Sub(record.lastSeen) > 3*securityRequestWindow {
			delete(m.requests, key)
		}
	}

	for key, flag := range m.flags {
		if now.Sub(flag.lastSeen) > securityFlagTTL {
			if _, blocked := m.blocked[key]; !blocked {
				delete(m.flags, key)
			}
		}
	}

	if len(m.flags) <= securityMaxFlagged {
		return
	}

	type aged struct {
		key      string
		lastSeen time.Time
	}
	items := make([]aged, 0, len(m.flags))
	for key, flag := range m.flags {
		if _, blocked := m.blocked[key]; blocked {
			continue
		}
		items = append(items, aged{key: key, lastSeen: flag.lastSeen})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].lastSeen.Before(items[j].lastSeen)
	})
	for _, item := range items {
		if len(m.flags) <= securityMaxFlagged {
			break
		}
		delete(m.flags, item.key)
	}
}

func (m *SecurityMonitor) Snapshot() SecuritySnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked()

	now := time.Now()
	snapshot := SecuritySnapshot{
		Supported:             m.firewall != nil,
		Privileged:            securityPrivileged(),
		FirewallBackend:       "none",
		Enabled:               m.config.Enabled,
		AutoBlock:             m.config.AutoBlock,
		PanelRequestThreshold: m.config.PanelRequestThreshold,
		ConnectionThreshold:   m.config.ConnectionThreshold,
		SynRecvThreshold:      m.config.SynRecvThreshold,
		RequestWindowSeconds:  int(securityRequestWindow.Seconds()),
		TotalConnections:      m.totalConnections,
		Flagged:               []SecurityFlaggedIP{},
		Blocked:               []SecurityBlockedIP{},
	}
	if !m.sampledAt.IsZero() {
		snapshot.SampledAt = m.sampledAt.Unix()
	}
	if m.firewall != nil {
		snapshot.FirewallBackend = m.firewall.kind
	}

	for _, flag := range m.flags {
		if _, blocked := m.blocked[flag.ip]; blocked {
			continue
		}
		if now.Sub(flag.lastSeen) > securityFlagTTL {
			continue
		}
		snapshot.Flagged = append(snapshot.Flagged, SecurityFlaggedIP{
			IP:              flag.ip,
			Reason:          flag.reason,
			RequestCount:    flag.requestCount,
			ConnectionCount: flag.connectionCount,
			SynRecvCount:    flag.synRecvCount,
			RejectedCount:   flag.rejectedCount,
			FirstSeen:       flag.firstSeen.Unix(),
			LastSeen:        flag.lastSeen.Unix(),
			Active:          now.Sub(flag.lastSeen) <= time.Minute,
		})
	}

	for _, entry := range m.blocked {
		snapshot.Blocked = append(snapshot.Blocked, entry)
	}

	sort.Slice(snapshot.Flagged, func(i, j int) bool {
		if snapshot.Flagged[i].Active != snapshot.Flagged[j].Active {
			return snapshot.Flagged[i].Active
		}
		return snapshot.Flagged[i].LastSeen > snapshot.Flagged[j].LastSeen
	})
	sort.Slice(snapshot.Blocked, func(i, j int) bool {
		return snapshot.Blocked[i].BlockedAt > snapshot.Blocked[j].BlockedAt
	})

	return snapshot
}

func (m *SecurityMonitor) SetConfig(cfg SecurityConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked()
	m.config = normalizeSecurityConfig(cfg)
	if !m.config.Enabled {
		m.requests = make(map[string]*securityRequestRecord)
		m.flags = make(map[string]*securityFlag)
		m.totalConnections = 0
	}
	return m.persistLocked()
}

func (m *SecurityMonitor) Block(ip, reason string, auto bool) (SecurityBlockedIP, error) {
	addr, ok := normalizeSecurityIP(ip)
	if !ok {
		return SecurityBlockedIP{}, errors.New("invalid IP address")
	}
	key := addr.String()
	if reason == "" {
		reason = "manual"
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked()

	if entry, exists := m.blocked[key]; exists {
		return entry, nil
	}

	entry, err := m.blockLocked(key, reason, auto, time.Now())
	if err != nil {
		return SecurityBlockedIP{}, err
	}
	return entry, nil
}

func (m *SecurityMonitor) blockLocked(ip, reason string, auto bool, now time.Time) (SecurityBlockedIP, error) {
	if m.firewall == nil {
		return SecurityBlockedIP{}, errors.New("firewall control is unavailable on this host")
	}
	backend, err := m.firewall.block(ip)
	if err != nil {
		return SecurityBlockedIP{}, err
	}
	entry := SecurityBlockedIP{
		IP:        ip,
		Reason:    reason,
		BlockedAt: now.Unix(),
		Auto:      auto,
		Backend:   backend,
	}
	m.blocked[ip] = entry
	if err := m.persistLocked(); err != nil {
		logger.Warning("security: failed to persist block list:", err)
	}
	return entry, nil
}

func (m *SecurityMonitor) Unblock(ip string) error {
	addr, ok := normalizeSecurityIP(ip)
	if !ok {
		return errors.New("invalid IP address")
	}
	key := addr.String()

	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked()

	entry, exists := m.blocked[key]
	if !exists {
		return nil
	}

	if m.firewall != nil {
		if err := m.firewall.unblock(key, entry.Backend); err != nil {
			return err
		}
	}

	delete(m.blocked, key)
	if err := m.persistLocked(); err != nil {
		logger.Warning("security: failed to persist block list:", err)
	}
	return nil
}

func normalizeSecurityIP(value string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return netip.Addr{}, false
	}
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsLinkLocalMulticast() {
		return netip.Addr{}, false
	}
	if addr.Is4() && addr == netip.MustParseAddr("255.255.255.255") {
		return netip.Addr{}, false
	}
	return addr, true
}

func securityPrivileged() bool {
	return os.Geteuid() == 0
}

type linuxFirewall struct {
	kind      string
	iptables  string
	ip6tables string
	nft       string
	nftReady  bool
}

func detectLinuxFirewall() *linuxFirewall {
	if runtime.GOOS != "linux" {
		return nil
	}
	fw := &linuxFirewall{}
	if path, err := exec.LookPath("iptables"); err == nil {
		fw.kind = "iptables"
		fw.iptables = path
		if path6, err := exec.LookPath("ip6tables"); err == nil {
			fw.ip6tables = path6
		}
	}
	if path, err := exec.LookPath("nft"); err == nil {
		fw.nft = path
		if fw.kind == "" {
			fw.kind = "nft"
		}
	}
	if fw.kind == "" {
		return nil
	}
	return fw
}

func (f *linuxFirewall) block(ip string) (string, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", err
	}

	var firstErr error
	if f.iptables != "" {
		backend, err := f.blockIPTables(ip, addr.Is6())
		if err == nil {
			return backend, nil
		}
		firstErr = err
	}
	if f.nft != "" {
		if err := f.blockNft(ip, addr.Is6()); err == nil {
			return "nft", nil
		} else if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr == nil {
		firstErr = errors.New("no firewall backend available")
	}
	return "", firstErr
}

func (f *linuxFirewall) blockIPTables(ip string, ipv6 bool) (string, error) {
	binary := f.iptables
	if ipv6 {
		binary = f.ip6tables
	}
	if binary == "" {
		return "", errors.New("ip6tables is not installed")
	}
	if _, err := runFirewallCommand(binary, "-w", "5", "-C", "INPUT", "-s", ip, "-j", "DROP"); err == nil {
		return "iptables", nil
	}
	out, err := runFirewallCommand(binary, "-w", "5", "-I", "INPUT", "1", "-s", ip, "-j", "DROP")
	if err != nil {
		return "", fmt.Errorf("iptables block failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return "iptables", nil
}

func (f *linuxFirewall) ensureNft() error {
	if f.nftReady {
		return nil
	}
	if f.nft == "" {
		return errors.New("nft is not installed")
	}
	f.nftReady = true

	commands := [][]string{
		{"add", "table", "inet", "xui_security"},
		{"add", "set", "inet", "xui_security", "blocked_v4", "{ type ipv4_addr; }"},
		{"add", "set", "inet", "xui_security", "blocked_v6", "{ type ipv6_addr; }"},
		{"add", "chain", "inet", "xui_security", "input", "{ type filter hook input priority 0; policy accept; }"},
	}
	for _, args := range commands {
		_, _ = runFirewallCommand(f.nft, args...)
	}

	out, _ := runFirewallCommand(f.nft, "list", "chain", "inet", "xui_security", "input")
	if !strings.Contains(string(out), "@blocked_v4") {
		if _, err := runFirewallCommand(f.nft, "add", "rule", "inet", "xui_security", "input", "ip", "saddr", "@blocked_v4", "drop"); err != nil {
			return fmt.Errorf("nft rule setup failed: %w", err)
		}
	}
	if !strings.Contains(string(out), "@blocked_v6") {
		if _, err := runFirewallCommand(f.nft, "add", "rule", "inet", "xui_security", "input", "ip6", "saddr", "@blocked_v6", "drop"); err != nil {
			return fmt.Errorf("nft rule setup failed: %w", err)
		}
	}
	return nil
}

func (f *linuxFirewall) blockNft(ip string, ipv6 bool) error {
	if err := f.ensureNft(); err != nil {
		return err
	}
	set := "blocked_v4"
	if ipv6 {
		set = "blocked_v6"
	}
	out, err := runFirewallCommand(f.nft, "add", "element", "inet", "xui_security", set, "{", ip, "}")
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "exist") {
			return nil
		}
		return fmt.Errorf("nft block failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (f *linuxFirewall) unblock(ip, backend string) error {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return err
	}

	var firstErr error
	if backend != "nft" && f.iptables != "" {
		if err := f.unblockIPTables(ip, addr.Is6()); err == nil {
			return nil
		} else {
			firstErr = err
		}
	}
	if f.nft != "" {
		if err := f.unblockNft(ip, addr.Is6()); err == nil {
			return nil
		} else if firstErr == nil {
			firstErr = err
		}
	}
	if backend == "iptables" && f.iptables != "" && firstErr == nil {
		if err := f.unblockIPTables(ip, addr.Is6()); err != nil {
			firstErr = err
		}
	}
	if firstErr == nil {
		firstErr = errors.New("firewall rule was not found")
	}
	return firstErr
}

func (f *linuxFirewall) unblockIPTables(ip string, ipv6 bool) error {
	binary := f.iptables
	if ipv6 {
		binary = f.ip6tables
	}
	if binary == "" {
		return errors.New("ip6tables is not installed")
	}
	var lastErr error
	for i := 0; i < 5; i++ {
		if _, err := runFirewallCommand(binary, "-w", "5", "-C", "INPUT", "-s", ip, "-j", "DROP"); err != nil {
			return nil
		}
		out, err := runFirewallCommand(binary, "-w", "5", "-D", "INPUT", "-s", ip, "-j", "DROP")
		if err != nil {
			lastErr = fmt.Errorf("iptables unblock failed: %w: %s", err, strings.TrimSpace(string(out)))
			break
		}
	}
	return lastErr
}

func (f *linuxFirewall) unblockNft(ip string, ipv6 bool) error {
	if f.nft == "" {
		return errors.New("nft is not installed")
	}
	set := "blocked_v4"
	if ipv6 {
		set = "blocked_v6"
	}
	out, err := runFirewallCommand(f.nft, "delete", "element", "inet", "xui_security", set, "{", ip, "}")
	if err != nil {
		msg := strings.ToLower(string(out))
		if strings.Contains(msg, "no such") || strings.Contains(msg, "does not exist") {
			return nil
		}
		return fmt.Errorf("nft unblock failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runFirewallCommand(binary string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, binary, args...).CombinedOutput()
}

func readLinuxConnectionSample() (map[string]*connectionCount, int, error) {
	if runtime.GOOS != "linux" {
		return nil, 0, nil
	}

	stats := make(map[string]*connectionCount)
	total := 0
	var lastErr error
	for _, source := range []struct {
		path string
		ipv6 bool
	}{
		{path: "/proc/net/tcp"},
		{path: "/proc/net/tcp6", ipv6: true},
	} {
		part, count, err := readProcNetTCP(source.path, source.ipv6)
		if err != nil {
			lastErr = err
			continue
		}
		total += count
		for key, value := range part {
			current := stats[key]
			if current == nil {
				current = &connectionCount{}
				stats[key] = current
			}
			current.Total += value.Total
			current.Established += value.Established
			current.SynRecv += value.SynRecv
		}
	}
	return stats, total, lastErr
}

func readProcNetTCP(path string, ipv6 bool) (map[string]*connectionCount, int, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	type procRow struct {
		addr      netip.Addr
		localPort uint16
		state     string
	}

	var rows []procRow
	listenPorts := make(map[uint16]struct{})
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 || fields[0] == "sl" {
			continue
		}
		_, localPortHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		localPort, ok := parseProcPort(localPortHex)
		if !ok {
			continue
		}
		if fields[3] == "0A" {
			listenPorts[localPort] = struct{}{}
			continue
		}
		remoteHost, _, ok := strings.Cut(fields[2], ":")
		if !ok {
			continue
		}
		addr, ok := parseProcNetAddress(remoteHost, ipv6)
		if !ok {
			continue
		}
		rows = append(rows, procRow{addr: addr, localPort: localPort, state: fields[3]})
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, err
	}

	stats := make(map[string]*connectionCount)
	total := 0
	for _, row := range rows {
		if _, listened := listenPorts[row.localPort]; !listened {
			continue
		}
		if row.addr.IsUnspecified() || row.addr.IsLoopback() {
			continue
		}

		switch row.state {
		case "01", "02", "03", "04", "05", "08", "09", "0B":
		default:
			continue
		}

		key := row.addr.String()
		count := stats[key]
		if count == nil {
			count = &connectionCount{}
			stats[key] = count
		}

		switch row.state {
		case "01":
			count.Established++
			count.Total++
			total++
		case "03":
			count.SynRecv++
			count.Total++
			total++
		case "02", "04", "05", "08", "09", "0B":
			count.Total++
			total++
		}
	}
	return stats, total, nil
}

func parseProcPort(hex string) (uint16, bool) {
	value, err := strconv.ParseUint(hex, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(value), true
}

func parseProcNetAddress(hex string, ipv6 bool) (netip.Addr, bool) {
	if ipv6 {
		if len(hex) != 32 {
			return netip.Addr{}, false
		}
		var raw [16]byte
		for i := 0; i < 4; i++ {
			word, err := strconv.ParseUint(hex[i*8:(i+1)*8], 16, 32)
			if err != nil {
				return netip.Addr{}, false
			}
			raw[i*4] = byte(word)
			raw[i*4+1] = byte(word >> 8)
			raw[i*4+2] = byte(word >> 16)
			raw[i*4+3] = byte(word >> 24)
		}
		return netip.AddrFrom16(raw).Unmap(), true
	}

	if len(hex) != 8 {
		return netip.Addr{}, false
	}
	word, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return netip.Addr{}, false
	}
	return netip.AddrFrom4([4]byte{byte(word), byte(word >> 8), byte(word >> 16), byte(word >> 24)}), true
}
