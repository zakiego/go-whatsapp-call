// Package capture loads packets recorded from a real call for tests.
//
// Captures hold a call key, LIDs and phone numbers, so they live in
// testdata/private (git-ignored). Tests that need one skip when it's missing.
package capture

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Call is one recorded 1:1 call, seen from the caller.
type Call struct {
	CallID         string   `json:"callId"`
	CallKeyHex     string   `json:"callKeyHex"`
	SenderLID      string   `json:"senderLid"` // our device-qualified LID
	PeerLID        string   `json:"peerLid"`
	UplinkSSRC     uint32   `json:"uplinkSsrc"`
	DownlinkSSRC   uint32   `json:"downlinkSsrc"`
	UplinkWire     []string `json:"uplinkWire"`   // encrypted, as sent to the relay
	UplinkClear    []string `json:"uplinkClear"`  // the same packets before encryption, no tag
	DownlinkWire   []string `json:"downlinkWire"` // encrypted, as received
	DownlinkClr    []string `json:"downlinkClear"`
	OpusPayloads   []string `json:"opusPayloads"`   // codec frames before RTP, in send order
	UplinkRTCPWire []string `json:"uplinkRtcpWire"` // encrypted RTCP we sent, in order
	UplinkOrder    []string `json:"uplinkOrder"`    // "kind:first 4 bytes" of the first non-STUN packets
	RelayKey       string   `json:"relayKey"`       // <key> text from the offer ack
	RelayAddr      string   `json:"relayAddr"`      // ip:port of the relay that carried media
	STUN           struct {
		Allocate, AllocateSuccess, BindingRequest, BindingSuccess, Keepalive, KeepaliveResponse string
	} `json:"stun"`
}

// Load reads testdata/private/<name>.json from the module root, or skips t.
func Load(t testing.TB, name string) *Call {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	path := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "private", name+".json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("no private capture %s", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	var c Call
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return &c
}

// Hex decodes s or fails t.
func Hex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
