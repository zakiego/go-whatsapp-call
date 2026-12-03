package rtp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/zakiego/go-whatsapp-call/internal/capture"
	"github.com/zakiego/go-whatsapp-call/srtp"
)

// Feeding the recorded codec frames must reproduce the recorded uplink: the
// same RTP and RTCP bytes, in the same order.
func TestRealCallUplink(t *testing.T) {
	c := capture.Load(t, "real-call-1")
	keys, err := srtp.DeriveE2E(capture.Hex(t, c.CallKeyHex), c.SenderLID)
	if err != nil {
		t.Fatal(err)
	}
	first := capture.Hex(t, c.UplinkWire[0])
	tsStart := binary.BigEndian.Uint32(first[4:8])
	s := NewSender(c.UplinkSSRC, &keys, tsStart, fmt.Sprintf("node-load-%08x", c.UplinkSSRC))

	var rtpOut, rtcpOut [][]byte
	var order []string
	for _, h := range c.OpusPayloads {
		pkts, err := s.Frame(capture.Hex(t, h))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkts {
			order = append(order, fmt.Sprintf("%s:%x", p.Kind, p.Data[:4]))
			if p.Kind == "rtp" {
				rtpOut = append(rtpOut, p.Data)
			} else {
				rtcpOut = append(rtcpOut, p.Data)
			}
		}
	}
	for i, h := range c.UplinkWire {
		if i >= len(rtpOut) {
			break
		}
		if !bytes.Equal(rtpOut[i], capture.Hex(t, h)) {
			t.Fatalf("RTP %d differs:\n got %x\nwant %s", i, rtpOut[i], h)
		}
	}
	for i, h := range c.UplinkRTCPWire {
		if i >= len(rtcpOut) {
			break
		}
		if !bytes.Equal(rtcpOut[i], capture.Hex(t, h)) {
			t.Fatalf("RTCP %d differs:\n got %x\nwant %s", i, rtcpOut[i], h)
		}
	}
	for i, want := range c.UplinkOrder {
		if order[i] != want {
			t.Fatalf("packet %d is %s, want %s", i, order[i], want)
		}
	}
	t.Logf("%d RTP and %d RTCP packets identical", min(len(rtpOut), len(c.UplinkWire)), min(len(rtcpOut), len(c.UplinkRTCPWire)))
}

func TestCadence(t *testing.T) {
	keys, _ := srtp.DeriveE2E(make([]byte, 32), "1:1@lid")
	s := NewSender(0x01020304, &keys, 100, "")
	counts := map[byte]int{}
	for range 200 {
		pkts, err := s.Frame([]byte{0x50, 1, 2, 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkts {
			if p.Kind == "rtcp" {
				clear, _, err := keys.UnprotectRTCP(p.Data, srtp.DefaultTagLen)
				if err != nil {
					t.Fatal(err)
				}
				counts[clear[1]]++
			}
		}
	}
	// 1 SDES, TFB after #1 plus 25 multiples of 8, 1 hello, 8 AFB.
	want := map[byte]int{ptSDES: 1, ptTFB: 26, ptHello: 1, ptAFB: 8}
	for pt, n := range want {
		if counts[pt] != n {
			t.Errorf("PT %d sent %d times, want %d", pt, counts[pt], n)
		}
	}
}

func TestSequenceWrap(t *testing.T) {
	keys, _ := srtp.DeriveE2E(make([]byte, 32), "1:1@lid")
	s := NewSender(1, &keys, 0, "")
	s.seq = 0xFFFF
	s.sent = 1000 // skip the start-of-stream RTCP
	if _, err := s.Frame([]byte{0x50}); err != nil {
		t.Fatal(err)
	}
	if s.seq != 0 || s.roc != 1 {
		t.Fatalf("after wrap: seq %d roc %d, want 0 and 1", s.seq, s.roc)
	}
}
