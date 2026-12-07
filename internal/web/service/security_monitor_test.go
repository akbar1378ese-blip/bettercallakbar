package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcNetAddress(t *testing.T) {
	tests := []struct {
		name string
		hex  string
		ipv6 bool
		want string
		ok   bool
	}{
		{name: "ipv4", hex: "0101A8C0", want: "192.168.1.1", ok: true},
		{name: "ipv4 loopback", hex: "0100007F", want: "127.0.0.1", ok: true},
		{name: "ipv4 short", hex: "0101", ok: false},
		{name: "ipv4 invalid", hex: "zzzzzzzz", ok: false},
		{name: "ipv6 loopback", hex: "00000000000000000000000001000000", ipv6: true, want: "::1", ok: true},
		{name: "ipv6 public", hex: "60480120000060480000000088880000", ipv6: true, want: "2001:4860:4860::8888", ok: true},
		{name: "ipv6 mapped ipv4", hex: "0000000000000000ffff0000057100CB", ipv6: true, want: "203.0.113.5", ok: true},
		{name: "ipv6 short", hex: "0100", ipv6: true, ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, ok := parseProcNetAddress(tt.hex, tt.ipv6)
			if ok != tt.ok {
				t.Fatalf("parseProcNetAddress(%q) ok = %v, want %v", tt.hex, ok, tt.ok)
			}
			if !ok {
				return
			}
			if got := addr.String(); got != tt.want {
				t.Fatalf("parseProcNetAddress(%q) = %q, want %q", tt.hex, got, tt.want)
			}
		})
	}
}

func TestReadProcNetTCP(t *testing.T) {
	fixture := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1
   1: 0100007F:1F90 0101A8C0:0050 01 00000000:00000000 00:00000000 00000000     0        0 2
   2: 0100007F:1F90 0501A8C0:0050 03 00000000:00000000 00:00000000 00000000     0        0 3
   3: 0100007F:1F90 0901A8C0:0050 06 00000000:00000000 00:00000000 00000000     0        0 4
   4: 0100007F:1F90 0100007F:0050 01 00000000:00000000 00:00000000 00000000     0        0 5
   5: 0100007F:C350 057100CB:01BB 01 00000000:00000000 00:00000000 00000000     0        0 6
`
	path := filepath.Join(t.TempDir(), "tcp")
	if err := os.WriteFile(path, []byte(fixture), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	stats, total, err := readProcNetTCP(path, false)
	if err != nil {
		t.Fatalf("readProcNetTCP: %v", err)
	}
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}

	first := stats["192.168.1.1"]
	if first == nil {
		t.Fatal("missing stats for 192.168.1.1")
	}
	if first.Total != 1 || first.Established != 1 || first.SynRecv != 0 {
		t.Fatalf("192.168.1.1 = %+v, want total 1 established 1 syn 0", first)
	}

	halfOpen := stats["192.168.1.5"]
	if halfOpen == nil {
		t.Fatal("missing stats for 192.168.1.5")
	}
	if halfOpen.Total != 1 || halfOpen.Established != 0 || halfOpen.SynRecv != 1 {
		t.Fatalf("192.168.1.5 = %+v, want total 1 established 0 syn 1", halfOpen)
	}

	closed := stats["192.168.1.9"]
	if closed != nil {
		t.Fatalf("closed connection should not be counted, got %+v", closed)
	}

	if _, ok := stats["127.0.0.1"]; ok {
		t.Fatal("loopback remote should be skipped")
	}

	if outbound := stats["203.0.113.5"]; outbound != nil {
		t.Fatalf("outbound connection should not be counted, got %+v", outbound)
	}
}

func TestNormalizeSecurityIP(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{input: "8.8.8.8", want: "8.8.8.8", ok: true},
		{input: " ::ffff:8.8.8.8 ", want: "8.8.8.8", ok: true},
		{input: "2001:4860:4860::8888", want: "2001:4860:4860::8888", ok: true},
		{input: "", ok: false},
		{input: "0.0.0.0", ok: false},
		{input: "127.0.0.1", ok: false},
		{input: "::1", ok: false},
		{input: "224.0.0.1", ok: false},
		{input: "not-an-ip", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			addr, ok := normalizeSecurityIP(tt.input)
			if ok != tt.ok {
				t.Fatalf("normalizeSecurityIP(%q) ok = %v, want %v", tt.input, ok, tt.ok)
			}
			if ok && addr.String() != tt.want {
				t.Fatalf("normalizeSecurityIP(%q) = %q, want %q", tt.input, addr.String(), tt.want)
			}
		})
	}
}
