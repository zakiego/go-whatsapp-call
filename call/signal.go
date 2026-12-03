package call

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"

	"github.com/zakiego/go-whatsapp-call/relay"
)

// Values the official clients send and the working caller copied. Their
// meaning isn't documented; they are part of what makes the offer acceptable.
var (
	// privacyFallback stands in for the callee's trusted-contact token when
	// the session has none stored for them.
	privacyFallback = mustHex("04012bd2d6ddbcc7ddc12c")
	capability      = mustHex("0105f709e4bb13")
)

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// newCallID is 16 random bytes as 32 uppercase hex characters.
func newCallID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

// callKeyPlaintext is the Signal plaintext that carries the call key:
// Message{call: {callKey}}. whatsmeow pads it when it encrypts, so it must not
// be padded here (a double pad makes the phone reject the call with "enc").
func callKeyPlaintext(key []byte) ([]byte, error) {
	return proto.Marshal(&waE2E.Message{Call: &waE2E.Call{CallKey: key}})
}

// lidString writes a LID the way key and SSRC derivation need it: always
// with the device number, device 0 included ("123:0@lid").
func lidString(j types.JID) string {
	return fmt.Sprintf("%s:%d@lid", j.User, j.Device)
}

type offerParams struct {
	callID   string
	creator  types.JID // our device LID
	privacy  []byte
	toNodes  []waBinary.Node // one <to jid><enc/></to> per callee device
	identity *waBinary.Node  // <device-identity>, when any <enc> is a pkmsg
}

func offerNode(p offerParams) waBinary.Node {
	children := []waBinary.Node{
		{Tag: "privacy", Content: p.privacy},
		{Tag: "audio", Attrs: waBinary.Attrs{"enc": "opus", "rate": "8000"}},
		{Tag: "audio", Attrs: waBinary.Attrs{"enc": "opus", "rate": "16000"}},
		{Tag: "net", Attrs: waBinary.Attrs{"medium": "3"}},
		{Tag: "capability", Attrs: waBinary.Attrs{"ver": "1"}, Content: capability},
		{Tag: "destination", Content: p.toNodes},
		{Tag: "encopt", Attrs: waBinary.Attrs{"keygen": "2"}},
	}
	if p.identity != nil {
		children = append(children, *p.identity)
	}
	return waBinary.Node{
		Tag:     "offer",
		Attrs:   waBinary.Attrs{"call-id": p.callID, "call-creator": p.creator},
		Content: children,
	}
}

func callStanza(to types.JID, id string, child waBinary.Node) waBinary.Node {
	return waBinary.Node{Tag: "call", Attrs: waBinary.Attrs{"to": to, "id": id}, Content: []waBinary.Node{child}}
}

func simpleNode(tag, callID string, creator types.JID, extra waBinary.Attrs) waBinary.Node {
	attrs := waBinary.Attrs{"call-id": callID, "call-creator": creator}
	for k, v := range extra {
		attrs[k] = v
	}
	return waBinary.Node{Tag: tag, Attrs: attrs}
}

// relayLatencyNode reports how fast we reach one relay. latency packs
// 0x02000000 with the round trip in ms (1..65535); the body is the relay's
// IPv4 address and port as listed in the ack.
func relayLatencyNode(callID string, creator types.JID, ep relay.Endpoint, rttMs int, destination []types.JID) waBinary.Node {
	rttMs = max(1, min(rttMs, 65535))
	body := make([]byte, 6)
	ip := ep.Addr.Addr().As4()
	copy(body, ip[:])
	binary.BigEndian.PutUint16(body[4:], ep.Addr.Port())
	children := []waBinary.Node{{
		Tag:     "te",
		Attrs:   waBinary.Attrs{"latency": strconv.Itoa(0x02000000 | rttMs), "relay_name": ep.Name},
		Content: body,
	}}
	if len(destination) > 0 {
		var to []waBinary.Node
		for _, d := range destination {
			to = append(to, waBinary.Node{Tag: "to", Attrs: waBinary.Attrs{"jid": d}})
		}
		children = append(children, waBinary.Node{Tag: "destination", Content: to})
	}
	n := simpleNode("relaylatency", callID, creator, nil)
	n.Content = children
	return n
}

// relayInfo is the relay allocation from the offer ack.
type relayInfo struct {
	key       string
	endpoints []relay.Endpoint // in ack order: lowest c2r_rtt first
}

// parseRelay reads the <relay> child of the offer ack. Its fields sit
// directly under <relay> (older acks wrap them in <transport>).
func parseRelay(ack *waBinary.Node) (*relayInfo, error) {
	if ack == nil {
		return nil, fmt.Errorf("no offer ack")
	}
	if e, ok := ack.Attrs["error"]; ok && fmt.Sprint(e) != "0" {
		return nil, fmt.Errorf("server rejected the offer: error %v", e)
	}
	r, ok := ack.GetOptionalChildByTag("relay")
	if !ok {
		return nil, fmt.Errorf("offer ack has no <relay>")
	}
	if t, ok := r.GetOptionalChildByTag("transport"); ok {
		r = t
	}
	tokens := map[string][]byte{}
	authTokens := map[string][]byte{}
	info := &relayInfo{}
	var firstToken []byte
	type te struct {
		attrs   waBinary.Attrs
		content []byte
	}
	var tes []te
	for _, c := range r.GetChildren() {
		b, _ := c.Content.([]byte)
		switch c.Tag {
		case "token":
			tokens[fmt.Sprint(c.Attrs["id"])] = b
			if firstToken == nil {
				firstToken = b
			}
		case "auth_token":
			authTokens[fmt.Sprint(c.Attrs["id"])] = b
		case "key":
			info.key = string(b)
		case "te2", "te":
			tes = append(tes, te{c.Attrs, b})
		}
	}
	if info.key == "" {
		return nil, fmt.Errorf("relay block has no key")
	}
	for _, t := range tes {
		if p := fmt.Sprint(t.attrs["protocol"]); t.attrs["protocol"] != nil && p != "udp" && p != "0" {
			continue
		}
		var addr netip.AddrPort
		switch len(t.content) {
		case 6:
			a, _ := netip.AddrFromSlice(t.content[:4])
			addr = netip.AddrPortFrom(a, binary.BigEndian.Uint16(t.content[4:]))
		case 18:
			a, _ := netip.AddrFromSlice(t.content[:16])
			addr = netip.AddrPortFrom(a, binary.BigEndian.Uint16(t.content[16:]))
		default:
			continue
		}
		tok := tokens[fmt.Sprint(t.attrs["token_id"])]
		if tok == nil {
			tok = firstToken
		}
		if tok == nil {
			continue
		}
		info.endpoints = append(info.endpoints, relay.Endpoint{
			Addr:      addr,
			Name:      fmt.Sprint(t.attrs["relay_name"]),
			Token:     tok,
			AuthToken: authTokens[fmt.Sprint(t.attrs["auth_token_id"])],
		})
	}
	if len(info.endpoints) == 0 {
		return nil, fmt.Errorf("relay block has no usable endpoint")
	}
	return info, nil
}
