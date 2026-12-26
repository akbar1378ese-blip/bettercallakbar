package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRemoteGetDbBackupSuccess(t *testing.T) {
	payload := []byte("SQLite format 3\x00 backup-bytes")
	var gotAuth, gotPath, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=node1.example.com-2053_2026-12-26_120000.db")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "verify", "secret-token"), nil)
	backup, err := r.GetDbBackup(context.Background())
	if err != nil {
		t.Fatalf("GetDbBackup() error = %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/panel/api/server/getDb" {
		t.Fatalf("request = %s %s, want GET /panel/api/server/getDb", gotMethod, gotPath)
	}
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("Authorization = %q, want Bearer secret-token", gotAuth)
	}
	if backup.Filename != "node1.example.com-2053_2026-12-26_120000.db" {
		t.Fatalf("Filename = %q", backup.Filename)
	}
	if string(backup.Data) != string(payload) {
		t.Fatalf("Data = %q, want %q", backup.Data, payload)
	}
}

func TestRemoteGetDbBackupHonorsBasePath(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Disposition", `attachment; filename="sub.db"`)
		_, _ = w.Write([]byte("db"))
	}))
	defer srv.Close()

	n := nodeForPlainServer(t, srv, "verify", "tok")
	n.BasePath = "/panelx"
	r := NewRemote(n, nil)
	if _, err := r.GetDbBackup(context.Background()); err != nil {
		t.Fatalf("GetDbBackup() error = %v", err)
	}
	if gotPath != "/panelx/panel/api/server/getDb" {
		t.Fatalf("path = %q, want /panelx/panel/api/server/getDb", gotPath)
	}
}

func TestRemoteGetDbBackupEnvelopeError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte(`{"success":false,"msg":"checkpoint failed"}`))
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "verify", "tok"), nil)
	_, err := r.GetDbBackup(context.Background())
	if err == nil || !strings.Contains(err.Error(), "checkpoint failed") {
		t.Fatalf("GetDbBackup() error = %v, want node message checkpoint failed", err)
	}
}

func TestRemoteGetDbBackupHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("not found"))
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "verify", "tok"), nil)
	_, err := r.GetDbBackup(context.Background())
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("GetDbBackup() error = %v, want HTTP 404 with body snippet", err)
	}
}

func TestRemoteGetDbBackupEmptyBodyIsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment; filename=empty.db")
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "verify", "tok"), nil)
	if _, err := r.GetDbBackup(context.Background()); err == nil || !strings.Contains(err.Error(), "empty backup") {
		t.Fatalf("GetDbBackup() error = %v, want empty backup error", err)
	}
}

func TestRemoteGetDbBackupRequiresCredentials(t *testing.T) {
	reached := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		_, _ = w.Write([]byte("db"))
	}))
	defer srv.Close()

	r := NewRemote(nodeForPlainServer(t, srv, "verify", ""), nil)
	if _, err := r.GetDbBackup(context.Background()); err == nil {
		t.Fatal("GetDbBackup() error = nil, want missing token error")
	}
	if reached {
		t.Fatal("node was contacted without credentials")
	}
}

func TestRemoteGetDbBackupFilenames(t *testing.T) {
	cases := []struct {
		name        string
		nodeName    string
		disposition string
		contentType string
		body        []byte
		wantName    string
		wantSuffix  string
	}{
		{
			name:        "quoted filename",
			nodeName:    "n1",
			disposition: `attachment; filename="panel.example.com_2026-12-26_120000.db"`,
			body:        []byte("db"),
			wantName:    "panel.example.com_2026-12-26_120000.db",
		},
		{
			name:        "rfc5987 filename star",
			nodeName:    "n1",
			disposition: `attachment; filename*=UTF-8''node%201_dump.dump`,
			body:        []byte("dump"),
			wantName:    "node-1_dump.dump",
		},
		{
			name:        "path traversal stripped",
			nodeName:    "n1",
			disposition: `attachment; filename="../../etc/passwd"`,
			body:        []byte("db"),
			wantName:    "etc-passwd",
		},
		{
			name:        "fallback sqlite name",
			nodeName:    "de fra 1",
			disposition: "",
			contentType: "application/octet-stream",
			body:        []byte("SQLite format 3"),
			wantSuffix:  "_YYYY-MM-DD_HHMMSS.db",
		},
		{
			name:        "fallback postgres dump name",
			nodeName:    "node-eu",
			disposition: "",
			contentType: "application/octet-stream",
			body:        []byte("PGDMP\x01rest"),
			wantSuffix:  "_YYYY-MM-DD_HHMMSS.dump",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.contentType != "" {
					w.Header().Set("Content-Type", tc.contentType)
				}
				if tc.disposition != "" {
					w.Header().Set("Content-Disposition", tc.disposition)
				}
				_, _ = w.Write(tc.body)
			}))
			defer srv.Close()

			n := nodeForPlainServer(t, srv, "verify", "tok")
			n.Name = tc.nodeName
			backup, err := NewRemote(n, nil).GetDbBackup(context.Background())
			if err != nil {
				t.Fatalf("GetDbBackup() error = %v", err)
			}
			if tc.wantName != "" && backup.Filename != tc.wantName {
				t.Fatalf("Filename = %q, want %q", backup.Filename, tc.wantName)
			}
			if tc.wantSuffix != "" {
				if !strings.HasPrefix(backup.Filename, "de-fra-1_") && strings.HasPrefix(tc.nodeName, "de") {
					t.Fatalf("Filename = %q, want sanitized node name prefix", backup.Filename)
				}
				if !strings.HasPrefix(backup.Filename, "node-eu_") && strings.HasPrefix(tc.nodeName, "node") {
					t.Fatalf("Filename = %q, want sanitized node name prefix", backup.Filename)
				}
				if !strings.HasSuffix(backup.Filename, strings.TrimPrefix(tc.wantSuffix, "_YYYY-MM-DD_HHMMSS")) {
					t.Fatalf("Filename = %q, want extension suffix %q", backup.Filename, tc.wantSuffix)
				}
				if backup.Filename != sanitizeRemoteBackupFilename(backup.Filename) {
					t.Fatalf("Filename = %q, not a sanitized download filename", backup.Filename)
				}
			}
		})
	}
}
