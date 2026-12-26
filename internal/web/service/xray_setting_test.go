package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUnwrapXrayTemplateConfig(t *testing.T) {
	real := `{"log":{},"inbounds":[],"outbounds":[],"routing":{}}`

	t.Run("passes through a clean config", func(t *testing.T) {
		if got := UnwrapXrayTemplateConfig(real); got != real {
			t.Fatalf("clean config was modified: %s", got)
		}
	})

	t.Run("passes through invalid JSON unchanged", func(t *testing.T) {
		in := "not json at all"
		if got := UnwrapXrayTemplateConfig(in); got != in {
			t.Fatalf("invalid input was modified: %s", got)
		}
	})

	t.Run("unwraps one layer of response-shaped wrapper", func(t *testing.T) {
		wrapper := `{"inboundTags":["tag"],"outboundTestUrl":"x","xraySetting":` + real + `}`
		got := UnwrapXrayTemplateConfig(wrapper)
		if !equalJSON(t, got, real) {
			t.Fatalf("want %s, got %s", real, got)
		}
	})

	t.Run("unwraps multiple stacked layers", func(t *testing.T) {
		lvl1 := `{"xraySetting":` + real + `}`
		lvl2 := `{"xraySetting":` + lvl1 + `}`
		lvl3 := `{"xraySetting":` + lvl2 + `}`
		got := UnwrapXrayTemplateConfig(lvl3)
		if !equalJSON(t, got, real) {
			t.Fatalf("want %s, got %s", real, got)
		}
	})

	t.Run("handles an xraySetting stored as a JSON-encoded string", func(t *testing.T) {
		encoded, _ := json.Marshal(real) // becomes a quoted string
		wrapper := `{"xraySetting":` + string(encoded) + `}`
		got := UnwrapXrayTemplateConfig(wrapper)
		if !equalJSON(t, got, real) {
			t.Fatalf("want %s, got %s", real, got)
		}
	})

	t.Run("does not unwrap when top level already has real xray keys", func(t *testing.T) {
		// Pathological but defensible: if a user's actual config somehow
		// has both the real keys and an unrelated `xraySetting` key, we
		// must not strip it.
		in := `{"inbounds":[],"xraySetting":{"some":"thing"}}`
		got := UnwrapXrayTemplateConfig(in)
		if got != in {
			t.Fatalf("should have left real config alone, got %s", got)
		}
	})

	t.Run("stops at a reasonable depth", func(t *testing.T) {
		// Build a deeper-than-maxDepth chain that ends at something
		// non-wrapped, and confirm we end up at some valid JSON (we
		// don't loop forever and we don't blow the stack).
		s := real
		for range 16 {
			s = `{"xraySetting":` + s + `}`
		}
		got := UnwrapXrayTemplateConfig(s)
		if !strings.Contains(got, `"inbounds"`) && !strings.Contains(got, `"xraySetting"`) {
			t.Fatalf("unexpected tail: %s", got)
		}
	})
}

func equalJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var va, vb any
	if err := json.Unmarshal([]byte(a), &va); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(b), &vb); err != nil {
		return false
	}
	ja, _ := json.Marshal(va)
	jb, _ := json.Marshal(vb)
	return string(ja) == string(jb)
}

// firstRuleOutbound parses the (post-hoisted) config and returns
// routing.rules[0].outboundTag, or "" if anything is missing.
func firstRuleOutbound(t *testing.T, raw string) string {
	t.Helper()
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("unmarshal cfg: %v", err)
	}
	routing, _ := cfg["routing"].(map[string]any)
	rules, _ := routing["rules"].([]any)
	if len(rules) == 0 {
		return ""
	}
	first, _ := rules[0].(map[string]any)
	tag, _ := first["outboundTag"].(string)
	return tag
}

func TestEnsureStatsRouting_HoistsApiRuleFromMiddle(t *testing.T) {
	// #4113 repro shape: admin added a cascade outbound and put a
	// catch-all routing rule above the api rule. stats query path
	// gets starved by the catch-all unless we hoist the api rule.
	in := `{
		"routing": {
			"rules": [
				{"type":"field","inboundTag":["inbound-vless"],"outboundTag":"vless-cascade"},
				{"type":"field","inboundTag":["api"],"outboundTag":"api"},
				{"type":"field","outboundTag":"blocked","ip":["geoip:private"]}
			]
		}
	}`
	out, err := EnsureStatsRouting(in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := firstRuleOutbound(t, out); got != "api" {
		t.Fatalf("api rule should be at index 0 after hoist, got first outboundTag = %q\nfull: %s", got, out)
	}
}

func TestEnsureStatsRouting_NoOpWhenAlreadyFirst(t *testing.T) {
	// Don't churn the JSON when nothing needs fixing — same string in,
	// same string out. Lets the diff in the panel UI stay quiet for
	// well-formed configs.
	in := `{"routing":{"rules":[{"type":"field","inboundTag":["api"],"outboundTag":"api"},{"type":"field","outboundTag":"blocked","ip":["geoip:private"]}]}}`
	out, err := EnsureStatsRouting(in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out != in {
		t.Fatalf("expected unchanged input, got: %s", out)
	}
}

func TestEnsureStatsRouting_InsertsDefaultWhenMissing(t *testing.T) {
	// Some admins delete the api rule by accident. Re-add a default
	// at the front so stats keep working after the next save.
	in := `{"routing":{"rules":[{"type":"field","outboundTag":"vless-cascade","inboundTag":["inbound-vless"]}]}}`
	out, err := EnsureStatsRouting(in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := firstRuleOutbound(t, out); got != "api" {
		t.Fatalf("default api rule should be inserted at index 0, got %q\nfull: %s", got, out)
	}
	// The original rule should still be there, just shifted.
	var cfg map[string]any
	json.Unmarshal([]byte(out), &cfg)
	rules := cfg["routing"].(map[string]any)["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("expected 2 rules after insert, got %d: %v", len(rules), rules)
	}
}

func TestEnsureStatsRouting_NoRoutingBlock(t *testing.T) {
	// Pathological but possible: empty config or one without a routing
	// section. Don't crash, and create the section with the api rule.
	in := `{"log":{}}`
	out, err := EnsureStatsRouting(in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := firstRuleOutbound(t, out); got != "api" {
		t.Fatalf("api rule should be created when routing was missing, got %q\nfull: %s", got, out)
	}
}

func TestEnsureStatsRouting_InvalidJsonReturnsAsIs(t *testing.T) {
	// SaveXraySetting calls CheckXrayConfig before this helper, so
	// invalid JSON shouldn't reach us in practice — but be defensive
	// about garbage in (return same garbage out plus an error) so the
	// caller can choose to skip the hoist instead of corrupting input.
	in := "definitely not json"
	out, err := EnsureStatsRouting(in)
	if err == nil {
		t.Fatalf("expected error for invalid json, got none")
	}
	if out != in {
		t.Fatalf("expected raw passthrough on error, got %q", out)
	}
}

func TestEnsureStatsRouting_AcceptsInboundTagAsString(t *testing.T) {
	// Some manually-edited configs use a single string instead of an
	// array for inboundTag. Make sure we still recognize the api rule.
	in := `{"routing":{"rules":[{"type":"field","inboundTag":["other"],"outboundTag":"vless-cascade"},{"type":"field","inboundTag":"api","outboundTag":"api"}]}}`
	out, err := EnsureStatsRouting(in)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got := firstRuleOutbound(t, out); got != "api" {
		t.Fatalf("api rule with string-form inboundTag should hoist to front, got %q\nfull: %s", got, out)
	}
}

func TestValidateOutboundTags(t *testing.T) {
	t.Run("accepts unique non-empty tags", func(t *testing.T) {
		outbounds := []json.RawMessage{
			json.RawMessage(`{"tag":"direct","protocol":"freedom"}`),
			json.RawMessage(`{"tag":"blocked","protocol":"blackhole"}`),
		}
		if err := validateOutboundTags(outbounds); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("rejects an empty tag", func(t *testing.T) {
		outbounds := []json.RawMessage{
			json.RawMessage(`{"tag":"direct","protocol":"freedom"}`),
			json.RawMessage(`{"protocol":"blackhole"}`),
		}
		err := validateOutboundTags(outbounds)
		if err == nil || !strings.Contains(err.Error(), "empty tag") {
			t.Fatalf("want empty-tag error, got %v", err)
		}
	})

	t.Run("rejects a duplicate tag", func(t *testing.T) {
		outbounds := []json.RawMessage{
			json.RawMessage(`{"tag":"direct","protocol":"freedom"}`),
			json.RawMessage(`{"tag":"direct","protocol":"blackhole"}`),
		}
		err := validateOutboundTags(outbounds)
		if err == nil || !strings.Contains(err.Error(), "duplicate outbound tag") {
			t.Fatalf("want duplicate-tag error, got %v", err)
		}
	})
}

func TestCheckXrayConfigRejectsDuplicateOutboundTags(t *testing.T) {
	service := &XraySettingService{}
	config := `{"outbounds":[{"tag":"a","protocol":"freedom","settings":{}},{"tag":"a","protocol":"blackhole","settings":{}}]}`
	err := service.CheckXrayConfig(config)
	if err == nil || !strings.Contains(err.Error(), "duplicate outbound tag") {
		t.Fatalf("want duplicate-tag rejection, got %v", err)
	}
}

func TestCheckXrayConfigAcceptsPublicPlaintextVLESSOutbound(t *testing.T) {
	service := &XraySettingService{}
	config := `{"outbounds":[{"tag":"مستقیم هلند","protocol":"vless","settings":{"address":"194.29.79.197","port":25263,"id":"523031fd-9d67-445f-940b-71d5839f1863","flow":"","encryption":"none"},"streamSettings":{"network":"ws","security":"none","wsSettings":{"path":"/","headers":{"Host":"holand.majidinet.ir"}}}}]}`
	if err := service.CheckXrayConfig(config); err != nil {
		t.Fatalf("public plaintext VLESS outbound must be accepted: %v", err)
	}
}

func TestCheckXrayConfigAcceptsLegacyShadowsocksOutbound(t *testing.T) {
	service := &XraySettingService{}
	config := `{"outbounds":[{"tag":"turk tun","protocol":"shadowsocks","settings":{"servers":[{"address":"1.2.3.4","port":8388,"method":"2022-blake3-aes-128-gcm","password":"secret"}]}}]}`
	if err := service.CheckXrayConfig(config); err != nil {
		t.Fatalf("legacy shadowsocks outbound must be accepted and normalized: %v", err)
	}
}

func TestCheckXrayConfigStillRejectsPublicPlaintextTrojanOutbound(t *testing.T) {
	service := &XraySettingService{}
	config := `{"outbounds":[{"tag":"plain-trojan","protocol":"trojan","settings":{"servers":[{"address":"194.29.79.197","port":443,"password":"secret"}]},"streamSettings":{"network":"tcp","security":"none"}}]}`
	if err := service.CheckXrayConfig(config); err == nil {
		t.Fatal("public plaintext Trojan outbound must still be rejected")
	}
}
