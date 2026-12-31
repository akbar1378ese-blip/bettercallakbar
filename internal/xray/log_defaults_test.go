package xray

import (
	"encoding/json"
	"testing"
)

func decodeLogTemplate(t *testing.T, raw string) map[string]any {
	t.Helper()
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("invalid hardened json: %v", err)
	}
	logMap, ok := cfg["log"].(map[string]any)
	if !ok {
		t.Fatalf("missing log object in %s", raw)
	}
	return logMap
}

func TestHardenXrayLogTemplateLegacyDefaults(t *testing.T) {
	raw := `{"log":{"access":"./access.log","error":"./error.log","loglevel":"info"},"inbounds":[]}`
	updated, changed, err := HardenXrayLogTemplate(raw)
	if err != nil {
		t.Fatalf("HardenXrayLogTemplate: %v", err)
	}
	if !changed {
		t.Fatal("expected legacy log defaults to change")
	}
	logMap := decodeLogTemplate(t, updated)
	if logMap["access"] != "none" {
		t.Fatalf("access = %v, want none", logMap["access"])
	}
	if logMap["loglevel"] != "warning" {
		t.Fatalf("loglevel = %v, want warning", logMap["loglevel"])
	}
	if logMap["error"] != "./error.log" {
		t.Fatalf("error path was overwritten: %v", logMap["error"])
	}
}

func TestHardenXrayLogTemplateNormalizesEmptyAndSpecialValues(t *testing.T) {
	raw := `{"log":{"access":"  ","loglevel":"debug"}}`
	updated, changed, err := HardenXrayLogTemplate(raw)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	logMap := decodeLogTemplate(t, updated)
	if logMap["access"] != "none" || logMap["loglevel"] != "warning" {
		t.Fatalf("unexpected log config: %#v", logMap)
	}

	rawUpper := `{"log":{"access":"NONE","logLevel":"warning"}}`
	updatedUpper, changedUpper, err := HardenXrayLogTemplate(rawUpper)
	if err != nil || !changedUpper {
		t.Fatalf("uppercase none changed=%v err=%v", changedUpper, err)
	}
	upperMap := decodeLogTemplate(t, updatedUpper)
	if upperMap["access"] != "none" {
		t.Fatalf("access = %v, want none", upperMap["access"])
	}
	if _, ok := upperMap["logLevel"]; !ok {
		t.Fatalf("existing logLevel key must be preserved: %#v", upperMap)
	}
}

func TestHardenXrayLogTemplatePreservesCustomSettings(t *testing.T) {
	raw := `{"log":{"access":"/var/log/x-ui/custom-access.log","loglevel":"error"},"outbounds":[]}`
	updated, changed, err := HardenXrayLogTemplate(raw)
	if err != nil {
		t.Fatalf("HardenXrayLogTemplate: %v", err)
	}
	if changed || updated != raw {
		t.Fatalf("custom log settings were modified: %s", updated)
	}

	noLog := `{"inbounds":[],"outbounds":[]}`
	if got, changed, err := HardenXrayLogTemplate(noLog); err != nil || changed || got != noLog {
		t.Fatalf("template without log block changed: %q changed=%v err=%v", got, changed, err)
	}

	if _, _, err := HardenXrayLogTemplate("not json"); err == nil {
		t.Fatal("expected invalid json error")
	}
}
