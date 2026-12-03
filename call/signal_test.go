package call

import (
	"bytes"
	"net/netip"
	"testing"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"

	"github.com/zakiego/go-whatsapp-call/relay"
)

func TestCallKeyPlaintext(t *testing.T) {
	key := bytes.Repeat([]byte{0xAB}, 32)
	p, err := callKeyPlaintext(key)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte{0x52, 0x22, 0x0A, 0x20}, key...)
	if !bytes.Equal(p, want) {
		t.Fatalf("plaintext %x, want exactly %x (no padding: whatsmeow pads)", p, want)
	}
}

func TestLIDString(t *testing.T) {
	if got := lidString(types.NewADJID("123", 0, 0).ToNonAD()); got != "123:0@lid" {
		t.Fatalf("got %q", got)
	}
	j := types.JID{User: "9", Device: 5, Server: types.HiddenUserServer}
	if got := lidString(j); got != "9:5@lid" {
		t.Fatalf("got %q", got)
	}
}

func TestOfferShape(t *testing.T) {
	creator := types.JID{User: "1", Device: 5, Server: types.HiddenUserServer}
	n := offerNode(offerParams{callID: "ABC", creator: creator, privacy: privacyFallback,
		toNodes: []waBinary.Node{{Tag: "to"}}, identity: &waBinary.Node{Tag: "device-identity"}})
	var tags []string
	for _, c := range n.GetChildren() {
		tags = append(tags, c.Tag)
	}
	want := []string{"privacy", "audio", "audio", "net", "capability", "destination", "encopt", "device-identity"}
	if len(tags) != len(want) {
		t.Fatalf("children %v, want %v", tags, want)
	}
	for i := range want {
		if tags[i] != want[i] {
			t.Fatalf("children %v, want %v", tags, want)
		}
	}
	if n.Attrs["call-id"] != "ABC" || n.Attrs["call-creator"] != creator {
		t.Fatalf("attrs %v", n.Attrs)
	}
}

func TestRelayLatency(t *testing.T) {
	ep := relay.Endpoint{Addr: netip.MustParseAddrPort("192.0.2.10:3480"), Name: "abc1c01"}
	n := relayLatencyNode("ID", types.JID{}, ep, 30, []types.JID{{User: "p", Server: types.HiddenUserServer}})
	te := n.GetChildren()[0]
	if te.Attrs["latency"] != "33554462" || te.Attrs["relay_name"] != "abc1c01" {
		t.Fatalf("te attrs %v", te.Attrs)
	}
	if !bytes.Equal(te.Content.([]byte), []byte{192, 0, 2, 10, 0x0d, 0x98}) {
		t.Fatalf("te body %x", te.Content)
	}
	if len(n.GetChildren()) != 2 || n.GetChildren()[1].Tag != "destination" {
		t.Fatal("missing destination")
	}
	bare := relayLatencyNode("ID", types.JID{}, ep, 0, nil)
	if len(bare.GetChildren()) != 1 {
		t.Fatal("destination without devices")
	}
}

func TestParseRelay(t *testing.T) {
	ack := &waBinary.Node{Tag: "ack", Attrs: waBinary.Attrs{"class": "call", "type": "offer"}, Content: []waBinary.Node{
		{Tag: "relay", Attrs: waBinary.Attrs{"self_pid": "1"}, Content: []waBinary.Node{
			{Tag: "participant", Attrs: waBinary.Attrs{"pid": "0"}},
			{Tag: "token", Attrs: waBinary.Attrs{"id": "0"}, Content: []byte{9, 15, 1, 0xAA}},
			{Tag: "token", Attrs: waBinary.Attrs{"id": "1"}, Content: []byte{9, 15, 1, 0xBB}},
			{Tag: "auth_token", Attrs: waBinary.Attrs{"id": "0"}, Content: []byte{9, 3, 7}},
			{Tag: "key", Content: []byte("MTIzNDU2Nzg5MDEyMzQ1Ng==")},
			{Tag: "te2", Attrs: waBinary.Attrs{"relay_name": "isp1", "token_id": "1", "auth_token_id": "0"},
				Content: []byte{192, 0, 2, 10, 0x0d, 0x98}},
			{Tag: "te2", Attrs: waBinary.Attrs{"relay_name": "edge1", "token_id": "0"},
				Content: []byte{198, 51, 100, 7, 0x0d, 0x96}},
			{Tag: "te2", Attrs: waBinary.Attrs{"relay_name": "edge1", "token_id": "0"},
				Content: append(netip.MustParseAddr("2001:db8::1").AsSlice(), 0x0d, 0x96)},
			{Tag: "hbh_key", Content: []byte("x")},
		}},
		{Tag: "user"},
	}}
	info, err := parseRelay(ack)
	if err != nil {
		t.Fatal(err)
	}
	if info.key != "MTIzNDU2Nzg5MDEyMzQ1Ng==" || len(info.endpoints) != 3 {
		t.Fatalf("got %+v", info)
	}
	e := info.endpoints[0]
	if e.Addr.String() != "192.0.2.10:3480" || e.Name != "isp1" || e.Token[3] != 0xBB || !bytes.Equal(e.AuthToken, []byte{9, 3, 7}) {
		t.Fatalf("endpoint 0: %+v", e)
	}
	if info.endpoints[1].AuthToken != nil || info.endpoints[1].Token[3] != 0xAA {
		t.Fatalf("endpoint 1: %+v", info.endpoints[1])
	}
	if !info.endpoints[2].Addr.Addr().Is6() {
		t.Fatal("IPv6 endpoint not parsed")
	}

	if _, err := parseRelay(&waBinary.Node{Tag: "ack", Attrs: waBinary.Attrs{"error": "404"}}); err == nil {
		t.Fatal("want error for an error ack")
	}
}
