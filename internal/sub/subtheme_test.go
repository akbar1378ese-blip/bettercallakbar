package sub

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedSubThemeParses(t *testing.T) {
	tmpl, err := loadEmbeddedSubTheme()
	if err != nil {
		t.Fatalf("loadEmbeddedSubTheme: %v", err)
	}
	if tmpl == nil {
		t.Fatal("loadEmbeddedSubTheme returned nil template")
	}
	if tmpl.Lookup("ourenus.html") == nil {
		t.Fatal("embedded template has no ourenus.html root")
	}
}

func TestEmbeddedSubThemeRendersVpnSection(t *testing.T) {
	tmpl, err := loadEmbeddedSubTheme()
	if err != nil {
		t.Fatalf("loadEmbeddedSubTheme: %v", err)
	}
	data := map[string]any{
		"sId":      "sub123",
		"subUrl":   "https://panel.example/sub/sub123",
		"links":    []string{},
		"emails":   []string{},
		"wireguard": []WireguardConfigEntry{
			{Email: "wg@example.com", Remark: "wg", Endpoint: "1.2.3.4:51820", Address: "10.0.0.2/32", DownloadURL: "https://panel.example/sub/sub123/wireguard/wg@example.com.conf"},
		},
		"openvpn": []OpenvpnConfigEntry{
			{Email: "ovpn@example.com", Remark: "ovpn", Username: "ovpn@example.com", Password: "secret", Server: "1.2.3.4", Port: 1194, Protocol: "udp", Cipher: "AES-256-GCM", DownloadURL: "https://panel.example/sub/sub123/openvpn/ovpn@example.com"},
		},
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "ourenus.html", data); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		`id="vpnsec"`,
		"ovpn@example.com",
		"secret",
		"wg@example.com",
		"/sub/sub123/openvpn/ovpn@example.com",
		"/sub/sub123/wireguard/wg@example.com.conf",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered theme missing %q", want)
		}
	}
}

func TestEmbeddedSubThemeHidesVpnSectionWhenEmpty(t *testing.T) {
	tmpl, err := template.New("ourenus.html").ParseFS(subThemeFS, "subtheme/ourenus.html")
	if err != nil {
		t.Fatalf("ParseFS: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "ourenus.html", map[string]any{
		"sId":    "sub123",
		"subUrl": "https://panel.example/sub/sub123",
		"links":  []string{},
		"emails": []string{},
	}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	if strings.Contains(buf.String(), `id="vpnsec"`) {
		t.Fatal("vpn section rendered with no vpn entries")
	}
}

func TestShippedSubTemplateMatchesEmbeddedTheme(t *testing.T) {
	shipped, err := os.ReadFile(filepath.Join("..", "..", "sub_templates", "ourenus", "index.html"))
	if err != nil {
		t.Fatalf("read shipped theme: %v", err)
	}
	embedded, err := subThemeFS.ReadFile("subtheme/ourenus.html")
	if err != nil {
		t.Fatalf("read embedded theme: %v", err)
	}
	if !bytes.Equal(shipped, embedded) {
		t.Fatal("shipped sub theme drifted from the embedded theme; copy internal/sub/subtheme/ourenus.html over sub_templates/ourenus/index.html")
	}
}

func TestShippedSubTemplateRendersVpnCredentials(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "sub_templates", "ourenus", "index.html"))
	if err != nil {
		t.Fatalf("read shipped theme: %v", err)
	}
	tmpl, err := template.New("ourenus.html").Parse(string(body))
	if err != nil {
		t.Fatalf("shipped theme does not parse: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "ourenus.html", map[string]any{
		"sId":    "sub123",
		"subUrl": "https://panel.example/sub/sub123",
		"links":  []string{},
		"emails": []string{},
		"openvpn": []OpenvpnConfigEntry{
			{Email: "ovpn@example.com", Remark: "ovpn", Username: "ovpn@example.com", Password: "secret", Server: "1.2.3.4", Port: 1194, Protocol: "udp", Cipher: "AES-256-GCM", Auth: "SHA256", DownloadURL: "https://panel.example/sub/sub123/openvpn/ovpn@example.com"},
		},
	}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	out := buf.String()
	for _, want := range []string{`id="vpnsec"`, "ovpn@example.com", "secret", `data-c="secret"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("shipped theme missing %q", want)
		}
	}
}

func TestRenderWireguardClientConfig(t *testing.T) {
	conf := renderWireguardClientConfig(
		"privkey",
		"10.0.0.2/32",
		"1.1.1.1, 1.0.0.1",
		1420,
		"psk",
		"pubkey",
		"vpn.example.com:51820",
		25,
		"my peer",
	)
	required := []string{
		"[Interface]",
		"PrivateKey = privkey",
		"Address = 10.0.0.2/32",
		"DNS = 1.1.1.1, 1.0.0.1",
		"MTU = 1420",
		"[Peer]",
		"PublicKey = pubkey",
		"PresharedKey = psk",
		"Endpoint = vpn.example.com:51820",
		"PersistentKeepalive = 25",
	}
	for _, want := range required {
		if !strings.Contains(conf, want) {
			t.Fatalf("wireguard config missing %q:\n%s", want, conf)
		}
	}
}
