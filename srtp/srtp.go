// Package srtp encrypts and authenticates the audio packets of a 1:1
// WhatsApp call.
//
// A 1:1 call uses SRTP (RFC 3711) AES-128 counter mode with no SRTP auth tag.
// Integrity comes from the WARP message-integrity (MI) tag that follows the
// ciphertext instead: the first few bytes of HMAC-SHA1 over the packet and its
// rollover counter.
//
// Each direction has its own keys, derived from the 32-byte call key and the
// sender's LID.
package srtp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
)

// DefaultTagLen is the WARP MI tag length relays advertise for 1:1 audio
// (warp_mi_tag_len).
const DefaultTagLen = 4

// Keys are the session keys for one direction of a call.
type Keys struct {
	Cipher [16]byte // AES-128 key
	Auth   [20]byte // HMAC-SHA1 key for the WARP MI tag
	Salt   [14]byte // session salt mixed into every IV
}

// DeriveE2E derives the keys for packets sent by senderLID.
//
// The master key and salt come from HKDF-SHA256 (no salt, info = the sender
// LID) over the first 32 bytes of the call key. The session keys then come from
// the RFC 3711 AES-CM key derivation with labels 0 (cipher), 1 (auth) and
// 2 (salt).
func DeriveE2E(callKey []byte, senderLID string) (Keys, error) {
	var k Keys
	if len(callKey) < 32 {
		return k, fmt.Errorf("srtp: call key is %d bytes, want at least 32", len(callKey))
	}
	master, err := hkdf.Key(sha256.New, callKey[:32], nil, senderLID, 30)
	if err != nil {
		return k, err
	}
	masterKey, masterSalt := master[:16], master[16:30]
	copy(k.Cipher[:], prf(masterKey, masterSalt, 0x00, 16))
	copy(k.Auth[:], prf(masterKey, masterSalt, 0x01, 20))
	copy(k.Salt[:], prf(masterKey, masterSalt, 0x02, 14))
	return k, nil
}

// prf is the RFC 3711 4.3.3 AES-CM key derivation with a key derivation rate
// of 0: the keystream for IV = (salt XOR label<<48) || 0x0000.
func prf(masterKey, masterSalt []byte, label byte, n int) []byte {
	var iv [16]byte
	copy(iv[:14], masterSalt)
	iv[7] ^= label
	out := make([]byte, n)
	ctr(masterKey, iv, out)
	return out
}

func ctr(key []byte, iv [16]byte, buf []byte) {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // key length is fixed at 16
	}
	cipher.NewCTR(block, iv[:]).XORKeyStream(buf, buf)
}

// iv builds the RFC 3711 4.1.1 counter-mode IV:
// (salt << 16) XOR (SSRC << 64) XOR (packet index << 16).
func (k *Keys) iv(ssrc uint32, index uint64) [16]byte {
	var iv [16]byte
	copy(iv[:14], k.Salt[:])
	var s [4]byte
	binary.BigEndian.PutUint32(s[:], ssrc)
	for i := range 4 {
		iv[4+i] ^= s[i]
	}
	var idx [8]byte
	binary.BigEndian.PutUint64(idx[:], index&0xFFFF_FFFF_FFFF) // 48-bit index
	for i := range 6 {
		iv[8+i] ^= idx[2+i]
	}
	return iv
}

// ErrAuth means the WARP MI tag didn't verify.
var ErrAuth = errors.New("srtp: WARP MI tag mismatch")

// Protect encrypts the payload of a plain RTP packet (header, WARP extension
// and codec frame) and appends the WARP MI tag. roc is the sender's rollover
// counter for this packet's sequence number.
func (k *Keys) Protect(packet []byte, roc uint32, tagLen int) ([]byte, error) {
	h, err := HeaderLen(packet)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(packet), len(packet)+tagLen)
	copy(out, packet)
	k.crypt(out, h, roc)
	return append(out, k.tag(out, roc, tagLen)...), nil
}

// Unprotect checks the WARP MI tag of a received packet and decrypts its
// payload. The result is the plain RTP packet without the tag.
func (k *Keys) Unprotect(packet []byte, roc uint32, tagLen int) ([]byte, error) {
	if len(packet) < 12+tagLen {
		return nil, fmt.Errorf("srtp: packet is %d bytes, too short", len(packet))
	}
	body, tag := packet[:len(packet)-tagLen], packet[len(packet)-tagLen:]
	if subtle.ConstantTimeCompare(tag, k.tag(body, roc, tagLen)) != 1 {
		return nil, ErrAuth
	}
	return k.Decrypt(body, roc)
}

// Decrypt decrypts the payload of a packet whose MI tag was already stripped,
// without checking any tag.
func (k *Keys) Decrypt(packet []byte, roc uint32) ([]byte, error) {
	h, err := HeaderLen(packet)
	if err != nil {
		return nil, err
	}
	out := append([]byte(nil), packet...)
	k.crypt(out, h, roc)
	return out, nil
}

// crypt runs the counter-mode keystream over packet[h:] in place.
func (k *Keys) crypt(packet []byte, h int, roc uint32) {
	seq := binary.BigEndian.Uint16(packet[2:4])
	ssrc := binary.BigEndian.Uint32(packet[8:12])
	index := uint64(roc)<<16 | uint64(seq)
	ctr(k.Cipher[:], k.iv(ssrc, index), packet[h:])
}

// tag is HMAC-SHA1(auth, packet || ROC as big-endian uint32), truncated.
func (k *Keys) tag(packet []byte, roc uint32, tagLen int) []byte {
	m := hmac.New(sha1.New, k.Auth[:])
	m.Write(packet)
	var r [4]byte
	binary.BigEndian.PutUint32(r[:], roc)
	m.Write(r[:])
	return m.Sum(nil)[:tagLen]
}

// ProtectRTCP encrypts an RTCP packet the way the working caller did: bytes
// after the first 8 run through AES-CTR keyed like RTP with the SRTCP index in
// place of the packet index, then the E flag and index (BE32), then a
// truncated HMAC-SHA1 over all of it.
func (k *Keys) ProtectRTCP(packet []byte, index uint32, tagLen int) ([]byte, error) {
	if len(packet) < 8 {
		return nil, fmt.Errorf("srtp: RTCP packet is %d bytes, too short", len(packet))
	}
	index &= 0x7FFF_FFFF
	out := make([]byte, len(packet), len(packet)+4+tagLen)
	copy(out, packet)
	ssrc := binary.BigEndian.Uint32(packet[4:8])
	ctr(k.Cipher[:], k.iv(ssrc, uint64(index)), out[8:])
	out = binary.BigEndian.AppendUint32(out, 0x8000_0000|index)
	m := hmac.New(sha1.New, k.Auth[:])
	m.Write(out)
	return append(out, m.Sum(nil)[:tagLen]...), nil
}

// UnprotectRTCP reverses ProtectRTCP and returns the plain packet and its
// SRTCP index.
func (k *Keys) UnprotectRTCP(packet []byte, tagLen int) ([]byte, uint32, error) {
	if len(packet) < 8+4+tagLen {
		return nil, 0, fmt.Errorf("srtp: SRTCP packet is %d bytes, too short", len(packet))
	}
	body, tag := packet[:len(packet)-tagLen], packet[len(packet)-tagLen:]
	m := hmac.New(sha1.New, k.Auth[:])
	m.Write(body)
	if subtle.ConstantTimeCompare(tag, m.Sum(nil)[:tagLen]) != 1 {
		return nil, 0, ErrAuth
	}
	trailer := binary.BigEndian.Uint32(body[len(body)-4:])
	index := trailer & 0x7FFF_FFFF
	out := append([]byte(nil), body[:len(body)-4]...)
	if trailer&0x8000_0000 != 0 {
		ssrc := binary.BigEndian.Uint32(out[4:8])
		ctr(k.Cipher[:], k.iv(ssrc, uint64(index)), out[8:])
	}
	return out, index, nil
}

// HeaderLen is the length of the RTP header including CSRCs and the header
// extension, which stay in the clear.
func HeaderLen(packet []byte) (int, error) {
	if len(packet) < 12 {
		return 0, fmt.Errorf("srtp: packet is %d bytes, too short for RTP", len(packet))
	}
	if packet[0]>>6 != 2 {
		return 0, fmt.Errorf("srtp: RTP version %d, want 2", packet[0]>>6)
	}
	n := 12 + 4*int(packet[0]&0x0F)
	if packet[0]&0x10 != 0 {
		if len(packet) < n+4 {
			return 0, errors.New("srtp: truncated header extension")
		}
		n += 4 + 4*int(binary.BigEndian.Uint16(packet[n+2:n+4]))
	}
	if len(packet) < n {
		return 0, errors.New("srtp: truncated RTP header")
	}
	return n, nil
}
