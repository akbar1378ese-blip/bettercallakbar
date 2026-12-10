//go:build linux

package openvpn

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const (
	forwardSysctlPath = "/etc/sysctl.d/99-x-ui-openvpn.conf"
)

type firewallRule struct {
	table string
	rule  []string
}

type firewallTool struct {
	bin string
}

func runCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func ensureIPForwarding() error {
	live, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if err == nil && strings.TrimSpace(string(live)) == "1" {
		return nil
	}
	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1\n"), 0o644); err != nil {
		return fmt.Errorf("enable net.ipv4.ip_forward: %w", err)
	}
	persistSysctlLine(forwardSysctlPath, "net.ipv4.ip_forward=1")
	return nil
}

func persistSysctlLine(path, line string) {
	key := strings.SplitN(line, "=", 2)[0]
	existing, err := os.ReadFile(path)
	if err == nil && strings.Contains(string(existing), key+"=") {
		return
	}
	if err := os.MkdirAll("/etc/sysctl.d", 0o755); err != nil {
		logger.Warningf("openvpn: cannot create /etc/sysctl.d: %v", err)
		return
	}
	body := string(existing)
	if body != "" && !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if err := os.WriteFile(path, []byte(body+line+"\n"), 0o644); err != nil {
		logger.Warningf("openvpn: cannot persist %s: %v", path, err)
	}
}

func egressInterface() (string, error) {
	if out, err := runCommand("ip", "-4", "route", "show", "default"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			for i, field := range fields {
				if field == "dev" && i+1 < len(fields) {
					return fields[i+1], nil
				}
			}
		}
	}
	out, err := runCommand("ip", "-4", "route", "get", "1.1.1.1")
	if err != nil {
		return "", fmt.Errorf("detect default interface: %w", err)
	}
	fields := strings.Fields(out)
	for i, field := range fields {
		if field == "dev" && i+1 < len(fields) {
			return fields[i+1], nil
		}
	}
	return "", errors.New("default network interface not found")
}

func hostRouteExists(network, mask, ownDevice string) bool {
	cidr := subnetCIDR(network, mask)
	if cidr == "" {
		return false
	}
	out, err := runCommand("ip", "-4", "route", "show")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 1 || fields[0] != cidr {
			continue
		}
		if ownDevice != "" && strings.Contains(line, "dev "+ownDevice) {
			continue
		}
		if strings.Contains(line, "dev tun-x") {
			continue
		}
		return true
	}
	return false
}

func newFirewallTool() (*firewallTool, error) {
	for _, name := range []string{"iptables", "iptables-nft", "iptables-legacy"} {
		if path, err := exec.LookPath(name); err == nil {
			return &firewallTool{bin: path}, nil
		}
	}
	return nil, errors.New("iptables not found; install it (apt-get install -y iptables) so OpenVPN clients can reach the internet")
}

func (f *firewallTool) exists(table string, spec []string) bool {
	args := append([]string{"-w", "5", "-t", table, "-C"}, spec...)
	_, err := runCommand(f.bin, args...)
	return err == nil
}

func (f *firewallTool) ensureTop(table, chain string, spec []string) error {
	if f.exists(table, append([]string{chain}, spec...)) {
		return nil
	}
	args := append([]string{"-w", "5", "-t", table, "-I", chain, "1"}, spec...)
	if _, err := runCommand(f.bin, args...); err != nil {
		return fmt.Errorf("%s %s: %w", table, strings.Join(spec, " "), err)
	}
	return nil
}

func (f *firewallTool) delete(table, chain string, spec []string) {
	checkArgs := append([]string{"-w", "5", "-t", table, "-C", chain}, spec...)
	deleteArgs := append([]string{"-w", "5", "-t", table, "-D", chain}, spec...)
	for i := 0; i < 16; i++ {
		if _, err := runCommand(f.bin, checkArgs...); err != nil {
			return
		}
		if _, err := runCommand(f.bin, deleteArgs...); err != nil {
			return
		}
	}
}

// egressLogState keeps the last successful egress per inbound and the last
// notice printed for it. OpenVPN reconciliation runs every few seconds, so
// logging the same success or warning on every tick would drown the panel log.
var egressLogState = struct {
	sync.Mutex
	applied map[int]string
	notice  map[int]string
}{
	applied: map[int]string{},
	notice:  map[int]string{},
}

func recordEgressApplied(id int, cidr, egress string) {
	egressLogState.Lock()
	previous, known := egressLogState.applied[id]
	wasPending := egressLogState.notice[id] == "pending:"+egress
	egressLogState.applied[id] = egress
	delete(egressLogState.notice, id)
	egressLogState.Unlock()

	switch {
	case wasPending:
		logger.Infof("openvpn: egress %s is available again for inbound %d", egress, id)
	case !known || previous != egress:
		logger.Infof("openvpn: routing %s via %s for inbound %d", cidr, egress, id)
	}
}

func noticeEgressPending(id int, egress string) {
	egressLogState.Lock()
	if egressLogState.notice[id] == "pending:"+egress {
		egressLogState.Unlock()
		return
	}
	egressLogState.notice[id] = "pending:" + egress
	egressLogState.Unlock()
	logger.Warningf("openvpn: egress interface %s is not up yet for inbound %d; keeping the existing rules untouched until it returns", egress, id)
}

func noticeEgressFallback(id int, egress, fallback string) {
	egressLogState.Lock()
	signature := "fallback:" + egress + "->" + fallback
	if egressLogState.notice[id] == signature {
		egressLogState.Unlock()
		return
	}
	egressLogState.notice[id] = signature
	egressLogState.Unlock()
	logger.Warningf("openvpn: egress interface %s not found for inbound %d, falling back to %s", egress, id, fallback)
}

func forgetEgressLogState(id int) {
	egressLogState.Lock()
	delete(egressLogState.applied, id)
	delete(egressLogState.notice, id)
	egressLogState.Unlock()
}

func interfaceExists(name string) bool {
	_, err := os.Stat("/sys/class/net/" + name)
	return err == nil
}

func applyRouting(inst Instance, comment string) error {
	cidr := subnetCIDR(inst.Network, inst.Mask)
	if cidr == "" {
		return fmt.Errorf("invalid OpenVPN subnet %s/%s", inst.Network, inst.Mask)
	}
	if err := ensureIPForwarding(); err != nil {
		return err
	}
	egress := strings.TrimSpace(inst.EgressInterface)
	managedEgress := egress == "" || egress == ManagedEgressTunName
	if managedEgress {
		egress = ManagedEgressTunName
	}
	if !interfaceExists(egress) {
		if managedEgress {
			// The rules already target this device name and start working again
			// the moment Xray recreates the TUN. Rewriting them to the host's
			// default interface would silently send VPN clients out of the
			// server IP for the whole duration of a core restart.
			noticeEgressPending(inst.Id, egress)
			return nil
		}
		detected, err := egressInterface()
		if err != nil {
			return err
		}
		noticeEgressFallback(inst.Id, egress, detected)
		egress = detected
	}
	tool, err := newFirewallTool()
	if err != nil {
		return err
	}
	egressLogState.Lock()
	previousEgress, hasPreviousEgress := egressLogState.applied[inst.Id]
	egressLogState.Unlock()
	if hasPreviousEgress && previousEgress != egress {
		removeRouting(comment, inst.Id)
	}
	device := tunDeviceName(inst.Id)
	rules := []firewallRule{
		{
			table: "nat",
			rule:  []string{"POSTROUTING", "-s", cidr, "-o", egress, "-m", "comment", "--comment", comment, "-j", "MASQUERADE"},
		},
		{
			table: "filter",
			rule:  []string{"FORWARD", "-i", device, "-o", egress, "-m", "comment", "--comment", comment, "-j", "ACCEPT"},
		},
		{
			table: "filter",
			rule:  []string{"FORWARD", "-i", egress, "-o", device, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-m", "comment", "--comment", comment, "-j", "ACCEPT"},
		},
	}
	for _, item := range rules {
		if len(item.rule) == 0 {
			continue
		}
		chain := item.rule[0]
		if err := tool.ensureTop(item.table, chain, item.rule[1:]); err != nil {
			return err
		}
	}
	if err := applyEgressPolicyRoute(inst, cidr, egress); err != nil {
		return err
	}
	recordEgressApplied(inst.Id, cidr, egress)
	return nil
}

// egressRouteTableID keeps every OpenVPN inbound's policy route in its own
// table so one tunnel can never replace another's default route. Values stay
// far above the kernel's reserved tables (local/main/default) and below
// 2^31 so they are valid for every iproute2 build.
func egressRouteTableID(id int) int {
	if id < 0 {
		id = -id
	}
	return 20000 + id%100000
}

// applyEgressPolicyRoute steers only packets arriving from this inbound's TUN
// device into the chosen egress. Traffic from every other host service keeps
// using the main table, which is what lets a panel-managed OpenVPN share a
// server with another VPN daemon without fighting over the default route.
func waitForInterface(name string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if interfaceExists(name) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func applyEgressPolicyRoute(inst Instance, cidr, egress string) error {
	if inst.EgressInterface == "" {
		// The managed default egress needs no policy route, but a rule left over
		// from an earlier explicit egress would keep steering this inbound's
		// clients into a tunnel the user has since cleared.
		removeEgressPolicyRoute(inst.Id)
		return nil
	}
	if host, err := egressInterface(); err == nil && host == egress {
		return nil
	}
	// Wait briefly for the OpenVPN TUN device to appear so routing rules can be installed reliably.
	_ = waitForInterface(tunDeviceName(inst.Id), 5*time.Second)
	table := strconv.Itoa(egressRouteTableID(inst.Id))
	routeSpec := []string{"route", "replace", "default"}
	if gateway := interfaceGateway(egress); gateway != "" {
		routeSpec = append(routeSpec, "via", gateway)
	}
	routeSpec = append(routeSpec, "dev", egress, "table", table)
	if out, err := runCommand("ip", routeSpec...); err != nil {
		return fmt.Errorf("steer openvpn %s into %s: %s: %w", cidr, egress, out, err)
	}
	// Match by source subnet only. This is robust even if the TUN device name/index changes
	// and avoids failures when iif is not ready. The subnet is unique per OpenVPN inbound.
	// Remove any stale rule for this priority (e.g. older iif-based rule) before adding.
	for i := 0; i < 4; i++ {
		if _, err := runCommand("ip", "rule", "del", "priority", table); err != nil {
			break
		}
	}
	ruleSpec := []string{
		"rule", "add",
		"from", cidr,
		"lookup", table,
		"priority", table,
	}
	if out, err := runCommand("ip", ruleSpec...); err != nil && !strings.Contains(out, "File exists") {
		return fmt.Errorf("install openvpn policy rule for %s: %s: %w", cidr, out, err)
	}
	return nil
}

func interfaceGateway(device string) string {
	out, err := runCommand("ip", "-4", "route", "show", "default")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		var gateway, dev string
		for i, field := range fields {
			if field == "via" && i+1 < len(fields) {
				gateway = fields[i+1]
			}
			if field == "dev" && i+1 < len(fields) {
				dev = fields[i+1]
			}
		}
		if dev == device && gateway != "" {
			return gateway
		}
	}
	return ""
}

func removeEgressPolicyRoute(id int) {
	table := strconv.Itoa(egressRouteTableID(id))
	out, err := runCommand("ip", "rule", "show")
	if err != nil {
		return
	}
	removed := false
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		matched := false
		for i, field := range fields {
			if field == "lookup" && i+1 < len(fields) && fields[i+1] == table {
				matched = true
				break
			}
		}
		if !matched || !strings.HasSuffix(fields[0], ":") {
			continue
		}
		priority := strings.TrimSuffix(fields[0], ":")
		_, _ = runCommand("ip", "rule", "del", "priority", priority)
		removed = true
	}
	if removed {
		_, _ = runCommand("ip", "route", "flush", "table", table)
	}
}

func removeRouting(comment string, id int) {
	tool, err := newFirewallTool()
	if err == nil {
		for _, table := range []string{"nat", "filter"} {
			out, runErr := runCommand(tool.bin, "-w", "5", "-t", table, "-S")
			if runErr != nil {
				continue
			}
			for _, line := range strings.Split(out, "\n") {
				if !strings.Contains(line, comment) {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) < 3 || fields[0] != "-A" {
					continue
				}
				spec := make([]string, 0, len(fields)-2)
				for _, field := range fields[2:] {
					spec = append(spec, strings.Trim(field, `"`))
				}
				tool.delete(table, fields[1], spec)
			}
		}
	}
	removeEgressPolicyRoute(id)
	forgetEgressLogState(id)
}
