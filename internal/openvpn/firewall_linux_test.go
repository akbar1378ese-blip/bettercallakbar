//go:build linux

package openvpn

import "testing"

func TestEgressRouteTableIDIsStableAndIsolated(t *testing.T) {
	seen := make(map[int]int)
	for id := 0; id < 512; id++ {
		table := egressRouteTableID(id)
		if table < 1000 {
			t.Fatalf("inbound %d maps to reserved table %d", id, table)
		}
		if other, duplicate := seen[table]; duplicate {
			t.Fatalf("inbounds %d and %d share routing table %d", other, id, table)
		}
		seen[table] = id
		if got := egressRouteTableID(id); got != table {
			t.Fatalf("inbound %d is not stable: %d != %d", id, got, table)
		}
	}
}

func TestEgressRouteTableIDHandlesNegativeID(t *testing.T) {
	if got, want := egressRouteTableID(-9), egressRouteTableID(9); got != want {
		t.Fatalf("negative id table = %d, want %d", got, want)
	}
}
