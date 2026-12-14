package xray

import (
	"strings"
	"testing"
)

const testVLESSID = "b831381d-6324-4d53-ad4f-8cda48b30811"

func TestValidateOutboundConfig_RejectsPublicPlaintextVLESS(t *testing.T) {
	publicPlaintext := `{
		"protocol": "vless",
		"settings": {"address": "1.2.3.4", "port": 443, "id": "` + testVLESSID + `", "encryption": "none"},
		"streamSettings": {"network": "tcp", "security": "none"}
	}`
	if err := ValidateOutboundConfig([]byte(publicPlaintext)); err == nil {
		t.Fatal("public plaintext VLESS must be rejected by stock xray-core")
	}
	if OutboundRequiresExternalCoreRestart([]byte(publicPlaintext)) {
		t.Fatal("public plaintext VLESS must not force a special restart path")
	}

	privatePlaintext := `{
		"protocol": "vless",
		"settings": {"address": "10.0.0.1", "port": 443, "id": "` + testVLESSID + `", "encryption": "none"},
		"streamSettings": {"network": "tcp", "security": "none"}
	}`
	if err := ValidateOutboundConfig([]byte(privatePlaintext)); err != nil {
		t.Fatalf("private plaintext VLESS must stay valid: %v", err)
	}

	publicTLS := `{
		"protocol": "vless",
		"settings": {"address": "1.2.3.4", "port": 443, "id": "` + testVLESSID + `", "encryption": "none"},
		"streamSettings": {"network": "tcp", "security": "tls", "tlsSettings": {"serverName": "example.com"}}
	}`
	if err := ValidateOutboundConfig([]byte(publicTLS)); err != nil {
		t.Fatalf("TLS-secured public VLESS must stay valid: %v", err)
	}
}

func TestValidateOutboundConfig_DoesNotMaskOtherFailures(t *testing.T) {
	if err := ValidateOutboundConfig([]byte(`{"protocol":`)); err == nil {
		t.Fatal("malformed outbound JSON must still be rejected")
	}

	unknown := []byte(`{"protocol":"definitely-not-a-protocol","settings":{},"tag":"bad"}`)
	if err := ValidateOutboundConfig(unknown); err == nil {
		t.Fatal("unknown outbound protocol must still be rejected")
	}
	if !strings.Contains("vless without TLS", "vless") {
		t.Fatal("sanity")
	}
}
