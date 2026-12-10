package openvpn

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const (
	defaultCipher    = "AES-256-GCM"
	defaultAuth      = "SHA256"
	defaultNetwork   = "10.8.0.0"
	defaultMask      = "255.255.255.0"
	defaultProto     = "udp"
	defaultDNS       = "1.1.1.1,8.8.8.8"
	defaultMTU       = 1500
	firstHostOctet   = 2
	maxAccountsPerID = 2000

	// ManagedEgressTunName is the panel-owned Xray TUN that OpenVPN clients
	// exit through by default. It only exists while Xray is running, so routing
	// must tolerate the interface vanishing during a core restart instead of
	// rewriting its rules to the host default interface.
	ManagedEgressTunName = "xuiovpneg0"
)

type Account struct {
	Email       string
	Password    string
	StaticIP    string
	QuotaBytes  int64
	ExpiresUnix int64
}

type Instance struct {
	Id              int
	Tag             string
	Listen          string
	Port            int
	Proto           string
	Cipher          string
	AuthAlg         string
	DNS             string
	Network         string
	Mask            string
	MTU             int
	RedirectGateway bool
	PushRoutes      string
	EgressInterface string
	Accounts        []Account
}

type inboundSettings struct {
	Protocol        string `json:"ovpnProtocol"`
	Cipher          string `json:"cipher"`
	AuthAlg         string `json:"auth"`
	DNS             string `json:"dns"`
	Network         string `json:"network"`
	Mask            string `json:"mask"`
	MTU             int    `json:"mtu"`
	RedirectGateway bool   `json:"redirectGateway"`
	PushRoutes      string `json:"pushRoutes"`
	EgressInterface string `json:"egressInterface"`
	Clients         []struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		Enable     bool   `json:"enable"`
		TotalGB    int64  `json:"totalGB"`
		ExpiryTime int64  `json:"expiryTime"`
	} `json:"clients"`
}

func ParseSettings(raw string) (inboundSettings, bool) {
	var parsed inboundSettings
	if strings.TrimSpace(raw) == "" {
		return parsed, false
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return parsed, false
	}
	return parsed, true
}

func BindTo(listen string, port int) string {
	if listen == "" {
		listen = "0.0.0.0"
	}
	return net.JoinHostPort(listen, strconv.Itoa(port))
}

func normalizeProto(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "tcp", "tcp4", "tcp6", "tcp-client", "tcp-server":
		return "tcp"
	default:
		return defaultProto
	}
}

func sanitizeCommonName(email string) string {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range trimmed {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_', r == '@':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

func CanonicalUsername(email string) string {
	return sanitizeCommonName(email)
}

// sanitizeEgressInterface accepts a Linux network-interface name used as the
// OpenVPN egress. Empty means "use the host default route". Only characters
// allowed in ip-link names pass, so the value can never smuggle shell or ip
// arguments into the routing commands.
func sanitizeEgressInterface(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > 15 {
		return ""
	}
	for _, r := range trimmed {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
		default:
			return ""
		}
	}
	return trimmed
}

func StaticIPForIndex(network, mask string, index int) string {
	base, size, ok := subnetRange(network, mask)
	if !ok {
		return ""
	}
	offset := firstHostOctet + index
	if offset >= size-1 {
		return ""
	}
	ip := make(net.IP, len(base))
	copy(ip, base)
	addToIP(ip, offset)
	return ip.String()
}

func subnetRange(network, mask string) (net.IP, int, bool) {
	ip := net.ParseIP(strings.TrimSpace(network))
	if ip == nil {
		return nil, 0, false
	}
	maskIP := net.ParseIP(strings.TrimSpace(mask))
	if maskIP == nil {
		return nil, 0, false
	}
	ip4 := ip.To4()
	mask4 := net.IPMask(maskIP.To4())
	if ip4 == nil || mask4 == nil {
		return nil, 0, false
	}
	ones, bits := mask4.Size()
	if bits != 32 || ones < 8 || ones > 30 {
		return nil, 0, false
	}
	base := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		base[i] = ip4[i] & mask4[i]
	}
	return base, 1 << (bits - ones), true
}

func addToIP(ip net.IP, delta int) {
	value := int(ip[0])<<24 | int(ip[1])<<16 | int(ip[2])<<8 | int(ip[3])
	value += delta
	ip[0] = byte(value >> 24)
	ip[1] = byte(value >> 16)
	ip[2] = byte(value >> 8)
	ip[3] = byte(value)
}

func GeneratePassword() string {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		for i := range buf {
			buf[i] = alphabet[i%len(alphabet)]
		}
		return string(buf)
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf)
}

func PortAvailable(proto string, port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	address := net.JoinHostPort("0.0.0.0", strconv.Itoa(port))
	if normalizeProto(proto) == "tcp" {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			return false
		}
		_ = listener.Close()
		return true
	}
	packet, err := net.ListenPacket("udp", address)
	if err != nil {
		return false
	}
	_ = packet.Close()
	return true
}

func NextAvailablePort(proto string, preferred int) int {
	if PortAvailable(proto, preferred) {
		return preferred
	}
	for offset := 1; offset <= 60000; offset++ {
		candidate := preferred + offset
		if candidate > 65535 {
			candidate = 1194 + (candidate - 65536)
		}
		if candidate < 1024 {
			continue
		}
		if PortAvailable(proto, candidate) {
			return candidate
		}
	}
	return preferred
}

func EnsureAvailablePort(ib *model.Inbound) {
	if ib == nil || ib.Protocol != model.OpenVPN {
		return
	}
	proto := defaultProto
	if parsed, ok := ParseSettings(ib.Settings); ok {
		proto = normalizeProto(parsed.Protocol)
	}
	if PortAvailable(proto, ib.Port) {
		return
	}
	next := NextAvailablePort(proto, ib.Port)
	if next == ib.Port {
		return
	}
	logger.Infof("openvpn: %s port %d is already in use on this server; using %d for inbound %d", proto, ib.Port, next, ib.Id)
	ib.Port = next
}

type subnetSpan struct {
	start uint32
	end   uint32
}

func spanOf(network, mask string) (subnetSpan, bool) {
	base, size, ok := subnetRange(network, mask)
	if !ok {
		return subnetSpan{}, false
	}
	ip4 := base.To4()
	if ip4 == nil {
		return subnetSpan{}, false
	}
	start := uint32(ip4[0])<<24 | uint32(ip4[1])<<16 | uint32(ip4[2])<<8 | uint32(ip4[3])
	return subnetSpan{start: start, end: start + uint32(size) - 1}, true
}

func overlap(left, right subnetSpan) bool {
	return left.start <= right.end && right.start <= left.end
}

func settingsNetwork(settings inboundSettings) (string, string) {
	network := strings.TrimSpace(settings.Network)
	if network == "" {
		network = defaultNetwork
	}
	mask := strings.TrimSpace(settings.Mask)
	if mask == "" {
		mask = defaultMask
	}
	if _, _, ok := subnetRange(network, mask); !ok {
		return defaultNetwork, defaultMask
	}
	return network, mask
}

func EnsureAvailableNetwork(ib *model.Inbound, others []*model.Inbound) {
	if ib == nil || ib.Protocol != model.OpenVPN {
		return
	}
	parsed, ok := ParseSettings(ib.Settings)
	if !ok {
		return
	}
	network, mask := settingsNetwork(parsed)
	span, ok := spanOf(network, mask)
	if !ok {
		return
	}
	used := make([]subnetSpan, 0, len(others))
	for _, other := range others {
		if other == nil || other.Id == ib.Id || other.Protocol != model.OpenVPN {
			continue
		}
		otherParsed, ok := ParseSettings(other.Settings)
		if !ok {
			continue
		}
		otherNetwork, otherMask := settingsNetwork(otherParsed)
		if otherSpan, ok := spanOf(otherNetwork, otherMask); ok {
			used = append(used, otherSpan)
		}
	}
	conflicts := hostRouteExists(network, mask, tunDeviceName(ib.Id))
	if !conflicts {
		for _, taken := range used {
			if overlap(span, taken) {
				conflicts = true
				break
			}
		}
	}
	if !conflicts {
		return
	}
	candidate, ok := pickFreeNetwork(mask, ib.Id, used)
	if !ok {
		logger.Warningf("openvpn: no free subnet available for inbound %d; keeping %s", ib.Id, subnetCIDR(network, mask))
		return
	}
	logger.Infof("openvpn: subnet %s is already in use on this server; inbound %d will use %s", subnetCIDR(network, mask), ib.Id, subnetCIDR(candidate, mask))
	patched, err := withSettingsNetwork(ib.Settings, candidate)
	if err != nil {
		logger.Warningf("openvpn: cannot update subnet for inbound %d: %v", ib.Id, err)
		return
	}
	ib.Settings = patched
}

func pickFreeNetwork(mask string, id int, used []subnetSpan) (string, bool) {
	const firstThird = 180
	const lastThird = 254
	slots := (lastThird - firstThird + 1) * 256
	for i := 0; i < slots; i++ {
		n := (id + i) % slots
		candidate := fmt.Sprintf("10.%d.%d.0", firstThird+n/256, n%256)
		span, ok := spanOf(candidate, mask)
		if !ok {
			continue
		}
		clash := false
		for _, taken := range used {
			if overlap(span, taken) {
				clash = true
				break
			}
		}
		if clash {
			continue
		}
		if hostRouteExists(candidate, mask, tunDeviceName(id)) {
			continue
		}
		return candidate, true
	}
	return "", false
}

func withSettingsNetwork(raw, network string) (string, error) {
	var settings map[string]any
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return raw, err
	}
	settings["network"] = network
	encoded, err := json.Marshal(settings)
	if err != nil {
		return raw, err
	}
	return string(encoded), nil
}

func InstanceFromInbound(ib *model.Inbound) (Instance, bool) {
	if ib == nil || ib.Protocol != model.OpenVPN {
		return Instance{}, false
	}
	parsed, ok := ParseSettings(ib.Settings)
	if !ok {
		return Instance{}, false
	}
	network := strings.TrimSpace(parsed.Network)
	if network == "" {
		network = defaultNetwork
	}
	mask := strings.TrimSpace(parsed.Mask)
	if mask == "" {
		mask = defaultMask
	}
	if _, _, valid := subnetRange(network, mask); !valid {
		network = defaultNetwork
		mask = defaultMask
	}
	cipher := strings.TrimSpace(parsed.Cipher)
	if cipher == "" {
		cipher = defaultCipher
	}
	authAlg := strings.TrimSpace(parsed.AuthAlg)
	if authAlg == "" {
		authAlg = defaultAuth
	}
	dns := strings.TrimSpace(parsed.DNS)
	if dns == "" {
		dns = defaultDNS
	}
	mtu := parsed.MTU
	if mtu <= 0 {
		mtu = defaultMTU
	}

	accounts := make([]Account, 0, len(parsed.Clients))
	for _, c := range parsed.Clients {
		if !c.Enable {
			continue
		}
		name := sanitizeCommonName(c.Email)
		if name == "" || strings.TrimSpace(c.Password) == "" {
			continue
		}
		if len(accounts) >= maxAccountsPerID {
			break
		}
		account := Account{
			Email:      name,
			Password:   strings.TrimSpace(c.Password),
			QuotaBytes: c.TotalGB,
		}
		if c.ExpiryTime > 0 {
			account.ExpiresUnix = c.ExpiryTime / 1000
		}
		accounts = append(accounts, account)
	}
	if len(accounts) == 0 {
		return Instance{}, false
	}
	slices.SortFunc(accounts, func(a, b Account) int { return strings.Compare(a.Email, b.Email) })
	for i := range accounts {
		accounts[i].StaticIP = StaticIPForIndex(network, mask, i)
	}
	return Instance{
		Id:              ib.Id,
		Tag:             ib.Tag,
		Listen:          ib.Listen,
		Port:            ib.Port,
		Proto:           normalizeProto(parsed.Protocol),
		Cipher:          cipher,
		AuthAlg:         authAlg,
		DNS:             dns,
		Network:         network,
		Mask:            mask,
		MTU:             mtu,
		RedirectGateway: parsed.RedirectGateway,
		PushRoutes:      strings.TrimSpace(parsed.PushRoutes),
		EgressInterface: sanitizeEgressInterface(parsed.EgressInterface),
		Accounts:        accounts,
	}, true
}

func (inst Instance) structuralFingerprint() string {
	return strings.Join([]string{
		BindTo(inst.Listen, inst.Port),
		inst.Proto,
		inst.Cipher,
		inst.AuthAlg,
		inst.DNS,
		inst.Network,
		inst.Mask,
		strconv.Itoa(inst.MTU),
		strconv.FormatBool(inst.RedirectGateway),
		inst.PushRoutes,
		// EgressInterface intentionally excluded: changing egress only needs routing
		// reapply, not an OpenVPN process restart.
	}, "|")
}

func (inst Instance) accountsFingerprint() string {
	pairs := make([]string, 0, len(inst.Accounts))
	for _, a := range inst.Accounts {
		pairs = append(pairs, fmt.Sprintf("%s=%s;ip=%s;q=%d;exp=%d", a.Email, a.Password, a.StaticIP, a.QuotaBytes, a.ExpiresUnix))
	}
	slices.Sort(pairs)
	return strings.Join(pairs, "|")
}
