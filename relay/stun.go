// Package relay talks to WhatsApp's call relays: the STUN-based control
// messages (allocate, binding, keepalive) and the transport that carries them
// and the media.
package relay

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
)

const magicCookie = 0x2112A442

// STUN message types the relay protocol uses.
const (
	TypeBindingRequest    = 0x0001
	TypeAllocate          = 0x0003 // private allocate request
	TypeBindingSuccess    = 0x0101
	TypeAllocateSuccess   = 0x0103
	TypeAllocateError     = 0x0113
	TypeKeepalive         = 0x0801
	TypeKeepaliveResponse = 0x0802
)

// STUN attribute types.
const (
	AttrMessageIntegrity   = 0x0008
	AttrErrorCode          = 0x0009
	AttrConnectionID       = 0x0016
	AttrXORMappedAddress   = 0x0020
	AttrRelayToken         = 0x4000
	AttrRelayTimestamp     = 0x4002
	AttrStreamSubscription = 0x4024
)

// TxID is a STUN transaction ID.
type TxID [12]byte

// Attr is one STUN attribute.
type Attr struct {
	Type  uint16
	Value []byte
}

// Message is a parsed STUN message.
type Message struct {
	Type  uint16
	TxID  TxID
	Attrs []Attr
}

// Get returns the first attribute of type t.
func (m *Message) Get(t uint16) ([]byte, bool) {
	for _, a := range m.Attrs {
		if a.Type == t {
			return a.Value, true
		}
	}
	return nil, false
}

// IsSTUN reports whether a packet off the relay is STUN rather than RTP/RTCP.
func IsSTUN(b []byte) bool {
	return len(b) >= 20 && b[0]&0xC0 == 0 && binary.BigEndian.Uint32(b[4:8]) == magicCookie
}

// Parse decodes a STUN message.
func Parse(b []byte) (*Message, error) {
	if !IsSTUN(b) {
		return nil, errors.New("relay: not a STUN message")
	}
	n := int(binary.BigEndian.Uint16(b[2:4]))
	if len(b) < 20+n {
		return nil, fmt.Errorf("relay: STUN length %d exceeds packet", n)
	}
	m := &Message{Type: binary.BigEndian.Uint16(b[0:2])}
	copy(m.TxID[:], b[8:20])
	body := b[20 : 20+n]
	for len(body) >= 4 {
		t, l := binary.BigEndian.Uint16(body[0:2]), int(binary.BigEndian.Uint16(body[2:4]))
		if len(body) < 4+l {
			return nil, errors.New("relay: truncated STUN attribute")
		}
		m.Attrs = append(m.Attrs, Attr{t, body[4 : 4+l]})
		body = body[min(len(body), 4+(l+3)&^3):]
	}
	return m, nil
}

// build writes a STUN message. With a non-nil key it appends
// MESSAGE-INTEGRITY as the last attribute: HMAC-SHA1 over the header (length
// already counting the MI attribute) and every attribute before it.
func build(typ uint16, tx TxID, attrs []Attr, key []byte) []byte {
	b := make([]byte, 20, 128)
	binary.BigEndian.PutUint16(b[0:2], typ)
	binary.BigEndian.PutUint32(b[4:8], magicCookie)
	copy(b[8:20], tx[:])
	for _, a := range attrs {
		b = binary.BigEndian.AppendUint16(b, a.Type)
		b = binary.BigEndian.AppendUint16(b, uint16(len(a.Value)))
		b = append(b, a.Value...)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	if key == nil {
		binary.BigEndian.PutUint16(b[2:4], uint16(len(b)-20))
		return b
	}
	binary.BigEndian.PutUint16(b[2:4], uint16(len(b)-20+24))
	m := hmac.New(sha1.New, key)
	m.Write(b)
	b = binary.BigEndian.AppendUint16(b, AttrMessageIntegrity)
	b = binary.BigEndian.AppendUint16(b, 20)
	return append(b, m.Sum(nil)...)
}

// VerifyIntegrity checks a message's MESSAGE-INTEGRITY with key. It must be
// the last attribute.
func VerifyIntegrity(b []byte, key []byte) bool {
	if len(b) < 44 || binary.BigEndian.Uint16(b[len(b)-24:]) != AttrMessageIntegrity {
		return false
	}
	m := hmac.New(sha1.New, key)
	m.Write(b[:len(b)-24])
	return hmac.Equal(m.Sum(nil), b[len(b)-20:])
}

// Allocate builds a private allocate request. key is the relay key as the
// ASCII text from the offer ack (24 base64 characters, used undecoded).
func Allocate(tx TxID, token []byte, subscription []byte, connID [8]byte, key []byte) []byte {
	attrs := []Attr{{AttrRelayToken, token}}
	if len(subscription) > 0 {
		attrs = append(attrs, Attr{AttrStreamSubscription, subscription})
	}
	attrs = append(attrs, Attr{AttrConnectionID, connID[:]})
	return build(TypeAllocate, tx, attrs, key)
}

// BindingSuccess answers a relay's binding request: same transaction ID,
// MESSAGE-INTEGRITY only.
func BindingSuccess(tx TxID, key []byte) []byte {
	return build(TypeBindingSuccess, tx, nil, key)
}

// Keepalive is a keepalive indication: header only, no integrity.
func Keepalive(tx TxID) []byte {
	return build(TypeKeepalive, tx, nil, nil)
}

// ConnectionID is the relay's address XOR-mapped the STUN way:
// 00 01 || port^0x2112 || ipv4^0x2112A442. For IPv6 it falls back to
// 00 01 2c 84 || SHA-256("ip:port")[0:4].
func ConnectionID(addr netip.AddrPort) [8]byte {
	var c [8]byte
	c[1] = 1
	if a := addr.Addr().Unmap(); a.Is4() {
		binary.BigEndian.PutUint16(c[2:4], addr.Port()^0x2112)
		ip := a.As4()
		binary.BigEndian.PutUint32(c[4:8], binary.BigEndian.Uint32(ip[:])^magicCookie)
		return c
	}
	c[2], c[3] = 0x2c, 0x84
	h := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", addr.Addr(), addr.Port())))
	copy(c[4:], h[:4])
	return c
}

// Subscription encodes the stream subscription for the 9-stream plan: each
// entry is protobuf field 1 holding {1: participant, 2: stream, 3: ssrc},
// zero fields omitted. Entry i is participant i/3, stream i%3.
func Subscription(plan [9]uint32) []byte {
	var out []byte
	for i, ssrc := range plan {
		var e []byte
		if p := uint64(i / 3); p != 0 {
			e = append(append(e, 0x08), varint(p)...)
		}
		if s := uint64(i % 3); s != 0 {
			e = append(append(e, 0x10), varint(s)...)
		}
		e = append(append(e, 0x18), varint(uint64(ssrc))...)
		out = append(append(out, 0x0A), varint(uint64(len(e)))...)
		out = append(out, e...)
	}
	return out
}

func varint(v uint64) []byte {
	return binary.AppendUvarint(nil, v)
}
