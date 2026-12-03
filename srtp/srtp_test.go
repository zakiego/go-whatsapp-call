package srtp

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/zakiego/go-whatsapp-call/internal/capture"
)

// A recorded call: our encryption must reproduce every uplink packet byte for
// byte, and decrypt them back.
func TestRealCallUplink(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	keys, err := DeriveE2E(capture.Hex(t, c.CallKeyHex), c.SenderLID)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.UplinkWire) == 0 || len(c.UplinkWire) != len(c.UplinkClear) {
		t.Fatalf("capture has %d wire and %d clear packets", len(c.UplinkWire), len(c.UplinkClear))
	}
	for i := range c.UplinkWire {
		wire, clear := capture.Hex(t, c.UplinkWire[i]), capture.Hex(t, c.UplinkClear[i])
		got, err := keys.Protect(clear, 0, DefaultTagLen)
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		if !bytes.Equal(got, wire) {
			t.Fatalf("packet %d: Protect\n got %x\nwant %x", i, got, wire)
		}
		back, err := keys.Unprotect(wire, 0, DefaultTagLen)
		if err != nil {
			t.Fatalf("packet %d: Unprotect: %v", i, err)
		}
		if !bytes.Equal(back, clear) {
			t.Fatalf("packet %d: Unprotect\n got %x\nwant %x", i, back, clear)
		}
	}
}

// The peer's packets decrypt with keys derived from the peer's LID. Which
// form of the LID the peer uses (bare or device-qualified) is what this test
// pins down.
func TestRealCallDownlink(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	if len(c.DownlinkWire) == 0 {
		t.Skip("capture has no downlink packets")
	}
	key := capture.Hex(t, c.CallKeyHex)
	wire := capture.Hex(t, c.DownlinkWire[0])
	h, err := HeaderLen(wire)
	if err != nil {
		t.Fatal(err)
	}
	user := c.PeerLID[:bytes.IndexByte([]byte(c.PeerLID), '@')]
	candidates := []string{c.PeerLID, user + ":0@lid"}
	for _, lid := range candidates {
		keys, _ := DeriveE2E(key, lid)
		body := wire[:len(wire)-DefaultTagLen]
		clear, _ := keys.Decrypt(body, 0)
		_, tagErr := keys.Unprotect(wire, 0, DefaultTagLen)
		t.Logf("lid %-28s first payload byte %02x, MI tag ok=%v", lid, clear[h], tagErr == nil)
		for i, want := range c.DownlinkClr {
			w := capture.Hex(t, want)
			if bytes.HasPrefix(clear, w[:min(len(w), len(clear))]) && len(w) > h {
				t.Logf("  matches recorded cleartext %d", i)
			}
		}
	}
}

// Our recorded RTCP must verify, decrypt to the expected packet types with
// consecutive indexes from 0, and re-encrypt to the same bytes.
func TestRealCallRTCP(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	if len(c.UplinkRTCPWire) == 0 {
		t.Skip("capture has no RTCP")
	}
	keys, _ := DeriveE2E(capture.Hex(t, c.CallKeyHex), c.SenderLID)
	wantPT := []byte{202, 208, 209, 208, 208, 208, 206}
	for i, h := range c.UplinkRTCPWire {
		wire := capture.Hex(t, h)
		clear, index, err := keys.UnprotectRTCP(wire, DefaultTagLen)
		if err != nil {
			t.Fatalf("packet %d: %v", i, err)
		}
		if index != uint32(i) {
			t.Fatalf("packet %d: index %d", i, index)
		}
		if i < len(wantPT) && clear[1] != wantPT[i] {
			t.Fatalf("packet %d: PT %d, want %d (%x)", i, clear[1], wantPT[i], clear)
		}
		again, _ := keys.ProtectRTCP(clear, index, DefaultTagLen)
		if !bytes.Equal(again, wire) {
			t.Fatalf("packet %d: re-encrypt differs", i)
		}
		if i < 3 {
			t.Logf("rtcp %d: %x", i, clear)
		}
	}
}

// Round trip with a fixed key, so the package is covered without a capture.
func TestRoundTrip(t *testing.T) {
	keys, err := DeriveE2E(bytes.Repeat([]byte{7}, 32), "123:4@lid")
	if err != nil {
		t.Fatal(err)
	}
	packet, _ := hex.DecodeString("9078000100000fa011223344debe0000" + "50aabbccddeeff")
	for _, roc := range []uint32{0, 1, 70000} {
		wire, err := keys.Protect(packet, roc, DefaultTagLen)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(wire[16:len(wire)-4], packet[16:]) {
			t.Fatal("payload was not encrypted")
		}
		if !bytes.Equal(wire[:16], packet[:16]) {
			t.Fatal("header changed")
		}
		back, err := keys.Unprotect(wire, roc, DefaultTagLen)
		if err != nil || !bytes.Equal(back, packet) {
			t.Fatalf("roc %d: round trip failed: %v", roc, err)
		}
		wire[len(wire)-1] ^= 1
		if _, err := keys.Unprotect(wire, roc, DefaultTagLen); err != ErrAuth {
			t.Fatalf("roc %d: tampered tag: got %v, want ErrAuth", roc, err)
		}
	}
}

func TestDeriveE2EShortKey(t *testing.T) {
	if _, err := DeriveE2E(make([]byte, 31), "x"); err == nil {
		t.Fatal("want error for a 31-byte call key")
	}
}
