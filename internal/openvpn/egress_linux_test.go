//go:build linux

package openvpn

import "testing"

func TestManagedEgressTunNameIsStable(t *testing.T) {
	if ManagedEgressTunName != "xuiovpneg0" {
		t.Fatalf("managed egress TUN name changed to %q; the panel TUN inbound and the frontend default must stay in sync", ManagedEgressTunName)
	}
}
