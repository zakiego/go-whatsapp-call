// Package rtp turns codec frames into the encrypted RTP and RTCP packets of a
// WhatsApp call uplink.
//
// Audio packets: PT 120, sequence from 1, timestamp +2880 per 60 ms frame
// (48 kHz clock), the empty WARP header extension (profile 0xDEBE), and the
// payload encrypted with a 4-byte WARP MI tag.
//
// RTCP rides along on a fixed cadence counted in RTP packets: SDES before the
// first, transport feedback (PT 208) after the first and every 8th, stream
// hello (PT 209) after the 4th, application feedback (PT 206) every 25th.
package rtp

import (
	"encoding/binary"
	"fmt"

	"github.com/zakiego/go-whatsapp-call/srtp"
)

const (
	PayloadType   = 120
	FrameDuration = 2880 // timestamp units per 60 ms frame

	ptSR    = 200
	ptSDES  = 202
	ptAFB   = 206
	ptTFB   = 208
	ptHello = 209
)

// warpEmpty is the WARP extension header with no elements.
var warpEmpty = []byte{0xDE, 0xBE, 0x00, 0x00}

// Sender builds the uplink of one call. It isn't safe for concurrent use.
type Sender struct {
	ssrc   uint32
	keys   *srtp.Keys
	tagLen int
	cname  string

	seq       uint16 // next RTP sequence number
	roc       uint32
	ts        uint32
	sent      int    // RTP packets sent so far
	rtcpIndex uint32 // next SRTCP index
}

// NewSender starts a stream. tsStart is the first RTP timestamp (callers pick
// a random value below 0x8000). cname names the stream in SDES.
func NewSender(ssrc uint32, keys *srtp.Keys, tsStart uint32, cname string) *Sender {
	if cname == "" {
		cname = fmt.Sprintf("whatsapp-call-%08x", ssrc)
	}
	return &Sender{ssrc: ssrc, keys: keys, tagLen: srtp.DefaultTagLen, cname: cname, seq: 1, ts: tsStart}
}

// Packet is one wire packet and what it is, for logs.
type Packet struct {
	Kind string // "rtp" or "rtcp"
	Data []byte
}

// Frame returns, in send order, every packet that goes out for one codec
// frame: the RTP packet plus any RTCP scheduled around it.
func (s *Sender) Frame(payload []byte) ([]Packet, error) {
	var out []Packet
	add := func(kind string, b []byte, err error) error {
		if err != nil {
			return err
		}
		out = append(out, Packet{kind, b})
		return nil
	}
	if s.sent == 0 {
		if err := add(s.rtcp(s.sdes())); err != nil {
			return nil, err
		}
	}

	clear := s.audio(payload)
	wire, err := s.keys.Protect(clear, s.roc, s.tagLen)
	if err := add("rtp", wire, err); err != nil {
		return nil, err
	}
	s.sent++
	s.ts += FrameDuration
	s.seq++
	if s.seq == 0 {
		s.roc++
	}

	n := s.sent
	if n == 1 || n%8 == 0 {
		if err := add(s.rtcp(s.tfb())); err != nil {
			return nil, err
		}
	}
	if n == 4 {
		if err := add(s.rtcp(s.hello())); err != nil {
			return nil, err
		}
	}
	if n%25 == 0 {
		if err := add(s.rtcp(s.afb())); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Sent is the number of RTP packets built so far.
func (s *Sender) Sent() int { return s.sent }

func (s *Sender) audio(payload []byte) []byte {
	p := make([]byte, 12, 12+len(warpEmpty)+len(payload))
	p[0] = 0x90 // V=2, X=1
	p[1] = PayloadType
	binary.BigEndian.PutUint16(p[2:], s.seq)
	binary.BigEndian.PutUint32(p[4:], s.ts)
	binary.BigEndian.PutUint32(p[8:], s.ssrc)
	p = append(p, warpEmpty...)
	return append(p, payload...)
}

func (s *Sender) rtcp(clear []byte) (string, []byte, error) {
	wire, err := s.keys.ProtectRTCP(clear, s.rtcpIndex, s.tagLen)
	s.rtcpIndex++
	return "rtcp", wire, err
}

// header writes an RTCP common header for a packet of n 32-bit words after
// the first, followed by our SSRC.
func (s *Sender) header(countOrFmt, pt byte, words int) []byte {
	b := []byte{0x80 | countOrFmt, pt, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint16(b[2:], uint16(words))
	binary.BigEndian.PutUint32(b[4:], s.ssrc)
	return b
}

// sdes: one chunk with a CNAME item, null-terminated and padded to 4 bytes.
func (s *Sender) sdes() []byte {
	item := append([]byte{1, byte(len(s.cname))}, s.cname...)
	item = append(item, 0)
	for (8+len(item))%4 != 0 {
		item = append(item, 0)
	}
	b := s.header(1, ptSDES, (8+len(item))/4-1)
	return append(b, item...)
}

// tfb carries the extended index of the next RTP packet.
func (s *Sender) tfb() []byte {
	return binary.BigEndian.AppendUint32(s.header(1, ptTFB, 2), s.roc<<16|uint32(s.seq))
}

func (s *Sender) hello() []byte { return s.header(1, ptHello, 1) }

// afb is an application-layer feedback packet (FMT 15) about our own stream,
// with 8 zero bytes of body.
func (s *Sender) afb() []byte {
	b := binary.BigEndian.AppendUint32(s.header(15, ptAFB, 4), s.ssrc)
	return append(b, make([]byte, 8)...)
}
