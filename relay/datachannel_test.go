package relay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// A fake relay: a pion peer that answers with fixed ICE credentials, a known
// certificate and a DTLS server role, on a fixed loopback port. Our dialer must
// reach it with nothing but the address, the credentials and the fingerprint,
// exactly as with a real relay.
func TestDataChannelAgainstFakeRelay(t *testing.T) {
	token := make([]byte, 70) // real auth tokens are 70 bytes; base64 has + / =
	rand.Read(token)
	creds := Credentials{AuthToken: token, Key: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16))}

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	cert, err := webrtc.GenerateCertificate(key)
	if err != nil {
		t.Fatal(err)
	}
	fps, _ := cert.GetFingerprints()
	fingerprint := fps[0].Algorithm + " " + strings.ToUpper(fps[0].Value)

	port := freeUDPPort(t)
	relaySE := webrtc.SettingEngine{}
	relaySE.SetICECredentials(creds.ufrag(), creds.Key)
	relaySE.SetAnsweringDTLSRole(webrtc.DTLSRoleServer)
	relaySE.SetEphemeralUDPPortRange(port, port)
	relaySE.SetIncludeLoopbackCandidate(true)
	relaySE.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	relaySE.SetLite(true)
	relayPC, err := webrtc.NewAPI(webrtc.WithSettingEngine(relaySE)).NewPeerConnection(
		webrtc.Configuration{Certificates: []webrtc.Certificate{*cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer relayPC.Close()
	negotiated, id := true, uint16(0)
	relayDC, _ := relayPC.CreateDataChannel("pre-negotiated", &webrtc.DataChannelInit{Negotiated: &negotiated, ID: &id})
	relayDC.OnMessage(func(m webrtc.DataChannelMessage) {
		relayDC.Send(append([]byte("echo:"), m.Data...)) // echo back
	})

	got := make(chan []byte, 4)
	ourSE := &webrtc.SettingEngine{}
	ourSE.SetIncludeLoopbackCandidate(true)
	ourSE.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})

	// A real relay knows its credentials up front; the fake one needs our
	// offer first, so bring it up before our ICE starts.
	relayUp := func(offer string) error {
		if err := relayPC.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
			return err
		}
		ans, err := relayPC.CreateAnswer(nil)
		if err != nil {
			return err
		}
		gathered := webrtc.GatheringCompletePromise(relayPC)
		if err := relayPC.SetLocalDescription(ans); err != nil {
			return err
		}
		<-gathered
		return nil
	}
	dc, err := DialDataChannel(netip.MustParseAddrPort(fmt.Sprintf("127.0.0.1:%d", port)), creds,
		func(p []byte) { got <- p }, DialOptions{Fingerprint: fingerprint, Settings: ourSE, BeforeAnswer: relayUp})
	if err != nil {
		t.Fatal(err)
	}
	defer dc.Close()

	if err := dc.Send([]byte("queued")); err != nil { // before open: queued
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := dc.WaitOpen(ctx); err != nil {
		t.Fatalf("channel never opened: %v", err)
	}
	dc.Send([]byte("hello"))
	for _, want := range []string{"echo:queued", "echo:hello"} {
		select {
		case p := <-got:
			if string(p) != want {
				t.Fatalf("got %q, want %q", p, want)
			}
		case <-ctx.Done():
			t.Fatalf("no %q from the fake relay", want)
		}
	}
}

func TestRelayAnswer(t *testing.T) {
	offer := "v=0\r\na=setup:actpass\r\na=ice-ufrag:abc\r\na=ice-pwd:def\r\na=ice-options:trickle\r\n" +
		"a=fingerprint:sha-256 AA\r\nm=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\n" +
		"a=sctp-port:5000\r\na=max-message-size:262144\r\na=candidate:1 1 udp 1 10.0.0.1 5 typ host\r\na=end-of-candidates\r\n"
	got := relayAnswer(offer, netip.MustParseAddrPort("192.0.2.1:3480"), Credentials{AuthToken: []byte{0xfb, 0xff}, Key: "k=="}, RelayFingerprint)
	for _, want := range []string{"a=setup:passive", "a=ice-ufrag:+/8=", "a=ice-pwd:k==", "a=fingerprint:" + RelayFingerprint,
		"a=max-message-size:1200", "a=candidate:2 1 udp 2122262783 192.0.2.1 3480 typ host generation 0 network-cost 5", "a=sctp-port:5000"} {
		if !strings.Contains(got, want+"\r\n") {
			t.Errorf("answer lacks %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"10.0.0.1", "ice-options", "actpass"} {
		if strings.Contains(got, gone) {
			t.Errorf("answer still has %q", gone)
		}
	}
}

// freeUDPPort finds a loopback UDP port nothing holds right now.
func freeUDPPort(t *testing.T) uint16 {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}
