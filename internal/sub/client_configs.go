package sub

import (
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/openvpn"
	wgutil "github.com/mhsanaei/3x-ui/v3/internal/util/wireguard"
)

type WireguardConfigEntry struct {
	Email           string
	Remark          string
	Tag             string
	Address         string
	DNS             string
	Endpoint        string
	ServerPublicKey string
	PresharedKey    string
	MTU             int
	KeepAlive       int
	Filename        string
	DownloadURL     string
	Config          string
}

type OpenvpnConfigEntry struct {
	Email       string
	Remark      string
	Tag         string
	Username    string
	Password    string
	Server      string
	Port        int
	Protocol    string
	Cipher      string
	Auth        string
	DNS         string
	Network     string
	Filename    string
	DownloadURL string
	Config      string
}

func configDownloadURL(subURL, kind, email string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(subURL), "/")
	if trimmed == "" {
		return ""
	}
	suffix := ""
	switch kind {
	case "wireguard":
		suffix = ".conf"
	case "openvpn":
		suffix = ".ovpn"
	}
	return trimmed + "/" + kind + "/" + urlPathEscape(email) + suffix
}

func urlPathEscape(value string) string {
	return strings.NewReplacer("%", "%25", "/", "%2F", "?", "%3F", "#", "%23", " ", "%20").Replace(value)
}

func safeFilename(email string) string {
	replaced := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_").Replace(email)
	if replaced == "" {
		return "config"
	}
	return replaced
}

func (s *SubService) BuildWireguardConfigs(subID, subURL string) []WireguardConfigEntry {
	inbounds, err := s.getInboundsBySubId(subID)
	if err != nil {
		return nil
	}
	var out []WireguardConfigEntry
	for _, inbound := range inbounds {
		if inbound.Protocol != model.WireGuard {
			continue
		}
		settings := s.linkSettings(inbound)
		serverPublicKey := ""
		if secretKey, ok := settings["secretKey"].(string); ok && secretKey != "" {
			if derived, err := wgutil.PublicKeyFromPrivate(secretKey); err == nil {
				serverPublicKey = derived
			}
		}
		dns := "1.1.1.1, 1.0.0.1"
		if value, ok := settings["dns"].(string); ok && strings.TrimSpace(value) != "" {
			dns = value
		}
		mtu := 0
		if value, ok := settings["mtu"].(float64); ok && value > 0 {
			mtu = int(value)
		}
		endpointHost := s.resolveInboundAddress(inbound)
		endpoint := endpointHost + ":" + strconv.Itoa(inbound.Port)
		for _, client := range s.matchingClients(inbound, subID) {
			if !client.Enable {
				continue
			}
			privateKey := client.PrivateKey
			if privateKey == "" {
				privateKey = client.Password
			}
			if privateKey == "" {
				continue
			}
			address := "10.0.0.2/32"
			if len(client.AllowedIPs) > 0 && strings.TrimSpace(client.AllowedIPs[0]) != "" {
				address = client.AllowedIPs[0]
			}
			remark := strings.TrimSpace(inbound.Remark)
			if remark == "" {
				remark = inbound.Tag
			}
			config := renderWireguardClientConfig(privateKey, address, dns, mtu, client.PreSharedKey, serverPublicKey, endpoint, client.KeepAlive, remark+" - "+client.Email)
			out = append(out, WireguardConfigEntry{
				Email:           client.Email,
				Remark:          remark,
				Tag:             inbound.Tag,
				Address:         address,
				DNS:             dns,
				Endpoint:        endpoint,
				ServerPublicKey: serverPublicKey,
				PresharedKey:    client.PreSharedKey,
				MTU:             mtu,
				KeepAlive:       client.KeepAlive,
				Filename:        safeFilename(client.Email) + ".conf",
				DownloadURL:     configDownloadURL(subURL, "wireguard", client.Email),
				Config:          config,
			})
		}
	}
	return out
}

func (s *SubService) BuildOpenvpnConfigs(subID, subURL string) []OpenvpnConfigEntry {
	inbounds, err := s.getInboundsBySubId(subID)
	if err != nil {
		return nil
	}
	var out []OpenvpnConfigEntry
	for _, inbound := range inbounds {
		if inbound.Protocol != model.OpenVPN {
			continue
		}
		parsed, ok := openvpn.ParseSettings(inbound.Settings)
		if !ok {
			continue
		}
		endpointHost := s.resolveInboundAddress(inbound)
		remark := strings.TrimSpace(inbound.Remark)
		if remark == "" {
			remark = inbound.Tag
		}
		for _, client := range s.matchingClients(inbound, subID) {
			if !client.Enable {
				continue
			}
			username := openvpn.CanonicalUsername(client.Email)
			password := ""
			for _, raw := range parsed.Clients {
				if openvpn.CanonicalUsername(raw.Email) == username {
					password = strings.TrimSpace(raw.Password)
					break
				}
			}
			if username == "" || password == "" {
				continue
			}
			entryConfig, configErr := openvpn.ClientConfigForUser(inbound, endpointHost, username, password)
			if configErr != nil || strings.TrimSpace(entryConfig) == "" {
				continue
			}
			out = append(out, OpenvpnConfigEntry{
				Email:       client.Email,
				Remark:      remark,
				Tag:         inbound.Tag,
				Username:    username,
				Password:    password,
				Server:      endpointHost,
				Port:        inbound.Port,
				Protocol:    normalizeOpenvpnProto(parsed.Protocol),
				Cipher:      parsed.Cipher,
				Auth:        parsed.AuthAlg,
				DNS:         parsed.DNS,
				Network:     parsed.Network,
				Filename:    safeFilename(client.Email) + ".ovpn",
				DownloadURL: configDownloadURL(subURL, "openvpn", client.Email),
				Config:      entryConfig,
			})
		}
	}
	return out
}

func normalizeOpenvpnProto(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "tcp") {
		return "tcp"
	}
	return "udp"
}

func renderWireguardClientConfig(privateKey, address, dns string, mtu int, presharedKey, serverPublicKey, endpoint string, keepAlive int, remark string) string {
	lines := []string{
		"[Interface]",
		"PrivateKey = " + privateKey,
		"Address = " + address,
		"DNS = " + dns,
	}
	if mtu > 0 {
		lines = append(lines, "MTU = "+strconv.Itoa(mtu))
	}
	lines = append(lines, "")
	if remark != "" {
		lines = append(lines, "# "+remark)
	}
	lines = append(lines, "[Peer]", "PublicKey = "+serverPublicKey)
	if presharedKey != "" {
		lines = append(lines, "PresharedKey = "+presharedKey)
	}
	lines = append(lines, "AllowedIPs = 0.0.0.0/0, ::/0", "Endpoint = "+endpoint)
	if keepAlive > 0 {
		lines = append(lines, "PersistentKeepalive = "+strconv.Itoa(keepAlive))
	}
	return strings.Join(lines, "\n")
}

func (s *SubService) buildClientConfigs(subID string, subURL string) ([]WireguardConfigEntry, []OpenvpnConfigEntry) {
	wireguard := s.BuildWireguardConfigs(subID, subURL)
	openvpnEntries := s.BuildOpenvpnConfigs(subID, subURL)
	if len(wireguard) == 0 && len(openvpnEntries) == 0 {
		return nil, nil
	}
	return wireguard, openvpnEntries
}
