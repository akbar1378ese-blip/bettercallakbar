package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	json_util "github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
)

func decodeResolvedLog(t *testing.T, raw json_util.RawMessage) map[string]any {
	t.Helper()
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("resolved log config invalid json: %v (%s)", err, string(raw))
	}
	return parsed
}

func TestResolveXrayLogPathsFillsSafeDefaults(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{name: "empty raw", in: ""},
		{name: "null raw", in: "null"},
		{name: "empty object", in: "{}"},
		{name: "empty values", in: `{"access":"","error":"","loglevel":""}`},
		{name: "console access", in: `{"access":"stdout","error":"stderr","loglevel":"info"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved := resolveXrayLogPaths(json_util.RawMessage(tc.in))
			parsed := decodeResolvedLog(t, resolved)
			if parsed["access"] != "none" {
				t.Fatalf("access = %v, want none (%s)", parsed["access"], string(resolved))
			}
			if parsed["loglevel"] != "warning" && parsed["loglevel"] != "info" {
				t.Fatalf("loglevel = %v, want warning (or preserved explicit info)", parsed["loglevel"])
			}
			if errPath, _ := parsed["error"].(string); errPath == "stderr" {
				t.Fatalf("error = %q, should not be a bogus log file path", errPath)
			}
		})
	}
}

func TestResolveXrayLogPathsConfinesCustomFilesAndPreservesSettings(t *testing.T) {
	logDir := filepath.Join(t.TempDir(), "logs")
	t.Setenv("XUI_LOG_FOLDER", logDir)
	resolved := resolveXrayLogPaths(json_util.RawMessage(`{"access":"/etc/custom/access-custom.log","error":"/var/log/other/my-error.log","loglevel":"warning"}`))
	parsed := decodeResolvedLog(t, resolved)
	wantAccess := filepath.Join(logDir, "access-custom.log")
	if parsed["access"] != wantAccess {
		t.Fatalf("access = %v, want %v", parsed["access"], wantAccess)
	}
	wantError := filepath.Join(logDir, "my-error.log")
	if parsed["error"] != wantError {
		t.Fatalf("error = %v, want %v", parsed["error"], wantError)
	}
	if parsed["loglevel"] != "warning" {
		t.Fatalf("loglevel = %v, want warning", parsed["loglevel"])
	}
	if info, err := os.Stat(logDir); err == nil && !info.IsDir() {
		t.Fatalf("unexpected file at log folder")
	}
}
