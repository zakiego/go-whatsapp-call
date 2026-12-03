// Package call places a 1:1 WhatsApp voice call from a whatsmeow session,
// plays an audio clip once the callee answers, and hangs up.
//
// The callee hears the clip; their side is received but not played anywhere.
package call

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"

	"github.com/zakiego/go-whatsapp-call/mlow"
	"github.com/zakiego/go-whatsapp-call/relay"
	"github.com/zakiego/go-whatsapp-call/rtp"
	"github.com/zakiego/go-whatsapp-call/srtp"
	"github.com/zakiego/go-whatsapp-call/ssrc"
)

// Options tune a call. Zero values pick the defaults.
type Options struct {
	// RingTimeout is how long to wait for an answer. Default 60 s.
	RingTimeout time.Duration
	// LeadIn is the pause after the answer, before the clip, so the callee
	// has the phone at their ear. Default 1.5 s.
	LeadIn time.Duration
	// LeadInSound, when set, plays on a loop during LeadIn instead of
	// silence (a soft "loading" sound, say). 16 kHz mono like the clip.
	LeadInSound []float32
	// OutroSound, when set, plays once right after the clip (a "closing"
	// sound), before Tail and the hang-up. 16 kHz mono.
	OutroSound []float32
	// Tail is how long to stay on after the clip (and outro) ends. Default 1 s.
	Tail time.Duration
	// Logger receives progress; nil discards it.
	Logger *slog.Logger
	// Dial is passed to the relay transport (tests only).
	Dial relay.DialOptions
}

// Result says how a call went.
type Result struct {
	CallID   string
	Answered bool
	// Played is how much of the clip went out after the answer.
	Played time.Duration
	// EndedBy is "us" when we hung up after the clip, "callee" when they hung
	// up or declined, "timeout" when nobody answered.
	EndedBy string
	Reason  string // the callee's terminate/reject reason, if any
}

// Play calls the WhatsApp user peer (a phone number or LID JID), plays pcm
// (16 kHz mono float samples in [-1, 1]) once they answer, then hangs up. It
// blocks until the call is over.
func Play(ctx context.Context, cli *whatsmeow.Client, peer types.JID, pcm []float32, opts Options) (*Result, error) {
	if opts.RingTimeout == 0 {
		opts.RingTimeout = 60 * time.Second
	}
	if opts.LeadIn == 0 {
		opts.LeadIn = 1500 * time.Millisecond
	}
	if opts.Tail == 0 {
		opts.Tail = time.Second
	}
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}

	frames, silence, err := encode(ctx, pcm)
	if err != nil {
		return nil, err
	}
	var lead [][]byte
	if len(opts.LeadInSound) > 0 {
		if lead, _, err = encode(ctx, opts.LeadInSound); err != nil {
			return nil, err
		}
	}
	if len(opts.OutroSound) > 0 {
		outro, _, err := encode(ctx, opts.OutroSound)
		if err != nil {
			return nil, err
		}
		frames = append(frames, outro...)
	}

	c, err := newSession(ctx, cli, peer, log)
	if err != nil {
		return nil, err
	}
	defer c.close()
	return c.run(ctx, frames, lead, silence, opts)
}

// encode turns the clip into MLow frames, padding the last one with silence,
// and encodes one silent frame for the time before the answer.
func encode(ctx context.Context, pcm []float32) (frames [][]byte, silence []byte, err error) {
	enc, err := mlow.NewEncoder(ctx, mlow.Options{})
	if err != nil {
		return nil, nil, err
	}
	defer enc.Close(ctx)
	for i := 0; i < len(pcm); i += mlow.FrameSamples {
		frame := make([]float32, mlow.FrameSamples)
		copy(frame, pcm[i:])
		f, err := enc.Encode(ctx, frame)
		if err != nil {
			return nil, nil, err
		}
		frames = append(frames, f)
	}
	if len(frames) == 0 {
		return nil, nil, errors.New("call: empty clip")
	}
	silence, err = enc.Encode(ctx, make([]float32, mlow.FrameSamples))
	return frames, silence, err
}

type session struct {
	cli     *whatsmeow.Client
	log     *slog.Logger
	self    types.JID // our device LID
	peer    types.JID // callee bare LID
	devices []types.JID
	callID  string
	callKey []byte

	events  chan any
	handler uint32

	mu       sync.Mutex
	relays   []*relay.Controller
	media    *relay.Controller
	answered types.JID // device that accepted

	sentLatencyDestination bool
}

func newSession(ctx context.Context, cli *whatsmeow.Client, peer types.JID, log *slog.Logger) (*session, error) {
	if cli.Store.ID == nil || cli.Store.LID.IsEmpty() {
		return nil, errors.New("call: session isn't logged in or has no LID")
	}
	self := cli.Store.LID
	self.Device = cli.Store.ID.Device

	if peer.Server != types.HiddenUserServer {
		pn := peer.ToNonAD()
		lid, err := cli.Store.LIDs.GetLIDForPN(ctx, pn)
		if err != nil || lid.IsEmpty() {
			// A device query by phone number stores the LID mapping.
			cli.GetUserDevicesContext(ctx, []types.JID{pn})
			lid, err = cli.Store.LIDs.GetLIDForPN(ctx, pn)
		}
		if err != nil || lid.IsEmpty() {
			return nil, fmt.Errorf("call: no LID known for %s (message them first): %v", peer, err)
		}
		peer = lid
	}
	peer = peer.ToNonAD()
	devices, err := cli.GetUserDevicesContext(ctx, []types.JID{peer})
	if err != nil {
		return nil, fmt.Errorf("call: device list for %s: %w", peer, err)
	}
	devices = withPrimary(peer, devices)

	key := make([]byte, 32)
	rand.Read(key)
	s := &session{
		cli: cli, log: log, self: self, peer: peer, devices: devices,
		callID: newCallID(), callKey: key, events: make(chan any, 64),
	}
	s.handler = cli.AddEventHandler(s.onEvent)
	return s, nil
}

// withPrimary makes sure device 0 is in the list, first, written bare.
func withPrimary(peer types.JID, devices []types.JID) []types.JID {
	out := []types.JID{peer}
	for _, d := range devices {
		if d.User == peer.User && d.Device != 0 {
			out = append(out, d)
		}
	}
	return out
}

func (s *session) onEvent(evt any) {
	var id string
	switch e := evt.(type) {
	case *events.CallPreAccept:
		id = e.CallID
	case *events.CallAccept:
		id = e.CallID
	case *events.CallRelayLatency:
		id = e.CallID
	case *events.CallTerminate:
		id = e.CallID
	case *events.CallReject:
		id = e.CallID
	default:
		return
	}
	if id == s.callID {
		select {
		case s.events <- evt:
		default:
		}
	}
}

func (s *session) close() {
	s.cli.RemoveEventHandler(s.handler)
}

// send sends a <call> stanza to the callee and returns its message id.
func (s *session) send(ctx context.Context, child waBinary.Node) (string, error) {
	id := s.cli.DangerousInternals().GenerateRequestID()
	return id, s.cli.DangerousInternals().SendNode(ctx, callStanza(s.peer, id, child))
}

// sendOffer sends the offer and returns the relay allocation from its ack.
func (s *session) sendOffer(ctx context.Context) (*relayInfo, error) {
	plaintext, err := callKeyPlaintext(s.callKey)
	if err != nil {
		return nil, err
	}
	in := s.cli.DangerousInternals()
	toNodes, includeIdentity, err := in.EncryptMessageForDevices(ctx, s.devices, s.callID, plaintext, nil, waBinary.Attrs{"count": "0"})
	if err != nil {
		return nil, fmt.Errorf("call: encrypt call key: %w", err)
	}
	if len(toNodes) == 0 {
		return nil, errors.New("call: could not encrypt the call key for any device")
	}
	var encrypted []string
	for _, n := range toNodes {
		typ := ""
		if c := n.GetChildren(); len(c) > 0 {
			typ = fmt.Sprint(c[0].Attrs["type"])
		}
		encrypted = append(encrypted, fmt.Sprintf("%v=%s", n.Attrs["jid"], typ))
	}
	s.log.Info("call key encrypted", "devices", len(s.devices), "encrypted", encrypted, "identity", includeIdentity)
	p := offerParams{callID: s.callID, creator: s.self, privacy: privacyFallback, toNodes: toNodes}
	if tok, err := s.cli.Store.PrivacyTokens.GetPrivacyToken(ctx, s.peer); err == nil && tok != nil && len(tok.Token) > 0 {
		p.privacy = tok.Token
	}
	if includeIdentity {
		n := in.MakeDeviceIdentityNode()
		p.identity = &n
	}

	id := in.GenerateRequestID()
	ch := in.WaitResponse(id)
	if err := in.SendNode(ctx, callStanza(s.peer, id, offerNode(p))); err != nil {
		in.CancelResponse(id, ch)
		return nil, fmt.Errorf("call: send offer: %w", err)
	}
	select {
	case ack := <-ch:
		return parseRelay(ack)
	case <-time.After(15 * time.Second):
		in.CancelResponse(id, ch)
		return nil, errors.New("call: no ack for the offer")
	case <-ctx.Done():
		in.CancelResponse(id, ch)
		return nil, ctx.Err()
	}
}

func (s *session) run(ctx context.Context, frames, lead [][]byte, silence []byte, opts Options) (*Result, error) {
	res := &Result{CallID: s.callID}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	selfLID := lidString(s.self)
	keys, err := srtp.DeriveE2E(s.callKey, selfLID)
	if err != nil {
		return nil, err
	}
	plan := ssrc.RelayPlan(s.callID, selfLID)
	subscription := relay.Subscription(plan)

	info, err := s.sendOffer(ctx)
	if err != nil {
		return nil, err
	}
	s.log.Info("ringing", "call", s.callID, "relays", len(info.endpoints))

	// One controller per IPv4 relay; media goes to the first ready one.
	readyCh := make(chan *relay.Controller, 2*len(info.endpoints))
	for _, base := range info.endpoints {
		if !base.Addr.Addr().Is4() {
			continue
		}
		for _, ep := range base.Candidates() {
			dial := opts.Dial
			if dial.Log == nil {
				dial.Log = s.log
			}
			s.log.Info("relay", "addr", ep.Addr, "connect", ep.ConnectAddr(), "name", ep.Name)
			ctl, err := relay.StartController(ctx, ep, info.key, subscription, nil, dial)
			if err != nil {
				s.log.Warn("relay dial failed", "relay", ep.ConnectAddr(), "err", err)
				continue
			}
			s.relays = append(s.relays, ctl)
			go func() {
				select {
				case <-ctl.Ready():
					readyCh <- ctl
				case <-ctl.Failed():
					s.log.Warn("relay failed", "relay", ep.ConnectAddr(), "err", ctl.Err())
				case <-ctx.Done():
				}
			}()
		}
	}
	if len(s.relays) == 0 {
		s.hangUp(context.WithoutCancel(ctx), time.Time{})
		return nil, errors.New("call: no IPv4 relay to dial")
	}

	var tsStart [2]byte
	rand.Read(tsStart[:])
	sender := rtp.NewSender(plan[0], &keys, (uint32(tsStart[0])<<8|uint32(tsStart[1]))&0x7FFF, "")

	ring := time.NewTimer(opts.RingTimeout)
	defer ring.Stop()
	tick := time.NewTicker(60 * time.Millisecond)
	defer tick.Stop()
	tick.Stop() // starts once a relay is ready

	var (
		answeredAt time.Time
		next       int // next clip frame
		nextLead   int // next lead-in frame
		clipDone   time.Time
	)
	for {
		select {
		case <-ctx.Done():
			s.hangUp(context.WithoutCancel(ctx), answeredAt)
			return res, ctx.Err()

		case ctl := <-readyCh:
			s.mu.Lock()
			first := s.media == nil
			if first {
				s.media = ctl
			}
			s.mu.Unlock()
			if first {
				s.log.Info("relay ready", "relay", ctl.Endpoint().Addr, "connect", ctl.Endpoint().ConnectAddr())
				tick.Reset(60 * time.Millisecond)
				s.sendLatency(ctx)
			}

		case <-ring.C:
			if answeredAt.IsZero() {
				s.log.Info("no answer")
				res.EndedBy = "timeout"
				s.hangUp(context.WithoutCancel(ctx), answeredAt)
				return res, nil
			}

		case evt := <-s.events:
			switch e := evt.(type) {
			case *events.CallPreAccept:
				s.log.Info("ringing on a device", "device", e.From)
				s.sendLatency(ctx)
			case *events.CallRelayLatency:
				s.sendLatency(ctx)
			case *events.CallAccept:
				if !answeredAt.IsZero() {
					continue
				}
				answeredAt = time.Now()
				res.Answered = true
				s.mu.Lock()
				s.answered = e.From
				s.mu.Unlock()
				s.log.Info("answered", "device", e.From)
				s.send(ctx, simpleNode("mute_v2", s.callID, s.self, waBinary.Attrs{"mute-state": "0"}))
			case *events.CallTerminate:
				s.log.Info("terminate", "from", e.From, "node", e.Data.String())
				// Other devices stop ringing with accepted_elsewhere; the
				// accept itself is what counts.
				if s.fromOther(e.From) || fmt.Sprint(e.Data.Attrs["reason"]) == "accepted_elsewhere" {
					continue
				}
				res.EndedBy, res.Reason = "callee", fmt.Sprint(e.Data.Attrs["reason"])
				s.log.Info("callee hung up", "reason", res.Reason)
				return res, nil
			case *events.CallReject:
				reason := fmt.Sprint(e.Data.Attrs["reason"])
				s.log.Info("reject", "from", e.From, "node", e.Data.String())
				// A companion device that can't decrypt the key rejects with
				// "enc"; the others keep ringing.
				if s.fromOther(e.From) || (reason == "enc" && e.From.Device != 0) {
					continue
				}
				res.EndedBy, res.Reason = "callee", fmt.Sprint(e.Data.Attrs["reason"])
				s.log.Info("callee declined", "reason", res.Reason)
				return res, nil
			}

		case <-tick.C:
			payload := silence
			answered := !answeredAt.IsZero()
			playing := answered && time.Since(answeredAt) >= opts.LeadIn
			if answered && !playing && len(lead) > 0 {
				payload = lead[nextLead%len(lead)]
				nextLead++
			}
			if playing && next < len(frames) {
				payload = frames[next]
				next++
				res.Played += 60 * time.Millisecond
				if next == len(frames) {
					clipDone = time.Now()
				}
			}
			if err := s.sendFrame(sender, payload); err != nil {
				s.log.Warn("send media", "err", err)
			}
			if !clipDone.IsZero() && time.Since(clipDone) >= opts.Tail {
				res.EndedBy = "us"
				s.hangUp(context.WithoutCancel(ctx), answeredAt)
				s.log.Info("clip played, hung up", "played", res.Played)
				return res, nil
			}
		}
	}
}

// fromOther reports whether a stanza came from a device other than the one
// that answered (those are ignored after the answer).
func (s *session) fromOther(from types.JID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.answered.IsEmpty() && from != s.answered
}

func (s *session) sendFrame(sender *rtp.Sender, payload []byte) error {
	s.mu.Lock()
	media := s.media
	s.mu.Unlock()
	if media == nil {
		return nil
	}
	pkts, err := sender.Frame(payload)
	if err != nil {
		return err
	}
	for _, p := range pkts {
		if err := media.Send(p.Data); err != nil {
			return err
		}
	}
	return nil
}

// sendLatency sends one relaylatency per open relay. The first one of the
// call also lists the callee's devices.
func (s *session) sendLatency(ctx context.Context) {
	s.mu.Lock()
	var open []*relay.Controller
	seen := map[netip.AddrPort]bool{}
	for _, r := range s.relays {
		if a := r.Endpoint().Addr; r.Open() && !seen[a] {
			seen[a] = true
			open = append(open, r)
		}
	}
	dest := !s.sentLatencyDestination && len(open) > 0
	if dest {
		s.sentLatencyDestination = true
	}
	s.mu.Unlock()
	for i, r := range open {
		rtt := int(r.RTT() / time.Millisecond)
		if rtt == 0 {
			rtt = 30
		}
		var d []types.JID
		if dest && i == 0 {
			d = s.devices
		}
		if _, err := s.send(ctx, relayLatencyNode(s.callID, s.self, r.Endpoint(), rtt, d)); err != nil {
			s.log.Warn("relaylatency", "err", err)
		}
	}
}

// hangUp ends the call the way the phone does: a terminate with the call
// length in ms and no reason. It waits for the server's ack so the stanza is
// delivered before the caller tears the session down.
func (s *session) hangUp(ctx context.Context, answeredAt time.Time) {
	extra := waBinary.Attrs{}
	if !answeredAt.IsZero() {
		ms := strconv.FormatInt(time.Since(answeredAt).Milliseconds(), 10)
		extra["duration"] = ms
		extra["audio_duration"] = ms
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	in := s.cli.DangerousInternals()
	id := in.GenerateRequestID()
	ch := in.WaitResponse(id)
	if err := in.SendNode(ctx, callStanza(s.peer, id, simpleNode("terminate", s.callID, s.self, extra))); err != nil {
		in.CancelResponse(id, ch)
		s.log.Warn("terminate", "err", err)
		return
	}
	select {
	case ack := <-ch:
		s.log.Info("terminate acked", "ack", ack.String())
	case <-ctx.Done():
		in.CancelResponse(id, ch)
		s.log.Warn("terminate not acked")
	}
}
