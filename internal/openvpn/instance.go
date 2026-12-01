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
