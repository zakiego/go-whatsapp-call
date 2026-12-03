package relay

import (
	"bytes"
	"net/netip"
	"testing"

	"github.com/zakiego/go-whatsapp-call/internal/capture"
	"github.com/zakiego/go-whatsapp-call/ssrc"
)

func TestRealCallSTUN(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	if c.RelayKey == "" || c.STUN.Allocate == "" {
		t.Skip("capture has no STUN samples")
	}
	key := []byte(c.RelayKey)

	// Every captured message with MI verifies with the key text.
	for name, h := range map[string]string{
		"allocate": c.STUN.Allocate, "allocateSuccess": c.STUN.AllocateSuccess,
		"bindingRequest": c.STUN.BindingRequest, "bindingSuccess": c.STUN.BindingSuccess,
	} {
		if h != "" && !VerifyIntegrity(capture.Hex(t, h), key) {
			t.Errorf("%s: MESSAGE-INTEGRITY doesn't verify", name)
		}
	}

	// Rebuilding the allocate from its parts gives the same bytes, and our
	// subscription and connection ID match the captured ones.
	raw := capture.Hex(t, c.STUN.Allocate)
	m, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	token, _ := m.Get(AttrRelayToken)
	sub, _ := m.Get(AttrStreamSubscription)
	conn, _ := m.Get(AttrConnectionID)
	if want := Subscription(ssrc.RelayPlan(c.CallID, c.SenderLID)); !bytes.Equal(sub, want) {
		t.Errorf("subscription\n got %x\nwant %x", want, sub)
	}
	relay := netip.MustParseAddrPort(c.RelayAddr)
	if cid := ConnectionID(relay); !bytes.Equal(cid[:], conn) {
		t.Errorf("connection ID %x, captured %x", cid, conn)
	}
	var cid [8]byte
	copy(cid[:], conn)
	if got := Allocate(m.TxID, token, sub, cid, key); !bytes.Equal(got, raw) {
		t.Errorf("allocate\n got %x\nwant %x", got, raw)
	}

	br, _ := Parse(capture.Hex(t, c.STUN.BindingRequest))
	if got := BindingSuccess(br.TxID, key); !bytes.Equal(got, capture.Hex(t, c.STUN.BindingSuccess)) {
		t.Errorf("binding success\n got %x\nwant %s", got, c.STUN.BindingSuccess)
	}
	ka, _ := Parse(capture.Hex(t, c.STUN.Keepalive))
	if got := Keepalive(ka.TxID); !bytes.Equal(got, capture.Hex(t, c.STUN.Keepalive)) {
		t.Errorf("keepalive %x", got)
	}
	ok, _ := Parse(capture.Hex(t, c.STUN.AllocateSuccess))
	if ok.Type != TypeAllocateSuccess {
		t.Errorf("allocate success type %#x", ok.Type)
	}
}

func TestConnectionIDExample(t *testing.T) {
	got := ConnectionID(netip.MustParseAddrPort("192.0.2.10:3480"))
	want := [8]byte{0x00, 0x01, 0x2c, 0x8a, 0xe1, 0x12, 0xa6, 0x48}
	if got != want {
		t.Fatalf("got %x, want %x", got, want)
	}
}

func TestBuildParseRoundTrip(t *testing.T) {
	var tx TxID
	copy(tx[:], "abcdefghijkl")
	key := []byte("0123456789abcdef01234567")
	b := Allocate(tx, []byte{1, 2, 3}, Subscription([9]uint32{1, 2, 3, 4, 5, 6, 7, 8, 9}), [8]byte{0, 1}, key)
	if len(b)%4 != 0 || !VerifyIntegrity(b, key) {
		t.Fatal("bad framing or integrity")
	}
	m, err := Parse(b)
	if err != nil || m.Type != TypeAllocate || m.TxID != tx || len(m.Attrs) != 4 {
		t.Fatalf("parse: %+v %v", m, err)
	}
	if tok, _ := m.Get(AttrRelayToken); !bytes.Equal(tok, []byte{1, 2, 3}) {
		t.Fatalf("token %x", tok)
	}
}
