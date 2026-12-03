// Package ssrc derives the RTP SSRCs a call participant uses.
//
// Both sides compute every participant's SSRCs on their own, so the values
// must match the official clients bit for bit.
package ssrc

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
)

// RelaySlots are the slot words of the 9 streams a participant subscribes to
// on a relay (audio plus two video streams, 3 SSRCs each), in plan order.
var RelaySlots = [9]uint32{0, 1, 4, 2, 3, 5, 7, 8, 6}

// Participant derives the SSRC of lid's stream in the given slot:
// HKDF-SHA256(secret = call ID, salt = slot as little-endian uint32,
// info = LID), 4 bytes read as a little-endian uint32.
func Participant(callID, lid string, slot uint32) uint32 {
	var salt [4]byte
	binary.LittleEndian.PutUint32(salt[:], slot)
	out, err := hkdf.Key(sha256.New, []byte(callID), salt[:], lid, 4)
	if err != nil {
		panic(err) // only fails for lengths HKDF can't produce
	}
	return binary.LittleEndian.Uint32(out)
}

// RelayPlan derives all 9 stream SSRCs for lid, in RelaySlots order.
func RelayPlan(callID, lid string) [9]uint32 {
	var plan [9]uint32
	for i, slot := range RelaySlots {
		plan[i] = Participant(callID, lid, slot)
	}
	return plan
}
