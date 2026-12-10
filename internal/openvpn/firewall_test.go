//go:build linux

package openvpn

import "testing"

func TestEgressNoticeSurvivesRepeatedTicks(t *testing.T) {
	forgetEgressLogState(42)
	t.Cleanup(func() { forgetEgressLogState(42) })

	noticeEgressPending(42, ManagedEgressTunName)
	egressLogState.Lock()
	first := egressLogState.notice[42]
	egressLogState.Unlock()
	if first != "pending:"+ManagedEgressTunName {
		t.Fatalf("pending notice = %q, want %q", first, "pending:"+ManagedEgressTunName)
	}

	noticeEgressPending(42, ManagedEgressTunName)
	egressLogState.Lock()
	again := egressLogState.notice[42]
	egressLogState.Unlock()
	if again != first {
		t.Fatalf("repeated tick changed the notice to %q", again)
	}

	recordEgressApplied(42, "10.8.0.0/24", ManagedEgressTunName)
	egressLogState.Lock()
	applied, notice := egressLogState.applied[42], egressLogState.notice[42]
	egressLogState.Unlock()
	if applied != ManagedEgressTunName {
		t.Fatalf("applied egress = %q, want %q", applied, ManagedEgressTunName)
	}
	if notice != "" {
		t.Fatalf("a successful apply must clear the pending notice, got %q", notice)
	}
}
