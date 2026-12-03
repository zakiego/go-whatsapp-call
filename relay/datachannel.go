package relay

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// RelayFingerprint is the DTLS certificate fingerprint every WhatsApp relay
// presents on its DataChannel endpoint.
const RelayFingerprint = "sha-256 F9:CA:0C:98:A3:CC:71:D6:42:CE:5A:E2:53:D2:15:20:D3:1B:BA:D8:57:A4:F0:AF:BE:0B:FB:F3:6B:0C:A0:68"

// Credentials authenticate us to one relay endpoint. They come from the offer
// ack: ICE ufrag is the base64 of the endpoint's auth token (or its relay
// token when it has none), ICE password is the relay key text.
type Credentials struct {
	AuthToken []byte
	Key       string
}

func (c Credentials) ufrag() string { return base64.StdEncoding.EncodeToString(c.AuthToken) }

// DataChannel carries relay packets over a WebRTC DataChannel: ICE to the
// relay's single host candidate, DTLS with us as client, then one SCTP
// message per STUN, RTP or RTCP packet, unordered and never retransmitted.
type DataChannel struct {
	pc *webrtc.PeerConnection
	dc *webrtc.DataChannel

	open    chan struct{}
	closeMu sync.Once
	mu      sync.Mutex
	queue   [][]byte // packets sent before the channel opened
}

// DialOptions tune DialDataChannel. The zero value is right for real relays.
type DialOptions struct {
	// Fingerprint pins the relay's DTLS certificate; empty means
	// RelayFingerprint. Tests point it at a fake relay.
	Fingerprint string
	// Settings, when set, is used instead of a default setting engine.
	Settings *webrtc.SettingEngine
	// BeforeAnswer, when set, sees our offer before ICE starts. Tests use it
	// to bring a fake relay up with our credentials, as a real relay already
	// has its own.
	BeforeAnswer func(offerSDP string) error
	// Log, when set, gets transport and control events.
	Log *slog.Logger
}

// DialDataChannel starts connecting to the relay at addr and returns right
// away; packets sent before the channel opens are queued. onPacket runs for
// every packet the relay sends, on pion's goroutine.
func DialDataChannel(addr netip.AddrPort, creds Credentials, onPacket func([]byte), opts DialOptions) (*DataChannel, error) {
	if len(creds.AuthToken) == 0 || creds.Key == "" {
		return nil, errors.New("relay: missing ICE credentials")
	}
	if opts.Fingerprint == "" {
		opts.Fingerprint = RelayFingerprint
	}
	se := opts.Settings
	if se == nil {
		se = &webrtc.SettingEngine{}
		se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	}
	api := webrtc.NewAPI(webrtc.WithSettingEngine(*se))
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	t := &DataChannel{pc: pc, open: make(chan struct{})}

	negotiated, id := true, uint16(0)
	ordered, retransmits := false, uint16(0)
	t.dc, err = pc.CreateDataChannel("pre-negotiated", &webrtc.DataChannelInit{
		Negotiated: &negotiated, ID: &id, Ordered: &ordered, MaxRetransmits: &retransmits,
	})
	if err != nil {
		pc.Close()
		return nil, err
	}
	t.dc.OnOpen(func() {
		t.mu.Lock()
		queued := t.queue
		t.queue = nil
		close(t.open)
		t.mu.Unlock()
		if opts.Log != nil {
			opts.Log.Info("relay channel open", "relay", addr, "flushing", len(queued))
		}
		for _, p := range queued {
			t.dc.Send(p)
		}
	})
	t.dc.OnMessage(func(m webrtc.DataChannelMessage) { onPacket(m.Data) })
	if l := opts.Log; l != nil {
		pc.OnICEConnectionStateChange(func(s webrtc.ICEConnectionState) { l.Info("relay ice", "relay", addr, "state", s.String()) })
		pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) { l.Info("relay transport", "relay", addr, "state", s.String()) })
	}

	offer, err := pc.CreateOffer(nil)
	if err == nil {
		err = pc.SetLocalDescription(offer)
	}
	if err == nil && opts.BeforeAnswer != nil {
		err = opts.BeforeAnswer(offer.SDP)
	}
	if err == nil {
		answer := relayAnswer(offer.SDP, addr, creds, opts.Fingerprint)
		err = pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer})
	}
	if err != nil {
		pc.Close()
		return nil, fmt.Errorf("relay: negotiate with %s: %w", addr, err)
	}
	return t, nil
}

// relayAnswer fakes the relay's SDP answer from our own offer: same media
// section and SCTP port, the relay's credentials and pinned certificate, and
// one host candidate at the relay address.
func relayAnswer(offer string, addr netip.AddrPort, creds Credentials, fingerprint string) string {
	var out []string
	inMedia := false
	for _, line := range strings.Split(strings.ReplaceAll(offer, "\r\n", "\n"), "\n") {
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "a=candidate:"), line == "a=end-of-candidates",
			strings.HasPrefix(line, "a=ice-options:"):
			continue
		case strings.HasPrefix(line, "a=setup:"):
			line = "a=setup:passive"
		case strings.HasPrefix(line, "a=ice-ufrag:"):
			line = "a=ice-ufrag:" + creds.ufrag()
		case strings.HasPrefix(line, "a=ice-pwd:"):
			line = "a=ice-pwd:" + creds.Key
		case strings.HasPrefix(line, "a=fingerprint:"):
			line = "a=fingerprint:" + fingerprint
		case strings.HasPrefix(line, "a=max-message-size:"):
			line = "a=max-message-size:1200"
		case strings.HasPrefix(line, "m="):
			inMedia = true
		}
		out = append(out, line)
	}
	if inMedia {
		out = append(out,
			fmt.Sprintf("a=candidate:2 1 udp 2122262783 %s %d typ host generation 0 network-cost 5", addr.Addr(), addr.Port()),
			"a=end-of-candidates")
	}
	return strings.Join(out, "\r\n") + "\r\n"
}

// WaitOpen blocks until the channel is open or ctx ends.
func (t *DataChannel) WaitOpen(ctx context.Context) error {
	select {
	case <-t.open:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Send sends one packet, or queues it until the channel opens.
func (t *DataChannel) Send(p []byte) error {
	t.mu.Lock()
	select {
	case <-t.open:
		t.mu.Unlock()
		return t.dc.Send(p)
	default:
		t.queue = append(t.queue, append([]byte(nil), p...))
		t.mu.Unlock()
		return nil
	}
}

// RTT is the current round trip time of the selected ICE pair, or 0.
func (t *DataChannel) RTT() time.Duration {
	for _, s := range t.pc.GetStats() {
		if p, ok := s.(webrtc.ICECandidatePairStats); ok && p.Nominated && p.CurrentRoundTripTime > 0 {
			return time.Duration(p.CurrentRoundTripTime * float64(time.Second))
		}
	}
	return 0
}

// Close tears the connection down.
func (t *DataChannel) Close() error {
	var err error
	t.closeMu.Do(func() { err = t.pc.Close() })
	return err
}
