package openvpn

import (
	"os"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestParseStatus(t *testing.T) {
	data := []byte(strings.Join([]string{
		"TITLE,OpenVPN 2.6",
		"TIME,Mon Dec  1 00:00:00 2026,1700000000",
		"HEADER,CLIENT_LIST,Common Name,Real Address,Virtual Address,Virtual IPv6 Address,Bytes Received,Bytes Sent,Connected Since,Connected Since (time_t),Username,Client ID,Peer ID,Data Channel Cipher",
		"CLIENT_LIST,alice,1.2.3.4:5555,10.8.0.2,,100,200,now,1700000000,alice,1,0,AES-256-GCM",
		"CLIENT_LIST,bob,1.2.3.5:5556,10.8.0.3,,50,60,now,1700000000,bob,2,0,AES-256-GCM",
		"HEADER,ROUTING_TABLE,Virtual Address,Common Name,Real Address,Last Ref,Last Ref (time_t)",
		"ROUTING_TABLE,10.8.0.2,alice,1.2.3.4:5555,now,1700000000",
		"GLOBAL_STATS,Max bcast/mcast queue length,0",
		"END",
	}, "\n"))

	got := parseStatus(data)
	if len(got) != 2 {
		t.Fatalf("parseStatus returned %d entries, want 2", len(got))
	}
	alice := got["alice"]
	if alice.Received != 100 || alice.Sent != 200 || !alice.Online {
		t.Fatalf("alice counters = %+v", alice)
	}
	bob := got["bob"]
	if bob.Received != 50 || bob.Sent != 60 || !bob.Online {
		t.Fatalf("bob counters = %+v", bob)
	}
}

func TestParseStatusMissingHeader(t *testing.T) {
	if got := parseStatus([]byte("CLIENT_LIST,alice,1.2.3.4,10.8.0.2,,1,2,now,0,alice\nEND\n")); len(got) != 0 {
		t.Fatalf("parseStatus without header returned %d entries, want 0", len(got))
	}
}

func TestSanitizeEgressInterface(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "plain", input: "xray0", want: "xray0"},
		{name: "trimmed", input: "  wg0  ", want: "wg0"},
		{name: "dotted", input: "tun0.100", want: "tun0.100"},
		{name: "empty", input: "   ", want: ""},
		{name: "too long", input: "this-interface-name-is-too-long", want: ""},
		{name: "rejects space", input: "wg0 extra", want: ""},
		{name: "rejects shell", input: "wg0;reboot", want: ""},
		{name: "rejects slash", input: "../wg0", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeEgressInterface(tc.input); got != tc.want {
				t.Fatalf("sanitizeEgressInterface(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestRenderServerConfigAddsMSSFixForTunnelEgress(t *testing.T) {
	paths := instancePaths{Config: "server.conf", Status: "status.log", Users: "users.json", CCD: "ccd", MgmtPass: "mgmt.pass", IPPool: "ipp.txt", Log: "openvpn.log"}
	pki := pkiPaths{CACert: "ca.crt", ServerCrt: "server.crt", ServerKey: "server.key", TLSCrypt: "ta.key"}
	inst := Instance{
		Id:              3,
		Port:            1194,
		Proto:           "udp",
		Cipher:          "AES-256-GCM",
		AuthAlg:         "SHA256",
		Network:         "10.8.0.0",
		Mask:            "255.255.255.0",
		MTU:             1500,
		EgressInterface: "xray0",
		Accounts:        []Account{{Email: "alice", Password: "secret", StaticIP: "10.8.0.2"}},
	}
	conf := renderServerConfig(inst, paths, pki, 9999)
	if !strings.Contains(conf, "mssfix 1360") {
		t.Fatalf("tunnel egress config must clamp MSS:\n%s", conf)
	}
	if strings.Contains(renderServerConfig(Instance{Id: 4, Port: 1194, Proto: "udp", Cipher: "AES-256-GCM", AuthAlg: "SHA256", Network: "10.8.0.0", Mask: "255.255.255.0", MTU: 1500, Accounts: inst.Accounts}, paths, pki, 9999), "mssfix") {
		t.Fatal("host-default egress must not clamp MSS")
	}
}

func TestRenderServerConfig(t *testing.T) {
	inst := Instance{
		Id:      1,
		Tag:     "ovpn",
		Port:    1194,
		Proto:   "udp",
		Cipher:  "AES-256-GCM",
		AuthAlg: "SHA256",
		DNS:     "1.1.1.1,8.8.8.8",
		Network: "10.8.0.0",
		Mask:    "255.255.255.0",
		MTU:     1500,
		Accounts: []Account{
			{Email: "alice", Password: "secret", StaticIP: "10.8.0.2"},
		},
	}
	paths := instancePaths{
		Dir:      t.TempDir(),
		Config:   "server.conf",
		Status:   "status.log",
		Users:    "users.json",
		CCD:      "ccd",
		MgmtPass: "mgmt.pass",
		IPPool:   "ipp.txt",
		Log:      "openvpn.log",
	}
	pki := pkiPaths{
		CACert:    "ca.crt",
		ServerCrt: "server.crt",
		ServerKey: "server.key",
		TLSCrypt:  "ta.key",
	}

	conf := renderServerConfig(inst, paths, pki, 9999)
	required := []string{
		"port 1194",
		"proto udp",
		"server 10.8.0.0 255.255.255.0",
		"ca ca.crt",
		"cert server.crt",
		"key server.key",
		"tls-crypt ta.key",
		"auth-user-pass-verify",
		"verify-client-cert none",
		"username-as-common-name",
		"management 127.0.0.1 9999 mgmt.pass",
		"push \"dhcp-option DNS 1.1.1.1\"",
		"push \"dhcp-option DNS 8.8.8.8\"",
	}
	for _, want := range required {
		if !strings.Contains(conf, want) {
			t.Fatalf("server config missing %q:\n%s", want, conf)
		}
	}
}

func TestRenderClientConfig(t *testing.T) {
	dir := t.TempDir()
	pki, err := ensurePKI(dir)
	if err != nil {
		t.Fatalf("ensurePKI: %v", err)
	}
	inst := Instance{
		Port:    1194,
		Proto:   "udp",
		Cipher:  "AES-256-GCM",
		AuthAlg: "SHA256",
	}
	conf := RenderClientConfig(inst, pki, "vpn.example.com")
	required := []string{
		"client",
		"remote vpn.example.com 1194",
		"auth-user-pass",
		"setenv CLIENT_CERT 0",
		"data-ciphers AES-256-GCM",
		"<ca>",
		"</ca>",
		"<tls-crypt>",
		"</tls-crypt>",
	}
	for _, want := range required {
		if !strings.Contains(conf, want) {
			t.Fatalf("client config missing %q:\n%s", want, conf)
		}
	}
}

func TestRenderClientConfigInlinesCredentials(t *testing.T) {
	pki, err := ensurePKI(t.TempDir())
	if err != nil {
		t.Fatalf("ensurePKI: %v", err)
	}
	inst := Instance{Port: 1194, Proto: "udp", Cipher: "AES-256-GCM", AuthAlg: "SHA256"}

	conf := RenderClientConfigForUser(inst, pki, "vpn.example.com", "alice", "s3cret")
	required := []string{
		"<auth-user-pass>",
		"alice",
		"s3cret",
		"</auth-user-pass>",
	}
	for _, want := range required {
		if !strings.Contains(conf, want) {
			t.Fatalf("client config missing %q:\n%s", want, conf)
		}
	}
	if strings.Contains(conf, "\nauth-user-pass\n") {
		t.Fatalf("client config still prompts for credentials:\n%s", conf)
	}

	anonymous := RenderClientConfigForUser(inst, pki, "vpn.example.com", "", "")
	if strings.Contains(anonymous, "<auth-user-pass>") {
		t.Fatalf("anonymous client config inlined empty credentials:\n%s", anonymous)
	}
	if !strings.Contains(anonymous, "\nauth-user-pass\n") {
		t.Fatalf("anonymous client config lost the prompt:\n%s", anonymous)
	}
}

func TestVerifyCredentials(t *testing.T) {
	dir := t.TempDir()
	users := dir + "/users.json"
	if err := writeCredentials(users, []Account{{Email: "alice", Password: "s3cret"}}); err != nil {
		t.Fatalf("writeCredentials: %v", err)
	}
	good := dir + "/good.txt"
	if err := os.WriteFile(good, []byte("alice\ns3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !VerifyCredentials(users, good) {
		t.Fatal("VerifyCredentials rejected valid credentials")
	}
	bad := dir + "/bad.txt"
	if err := os.WriteFile(bad, []byte("alice\nwrong\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if VerifyCredentials(users, bad) {
		t.Fatal("VerifyCredentials accepted invalid credentials")
	}
}

func TestAccountForEmail(t *testing.T) {
	ib := &model.Inbound{
		Protocol: model.OpenVPN,
		Settings: `{"clients":[{"email":"a@example.com","password":"pw","enable":true}]}`,
	}
	account, ok := AccountForEmail(ib, "a@example.com")
	if !ok || account.Password != "pw" {
		t.Fatalf("AccountForEmail = %+v, %v", account, ok)
	}
	if _, ok := AccountForEmail(ib, "missing@example.com"); ok {
		t.Fatal("AccountForEmail found a missing account")
	}
}
