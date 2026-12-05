package openvpn

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

type Traffic struct {
	Tag   string
	Email string
	Up    int64
	Down  int64
}

type managed struct {
	proc         *Process
	tag          string
	network      string
	mask         string
	structuralFP string
	accountsFP   string
	mgmtPort     int
	mgmtPass     string
	last         map[string]statusCounters
}

type Manager struct {
	mu    sync.Mutex
	procs map[int]*managed
}

var (
	managerOnce sync.Once
	manager     *Manager
)

func GetManager() *Manager {
	managerOnce.Do(func() {
		manager = &Manager{procs: map[int]*managed{}}
	})
	return manager
}

func (m *Manager) Ensure(inst Instance) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ensureLocked(inst)
}

func (m *Manager) ensureLocked(inst Instance) error {
	EnsureCoexistence()
	structFP := inst.structuralFingerprint()
	accFP := inst.accountsFingerprint()
	inst = m.bindUniqueNetwork(inst)
	paths := pathsForID(inst.Id)
	pki, err := ensurePKI(pkiDir())
	if err != nil {
		return err
	}
	if cur, ok := m.procs[inst.Id]; ok && cur.proc.IsRunning() && cur.structuralFP == structFP {
		if cur.accountsFP != accFP {
			if err := writeInstanceFiles(inst, paths, pki, cur.mgmtPort); err != nil {
				return err
			}
			cur.accountsFP = accFP
			cur.tag = inst.Tag
			logger.Infof("openvpn: refreshed %d account(s) for inbound %d", len(inst.Accounts), inst.Id)
		}
		// Reapply routing on every reconcile tick so egress/interface changes take effect
		// without restarting the OpenVPN process.
		if err := applyRouting(inst, firewallComment(inst.Id)); err != nil {
			logger.Warningf("openvpn: routing refresh failed for inbound %d: %v", inst.Id, err)
		}
		return nil
	}
	if cur, ok := m.procs[inst.Id]; ok {
		logger.Warningf("openvpn: restarting inbound %d (running=%v structuralChanged=%v oldFP=%s newFP=%s)", inst.Id, cur.proc.IsRunning(), cur.structuralFP != structFP, cur.structuralFP, structFP)
		_ = cur.proc.Stop()
		removeRouting(firewallComment(inst.Id), inst.Id)
		delete(m.procs, inst.Id)
	}
	binary := GetBinaryPath()
	if _, statErr := os.Stat(binary); statErr != nil {
		return fmt.Errorf("openvpn binary not found (%s); install it on the server with: apt-get install -y openvpn", binary)
	}
	mgmtPort, err := FreeLocalPort()
	if err != nil {
		return err
	}
	if err := writeInstanceFiles(inst, paths, pki, mgmtPort); err != nil {
		return err
	}
	pass, err := managementPassword(paths.MgmtPass)
	if err != nil {
		return err
	}
	proc := newProcess(paths.Config, fmt.Sprintf("inbound %d", inst.Id))
	id := inst.Id
	proc.onExit = func() {
		logger.Warningf("openvpn: process for inbound %d exited unexpectedly, scheduling restart", id)
		go func() {
			time.Sleep(2 * time.Second)
			m.restartIfUnexpected(id)
		}()
	}
	if err := proc.Start(); err != nil {
		return err
	}
	if err := applyRouting(inst, firewallComment(inst.Id)); err != nil {
		logger.Warningf("openvpn: routing setup failed for inbound %d: %v", inst.Id, err)
	}
	m.procs[inst.Id] = &managed{
		proc:         proc,
		tag:          inst.Tag,
		network:      inst.Network,
		mask:         inst.Mask,
		structuralFP: structFP,
		accountsFP:   accFP,
		mgmtPort:     mgmtPort,
		mgmtPass:     pass,
		last:         map[string]statusCounters{},
	}
	logger.Infof("openvpn: started server for inbound %d on %s/%s", inst.Id, BindTo(inst.Listen, inst.Port), inst.Proto)
	return nil
}

func (m *Manager) Remove(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.procs[id]
	if !ok {
		return
	}
	_ = cur.proc.Stop()
	removeRouting(firewallComment(id), id)
	delete(m.procs, id)
	logger.Infof("openvpn: stopped server for inbound %d", id)
}

func (m *Manager) Reconcile(desired []Instance) {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := make(map[int]struct{}, len(desired))
	for _, inst := range desired {
		want[inst.Id] = struct{}{}
	}
	for id, cur := range m.procs {
		if _, ok := want[id]; !ok {
			_ = cur.proc.Stop()
			removeRouting(firewallComment(id), id)
			delete(m.procs, id)
		}
	}
	for _, inst := range desired {
		if err := m.ensureLocked(inst); err != nil {
			logger.Warningf("openvpn: reconcile failed for inbound %d: %v", inst.Id, err)
		}
	}
}

func (m *Manager) restartIfUnexpected(id int) {
	m.mu.Lock()
	cur, ok := m.procs[id]
	if !ok || cur.proc == nil || cur.proc.IsRunning() {
		m.mu.Unlock()
		return
	}
	logger.Warningf("openvpn: inbound %d process is dead, clearing state for fast restart", id)
	delete(m.procs, id)
	m.mu.Unlock()
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, cur := range m.procs {
		_ = cur.proc.Stop()
		removeRouting(firewallComment(id), id)
		delete(m.procs, id)
	}
}

func (m *Manager) HasRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, cur := range m.procs {
		if cur.proc != nil && cur.proc.IsRunning() {
			return true
		}
	}
	return false
}

func (m *Manager) CollectTraffic() ([]Traffic, []string) {
	type snapshot struct {
		id   int
		tag  string
		path string
		last map[string]statusCounters
	}
	m.mu.Lock()
	snaps := make([]snapshot, 0, len(m.procs))
	for id, cur := range m.procs {
		if cur.proc == nil || !cur.proc.IsRunning() {
			continue
		}
		lastCopy := make(map[string]statusCounters, len(cur.last))
		for name, counters := range cur.last {
			lastCopy[name] = counters
		}
		snaps = append(snaps, snapshot{id: id, tag: cur.tag, path: pathsForID(id).Status, last: lastCopy})
	}
	m.mu.Unlock()

	var out []Traffic
	var online []string
	for _, snap := range snaps {
		current := readStatus(snap.path)
		next := make(map[string]statusCounters, len(current))
		for name, counters := range current {
			next[name] = counters
			if counters.Online {
				online = append(online, name)
			}
			prev, had := snap.last[name]
			if !had {
				continue
			}
			up := counters.Received - prev.Received
			if up < 0 {
				up = counters.Received
			}
			down := counters.Sent - prev.Sent
			if down < 0 {
				down = counters.Sent
			}
			if up > 0 || down > 0 {
				out = append(out, Traffic{Tag: snap.tag, Email: name, Up: up, Down: down})
			}
		}
		m.mu.Lock()
		if cur, ok := m.procs[snap.id]; ok {
			cur.last = next
		}
		m.mu.Unlock()
	}
	return out, online
}

func (m *Manager) OnlineUsers() []string {
	_, online := m.CollectTraffic()
	return online
}

func (m *Manager) KickUser(email string) {
	if strings.TrimSpace(email) == "" {
		return
	}
	m.mu.Lock()
	targets := make([]struct {
		port int
		pass string
	}, 0, len(m.procs))
	for _, cur := range m.procs {
		if cur.proc != nil && cur.proc.IsRunning() {
			targets = append(targets, struct {
				port int
				pass string
			}{cur.mgmtPort, cur.mgmtPass})
		}
	}
	m.mu.Unlock()
	for _, target := range targets {
		killCommonName(target.port, target.pass, email)
	}
}

const firewallCommentPrefix = "x-ui-openvpn"

func firewallComment(id int) string {
	return fmt.Sprintf("%s-%d", firewallCommentPrefix, id)
}

func (m *Manager) networkInUse(currentID int, network, mask string) bool {
	want, ok := spanOf(network, mask)
	if !ok {
		return false
	}
	for id, cur := range m.procs {
		if id == currentID || cur.network == "" {
			continue
		}
		curMask := cur.mask
		if curMask == "" {
			curMask = defaultMask
		}
		taken, ok := spanOf(cur.network, curMask)
		if !ok {
			continue
		}
		if overlap(want, taken) {
			return true
		}
	}
	return false
}

func (m *Manager) bindUniqueNetwork(inst Instance) Instance {
	if cur, ok := m.procs[inst.Id]; ok && cur.network != "" {
		inst.Network = cur.network
		if cur.mask != "" {
			inst.Mask = cur.mask
		}
		assignStaticIPs(inst)
		return inst
	}
	network := strings.TrimSpace(inst.Network)
	if network == "" {
		network = defaultNetwork
	}
	mask := strings.TrimSpace(inst.Mask)
	if mask == "" {
		mask = defaultMask
	}
	inst.Network = network
	inst.Mask = mask
	if !m.networkInUse(inst.Id, network, mask) && !hostRouteExists(network, mask, tunDeviceName(inst.Id)) {
		assignStaticIPs(inst)
		return inst
	}
	used := make([]subnetSpan, 0, len(m.procs))
	for id, cur := range m.procs {
		if id == inst.Id || cur.network == "" {
			continue
		}
		curMask := cur.mask
		if curMask == "" {
			curMask = defaultMask
		}
		if span, ok := spanOf(cur.network, curMask); ok {
			used = append(used, span)
		}
	}
	replacement, ok := pickFreeNetwork(mask, inst.Id, used)
	if !ok || replacement == network {
		assignStaticIPs(inst)
		return inst
	}
	logger.Infof("openvpn: inbound %d subnet %s is already in use by another VPN; switching to %s", inst.Id, subnetCIDR(network, mask), subnetCIDR(replacement, mask))
	inst.Network = replacement
	assignStaticIPs(inst)
	return inst
}

func assignStaticIPs(inst Instance) {
	for i := range inst.Accounts {
		inst.Accounts[i].StaticIP = StaticIPForIndex(inst.Network, inst.Mask, i)
	}
}

func FreeLocalPort() (int, error) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func killCommonName(port int, password, commonName string) {
	if port <= 0 {
		return
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 2*time.Second)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	reader := bufio.NewReader(conn)
	if line, err := reader.ReadString('\n'); err == nil && strings.HasPrefix(line, "ENTER PASSWORD:") {
		if _, werr := conn.Write([]byte(password + "\n")); werr != nil {
			return
		}
	}
	if _, err := conn.Write([]byte("kill " + commonName + "\n")); err != nil {
		return
	}
	_, _ = conn.Write([]byte("quit\n"))
}

func VerifyCredentials(usersPath, credentialsPath string) bool {
	users, err := readCredentials(usersPath)
	if err != nil {
		logger.Warning("openvpn: cannot read credentials file:", err)
		return false
	}
	data, err := os.ReadFile(credentialsPath)
	if err != nil {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return false
	}
	username := strings.TrimSpace(lines[0])
	password := strings.TrimSpace(lines[1])
	if username == "" || password == "" {
		return false
	}
	expected, ok := users[username]
	if !ok {
		return false
	}
	return subtleEqual(expected, password)
}

func subtleEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}
