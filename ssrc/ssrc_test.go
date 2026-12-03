package ssrc

import (
	"strings"
	"testing"

	"github.com/zakiego/go-whatsapp-call/internal/capture"
)

// Our uplink SSRC in a recorded call must come out of the derivation. The
// test reports which LID form and slot produced it.
func TestRealCallSSRC(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	user := c.SenderLID[:strings.IndexByte(c.SenderLID, ':')]
	found := false
	for _, lid := range []string{c.SenderLID, user + "@lid"} {
		for i, s := range RelayPlan(c.CallID, lid) {
			if s == c.UplinkSSRC {
				t.Logf("uplink SSRC %#08x = lid %q, plan entry %d (slot %d)", s, lid, i, RelaySlots[i])
				found = true
			}
		}
	}
	if !found {
		t.Errorf("uplink SSRC %#08x not derived from %q", c.UplinkSSRC, c.SenderLID)
	}
}

func TestParticipantStable(t *testing.T) {
	a := Participant("ABC", "1:2@lid", 0)
	if a != Participant("ABC", "1:2@lid", 0) {
		t.Fatal("not deterministic")
	}
	if a == Participant("ABC", "1:2@lid", 1) || a == Participant("ABC", "1:3@lid", 0) {
		t.Fatal("slot or LID doesn't change the SSRC")
	}
}
