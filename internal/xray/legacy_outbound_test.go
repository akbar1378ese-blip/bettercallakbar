package xray

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalizeLegacyOutbound_Shadowsocks(t *testing.T) {
	legacy := []byte(`{"tag":"turk tun","protocol":"shadowsocks","settings":{"servers":[{"address":"1.2.3.4","port":8388,"method":"2022-blake3-aes-128-gcm","password":"secret","uot":true}]},"streamSettings":{"network":"tcp"}}`)
	normalized := NormalizeLegacyOutbound(legacy)
	if err := ValidateOutboundConfig(normalized); err != nil {
		t.Fatalf("normalized shadowsocks outbound must build: %v (%s)", err, normalized)
	}
	if OutboundRequiresExternalCoreRestart(normalized) {
		t.Fatal("normalized shadowsocks outbound must not require external-core restart")
	}

	var ob map[string]any
	if err := json.Unmarshal(normalized, &ob); err != nil {
		t.Fatal(err)
	}
	settings, ok := ob["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings missing: %s", normalized)
	}
	if _, hasLegacy := settings["servers"]; hasLegacy {
		t.Fatal("legacy servers key must be removed")
	}
	for key, want := range map[string]any{
		"address":  "1.2.3.4",
		"port":     float64(8388),
		"method":   "2022-blake3-aes-128-gcm",
		"password": "secret",
		"uot":      true,
	} {
		if settings[key] != want {
			t.Fatalf("settings[%q] = %v, want %v", key, settings[key], want)
		}
	}
	if ob["tag"] != "turk tun" {
		t.Fatalf("tag = %v, want turk tun", ob["tag"])
	}

	if again := NormalizeLegacyOutbound(normalized); string(again) != string(normalized) {
		t.Fatalf("normalized outbound must be stable, got %s", again)
	}
}

func TestNormalizeLegacyOutbound_FlatUnchangedAndInvalidUnchanged(t *testing.T) {
	flat := []byte(`{"tag":"ss","protocol":"shadowsocks","settings":{"address":"1.2.3.4","port":8388,"method":"aes-256-gcm","password":"secret"}}`)
	if got := NormalizeLegacyOutbound(flat); string(got) != string(flat) {
		t.Fatalf("flat outbound changed: %s", got)
	}

	broken := []byte(`{"protocol":`)
	if got := NormalizeLegacyOutbound(broken); string(got) != string(broken) {
		t.Fatalf("invalid JSON changed: %s", got)
	}
}

func TestNormalizeLegacyOutbound_OtherNestedProtocols(t *testing.T) {
	cases := []struct {
		name     string
		outbound string
		key      string
	}{
		{
			name:     "trojan",
			outbound: `{"tag":"t","protocol":"trojan","settings":{"servers":[{"address":"1.2.3.4","port":443,"password":"pw"}]},"streamSettings":{"network":"tcp","security":"tls"}}`,
			key:      "servers",
		},
		{
			name:     "socks",
			outbound: `{"tag":"s","protocol":"socks","settings":{"servers":[{"address":"1.2.3.4","port":1080,"users":[{"user":"u","pass":"p"}]}]}}`,
			key:      "servers",
		},
		{
			name:     "http",
			outbound: `{"tag":"h","protocol":"http","settings":{"servers":[{"address":"1.2.3.4","port":8080,"users":[{"user":"u","pass":"p"}]}],"headers":{"Host":"example.com"}}}`,
			key:      "servers",
		},
		{
			name:     "vmess",
			outbound: `{"tag":"v","protocol":"vmess","settings":{"vnext":[{"address":"1.2.3.4","port":443,"users":[{"id":"b831381d-6324-4d53-ad4f-8cda48b30811"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}`,
			key:      "vnext",
		},
		{
			name:     "vless",
			outbound: `{"tag":"vl","protocol":"vless","settings":{"vnext":[{"address":"1.2.3.4","port":443,"users":[{"id":"b831381d-6324-4d53-ad4f-8cda48b30811","encryption":"none"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}`,
			key:      "vnext",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeLegacyOutbound([]byte(tc.outbound))
			if err := ValidateOutboundConfig(got); err != nil {
				t.Fatalf("normalized %s outbound must build: %v (%s)", tc.name, err, got)
			}
			var ob map[string]any
			if err := json.Unmarshal(got, &ob); err != nil {
				t.Fatal(err)
			}
			settings := ob["settings"].(map[string]any)
			if _, hasLegacy := settings[tc.key]; hasLegacy {
				t.Fatalf("legacy %s key must be removed: %s", tc.key, got)
			}
			if settings["address"] != "1.2.3.4" {
				t.Fatalf("flat address missing: %s", got)
			}
		})
	}
}

func TestNormalizeLegacyOutboundConfig(t *testing.T) {
	legacy := `{"outbounds":[{"tag":"direct","protocol":"freedom"},{"tag":"turk tun","protocol":"shadowsocks","settings":{"servers":[{"address":"1.2.3.4","port":8388,"method":"aes-256-gcm","password":"secret"}]}}]}`
	updated, changed := NormalizeLegacyOutboundConfig(legacy)
	if !changed {
		t.Fatal("legacy config must be reported as changed")
	}
	if strings.Contains(updated, `"servers"`) {
		t.Fatalf("legacy servers key must be removed: %s", updated)
	}
	if again, changedAgain := NormalizeLegacyOutboundConfig(updated); changedAgain || again != updated {
		t.Fatalf("normalized config must be stable: changed=%v %s", changedAgain, again)
	}
}
