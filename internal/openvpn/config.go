package openvpn

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
)

type instancePaths struct {
	Dir      string
	Config   string
	Status   string
	Users    string
	CCD      string
	MgmtPass string
	IPPool   string
	Log      string
}

func rootDir() string {
	return filepath.Join(config.GetBinFolderPath(), "openvpn")
}

func pkiDir() string {
	return filepath.Join(rootDir(), "pki")
}

func pathsForID(id int) instancePaths {
	dir := filepath.Join(rootDir(), fmt.Sprintf("inbound-%d", id))
	return instancePaths{
		Dir:      dir,
		Config:   filepath.Join(dir, "server.conf"),
		Status:   filepath.Join(dir, "status.log"),
		Users:    filepath.Join(dir, "users.json"),
		CCD:      filepath.Join(dir, "ccd"),
		MgmtPass: filepath.Join(dir, "mgmt.pass"),
		IPPool:   filepath.Join(dir, "ipp.txt"),
		Log:      filepath.Join(dir, "openvpn.log"),
	}
}

type credentialsFile struct {
	Users map[string]string `json:"users"`
}

func writeCredentials(path string, accounts []Account) error {
	users := make(map[string]string, len(accounts))
	for _, a := range accounts {
		if a.Email == "" || a.Password == "" {
			continue
		}
		users[a.Email] = a.Password
	}
	payload, err := json.MarshalIndent(credentialsFile{Users: users}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o640)
}

func readCredentials(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var parsed credentialsFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	if parsed.Users == nil {
		parsed.Users = map[string]string{}
	}
	return parsed.Users, nil
}

func writeCCD(dir string, accounts []Account, mask string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	wanted := make(map[string]struct{}, len(accounts))
	for _, a := range accounts {
		if a.Email == "" || a.StaticIP == "" {
			continue
		}
		wanted[a.Email] = struct{}{}
		body := fmt.Sprintf("ifconfig-push %s %s\n", a.StaticIP, mask)
		if err := os.WriteFile(filepath.Join(dir, a.Email), []byte(body), 0o640); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if _, keep := wanted[entry.Name()]; keep {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
	return nil
}

func managementPassword(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		value := strings.TrimSpace(string(data))
		if value != "" {
			return value, nil
		}
	}
	value := GeneratePassword()
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		return "", err
	}
	return value, nil
}

func renderServerConfig(inst Instance, paths instancePaths, pki pkiPaths, mgmtPort int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "port %d\n", inst.Port)
	if inst.Listen != "" && inst.Listen != "0.0.0.0" && inst.Listen != "::" {
		fmt.Fprintf(&b, "local %s\n", inst.Listen)
	}
	fmt.Fprintf(&b, "proto %s\n", inst.Proto)
	fmt.Fprintf(&b, "dev %s\n", tunDeviceName(inst.Id))
	b.WriteString("dev-type tun\n")
	b.WriteString("topology subnet\n")
	fmt.Fprintf(&b, "server %s %s\n", inst.Network, inst.Mask)
	fmt.Fprintf(&b, "ifconfig-pool-persist %s\n", paths.IPPool)
	fmt.Fprintf(&b, "ca %s\n", pki.CACert)
	fmt.Fprintf(&b, "cert %s\n", pki.ServerCrt)
	fmt.Fprintf(&b, "key %s\n", pki.ServerKey)
	fmt.Fprintf(&b, "tls-crypt %s\n", pki.TLSCrypt)
	b.WriteString("dh none\n")
	fmt.Fprintf(&b, "data-ciphers %s\n", dataCiphers(inst.Cipher))
	fmt.Fprintf(&b, "cipher %s\n", inst.Cipher)
	fmt.Fprintf(&b, "auth %s\n", inst.AuthAlg)
	b.WriteString("keepalive 10 120\n")
	b.WriteString("persist-key\n")
	b.WriteString("persist-tun\n")
	fmt.Fprintf(&b, "tun-mtu %d\n", inst.MTU)
	fmt.Fprintf(&b, "status %s 10\n", paths.Status)
	fmt.Fprintf(&b, "management 127.0.0.1 %d %s\n", mgmtPort, paths.MgmtPass)
	b.WriteString("script-security 2\n")
	fmt.Fprintf(&b, "auth-user-pass-verify %s via-file\n", authCommand(paths.Users))
	b.WriteString("verify-client-cert none\n")
	b.WriteString("username-as-common-name\n")
	b.WriteString("duplicate-cn\n")
	fmt.Fprintf(&b, "client-config-dir %s\n", paths.CCD)
	b.WriteString("client-to-client\n")
	fmt.Fprintf(&b, "log-append %s\n", paths.Log)
	for _, option := range dnsPushOptions(inst.DNS) {
		fmt.Fprintf(&b, "push \"%s\"\n", option)
	}
	if inst.RedirectGateway {
		b.WriteString("push \"redirect-gateway def1 bypass-dhcp\"\n")
	}
	for _, route := range strings.Split(inst.PushRoutes, "\n") {
		trimmed := strings.TrimSpace(route)
		if trimmed == "" {
			continue
		}
		fmt.Fprintf(&b, "push \"route %s\"\n", trimmed)
	}
	if inst.EgressInterface != "" {
		b.WriteString("mssfix 1360\n")
	}
	b.WriteString("verb 3\n")
	if inst.Proto == "udp" {
		b.WriteString("explicit-exit-notify 1\n")
	}
	return b.String()
}

func dataCiphers(primary string) string {
	preferred := []string{primary, "AES-256-GCM", "AES-128-GCM", "CHACHA20-POLY1305"}
	seen := make(map[string]struct{}, len(preferred))
	out := make([]string, 0, len(preferred))
	for _, c := range preferred {
		if c == "" {
			continue
		}
		if _, dup := seen[c]; dup {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return strings.Join(out, ":")
}

func dnsPushOptions(dns string) []string {
	servers := strings.FieldsFunc(dns, func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
	options := make([]string, 0, len(servers))
	for _, server := range servers {
		trimmed := strings.TrimSpace(server)
		if trimmed == "" {
			continue
		}
		options = append(options, "dhcp-option DNS "+trimmed)
	}
	return options
}

func authCommand(usersPath string) string {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		exe = "x-ui"
	}
	cmd := exe + " openvpn-auth " + usersPath
	return strconv.Quote(cmd)
}

func tunDeviceName(id int) string {
	name := fmt.Sprintf("tun-x%d", id)
	if len(name) > 15 {
		return name[:15]
	}
	return name
}

func subnetCIDR(network, mask string) string {
	base, size, ok := subnetRange(network, mask)
	if !ok || size <= 0 {
		return ""
	}
	ones := 32
	for size > 1 {
		size >>= 1
		ones--
	}
	return fmt.Sprintf("%s/%d", base.String(), ones)
}

func RenderClientConfig(inst Instance, pki pkiPaths, host string) string {
	return RenderClientConfigForUser(inst, pki, host, "", "")
}

func RenderClientConfigForUser(inst Instance, pki pkiPaths, host, username, password string) string {
	var b strings.Builder
	b.WriteString("client\n")
	b.WriteString("dev tun\n")
	fmt.Fprintf(&b, "proto %s\n", inst.Proto)
	fmt.Fprintf(&b, "remote %s %d\n", host, inst.Port)
	b.WriteString("resolv-retry infinite\n")
	b.WriteString("nobind\n")
	b.WriteString("persist-key\n")
	b.WriteString("persist-tun\n")
	b.WriteString("remote-cert-tls server\n")
	b.WriteString("setenv CLIENT_CERT 0\n")
	b.WriteString("setenv UV_OPENVPN 1\n")
	fmt.Fprintf(&b, "data-ciphers %s\n", dataCiphers(inst.Cipher))
	fmt.Fprintf(&b, "cipher %s\n", inst.Cipher)
	fmt.Fprintf(&b, "auth %s\n", inst.AuthAlg)
	b.WriteString("verb 3\n")
	if username != "" && password != "" {
		b.WriteString("<auth-user-pass>\n")
		b.WriteString(username)
		b.WriteString("\n")
		b.WriteString(password)
		b.WriteString("\n</auth-user-pass>\n")
	} else {
		b.WriteString("auth-user-pass\n")
	}
	b.WriteString(pki.caPEM())
	b.WriteString(pki.tlsCryptPEM())
	return b.String()
}

func ensureInstanceDir(paths instancePaths) error {
	if err := os.MkdirAll(paths.CCD, 0o750); err != nil {
		return err
	}
	return os.MkdirAll(paths.Dir, 0o750)
}

func writeInstanceFiles(inst Instance, paths instancePaths, pki pkiPaths, mgmtPort int) error {
	if err := ensureInstanceDir(paths); err != nil {
		return err
	}
	if err := writeCredentials(paths.Users, inst.Accounts); err != nil {
		return err
	}
	if err := writeCCD(paths.CCD, inst.Accounts, inst.Mask); err != nil {
		return err
	}
	if _, err := managementPassword(paths.MgmtPass); err != nil {
		return err
	}
	content := renderServerConfig(inst, paths, pki, mgmtPort)
	return os.WriteFile(paths.Config, []byte(content), 0o640)
}

type statusCounters struct {
	Received int64
	Sent     int64
	Online   bool
}

func parseStatus(data []byte) map[string]statusCounters {
	out := map[string]statusCounters{}
	var header []string
	clientV1 := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		fields := strings.Split(trimmed, ",")
		switch fields[0] {
		case "HEADER":
			if len(fields) > 1 && fields[1] == "CLIENT_LIST" {
				header = fields[2:]
				clientV1 = false
			}
		case "CLIENT_LIST":
			if len(header) == 0 {
				continue
			}
			record := make(map[string]string, len(header))
			for i, name := range header {
				if 1+i >= len(fields) {
					break
				}
				record[name] = fields[1+i]
			}
			name := record["Common Name"]
			if name == "" {
				name = record["Username"]
			}
			if name == "" {
				continue
			}
			received, _ := strconv.ParseInt(record["Bytes Received"], 10, 64)
			sent, _ := strconv.ParseInt(record["Bytes Sent"], 10, 64)
			current := out[name]
			current.Received += received
			current.Sent += sent
			current.Online = true
			out[name] = current
		case "Common Name":
			if len(fields) >= 4 && strings.Contains(trimmed, "Bytes Received") && strings.Contains(trimmed, "Bytes Sent") {
				header = fields
				clientV1 = true
			}
		case "ROUTING TABLE", "GLOBAL STATS", "END", "OpenVPN CLIENT LIST", "Updated", "TITLE", "TIME":
			if fields[0] == "ROUTING TABLE" || fields[0] == "GLOBAL STATS" || fields[0] == "END" {
				clientV1 = false
				if fields[0] == "END" {
					return out
				}
			}
		default:
			if clientV1 && len(header) > 0 {
				record := make(map[string]string, len(header))
				for i, name := range header {
					if i >= len(fields) {
						break
					}
					record[name] = fields[i]
				}
				name := record["Common Name"]
				if name == "" {
					name = record["Username"]
				}
				if name == "" {
					continue
				}
				received, _ := strconv.ParseInt(record["Bytes Received"], 10, 64)
				sent, _ := strconv.ParseInt(record["Bytes Sent"], 10, 64)
				current := out[name]
				current.Received += received
				current.Sent += sent
				current.Online = true
				out[name] = current
			}
		}
	}
	return out
}

func readStatus(path string) map[string]statusCounters {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]statusCounters{}
	}
	return parseStatus(data)
}
