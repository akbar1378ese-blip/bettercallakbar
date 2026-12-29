package service

import (
	"encoding/json"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestEnsureBlockedOutboundAppendsMissingBlockedOutbound(t *testing.T) {
	cfg := &xray.Config{
		OutboundConfigs: json_util.RawMessage(`[{"protocol":"freedom","tag":"direct"}]`),
		RouterConfig:    json_util.RawMessage(`{"rules":[{"type":"field","outboundTag":"blocked"}]}`),
	}
	ensureBlockedOutbound(cfg)
	var outbounds []map[string]any
	if err := json.Unmarshal(cfg.OutboundConfigs, &outbounds); err != nil {
		t.Fatal(err)
	}
	if len(outbounds) != 2 {
		t.Fatalf("outbound count = %d, want 2", len(outbounds))
	}
	last := outbounds[1]
	if last["protocol"] != "blackhole" || last["tag"] != "blocked" {
		t.Fatalf("appended outbound = %v", last)
	}
	ensureBlockedOutbound(cfg)
	var after []map[string]any
	if err := json.Unmarshal(cfg.OutboundConfigs, &after); err != nil {
		t.Fatal(err)
	}
	if len(after) != 2 {
		t.Fatalf("ensure must be idempotent, outbounds = %d", len(after))
	}
}

func TestEnsureBlockedOutboundSkipsWhenRuleMissing(t *testing.T) {
	cfg := &xray.Config{
		OutboundConfigs: json_util.RawMessage(`[{"protocol":"freedom","tag":"direct"}]`),
		RouterConfig:    json_util.RawMessage(`{"rules":[{"type":"field","outboundTag":"direct"}]}`),
	}
	ensureBlockedOutbound(cfg)
	var outbounds []map[string]any
	if err := json.Unmarshal(cfg.OutboundConfigs, &outbounds); err != nil {
		t.Fatal(err)
	}
	if len(outbounds) != 1 {
		t.Fatalf("outbound count = %d, want 1", len(outbounds))
	}
}
