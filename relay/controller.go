package relay

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"
)

// Endpoint is one relay address from the offer ack, with the credentials
// that go with it.
type Endpoint struct {
	Addr      netip.AddrPort // as listed in the ack
	Name      string         // relay_name, echoed in relaylatency
	Token     []byte         // RELAY-TOKEN for allocate
	AuthToken []byte         // ICE ufrag source; Token when the relay has none
	// Connect, when set, overrides where the transport connects.
	Connect netip.AddrPort
}

// ConnectAddr is where the DataChannel connects by default. WhatsApp's web
// clients reach IPv4 relays on port 3480 whatever the ack lists, except one
// address that only listens on 3478. Meta's edge relays (listed on 3478)
// haven't answered on 3480 in tests, so callers also try the listed port
// (see Candidates).
func (e Endpoint) ConnectAddr() netip.AddrPort {
	if e.Connect.IsValid() {
		return e.Connect
	}
	if e.Addr.Addr().Is4() {
		if e.Addr.Addr() == netip.MustParseAddr("157.240.24.133") {
			return netip.AddrPortFrom(e.Addr.Addr(), 3478)
		}
		return netip.AddrPortFrom(e.Addr.Addr(), 3480)
	}
	return e.Addr
}

// Timings of the relay control loop.
const (
	AllocateRetry     = 500 * time.Millisecond
	KeepaliveInterval = 1100 * time.Millisecond
)

// Controller runs one relay: it opens the transport, allocates until the
// relay answers, answers its binding requests and keeps the allocation alive.
// Non-STUN packets from the relay go to the media callback.
type Controller struct {
	ep           Endpoint
	key          []byte
	subscription []byte
	connID       [8]byte
	tr           *DataChannel
	onMedia      func([]byte)
	log          *slog.Logger

	ready     chan struct{}
	readyOnce sync.Once
	failed    chan struct{}
	failOnce  sync.Once
	err       error
}

// StartController dials the relay and starts the control loop, which runs
// until ctx ends. key is the relay key text from the ack; subscription is
// the encoded stream plan.
func StartController(ctx context.Context, ep Endpoint, key string, subscription []byte, onMedia func([]byte), opts DialOptions) (*Controller, error) {
	c := &Controller{
		ep: ep, key: []byte(key), subscription: subscription, connID: ConnectionID(ep.Addr),
		onMedia: onMedia, ready: make(chan struct{}), failed: make(chan struct{}), log: opts.Log,
	}
	auth := ep.AuthToken
	if len(auth) == 0 {
		auth = ep.Token
	}
	tr, err := DialDataChannel(ep.ConnectAddr(), Credentials{AuthToken: auth, Key: key}, c.receive, opts)
	if err != nil {
		return nil, err
	}
	c.tr = tr
	go c.loop(ctx)
	return c, nil
}

func (c *Controller) loop(ctx context.Context) {
	defer c.tr.Close()
	allocate := time.NewTicker(AllocateRetry)
	defer allocate.Stop()
	c.sendAllocate()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.failed:
			return
		case <-allocate.C:
			c.sendAllocate()
		case <-c.ready:
			allocate.Stop()
			keepalive := time.NewTicker(KeepaliveInterval)
			defer keepalive.Stop()
			c.tr.Send(Keepalive(newTxID()))
			for {
				select {
				case <-ctx.Done():
					return
				case <-c.failed:
					return
				case <-keepalive.C:
					c.tr.Send(Keepalive(newTxID()))
				}
			}
		}
	}
}

func (c *Controller) sendAllocate() {
	c.tr.Send(Allocate(newTxID(), c.ep.Token, c.subscription, c.connID, c.key))
}

func (c *Controller) receive(p []byte) {
	if !IsSTUN(p) {
		if c.onMedia != nil {
			c.onMedia(p)
		}
		return
	}
	m, err := Parse(p)
	if err != nil {
		return
	}
	if c.log != nil {
		c.log.Info("relay stun in", "relay", c.ep.Addr, "type", fmt.Sprintf("%#04x", m.Type))
	}
	switch m.Type {
	case TypeAllocateSuccess:
		if cid, ok := m.Get(AttrConnectionID); ok && len(cid) == 8 {
			copy(c.connID[:], cid)
		}
		c.markReady()
	case TypeBindingRequest:
		c.tr.Send(BindingSuccess(m.TxID, c.key))
		c.markReady()
	case TypeBindingSuccess:
		c.markReady()
	case TypeAllocateError:
		code, _ := m.Get(AttrErrorCode)
		c.fail(fmt.Errorf("relay %s refused the allocation: %s", c.ep.Addr, errorText(code)))
	}
}

func errorText(v []byte) string {
	if len(v) < 4 {
		return "no error code"
	}
	return fmt.Sprintf("%d %s", int(v[2]&7)*100+int(v[3]), v[4:])
}

func (c *Controller) markReady() { c.readyOnce.Do(func() { close(c.ready) }) }

func (c *Controller) fail(err error) {
	c.failOnce.Do(func() {
		c.err = err
		close(c.failed)
	})
}

// Ready is closed once the relay accepted the allocation.
func (c *Controller) Ready() <-chan struct{} { return c.ready }

// Failed is closed if the relay refused us; Err says why.
func (c *Controller) Failed() <-chan struct{} { return c.failed }

// Err is why the relay failed, if it did.
func (c *Controller) Err() error {
	select {
	case <-c.failed:
		return c.err
	default:
		return nil
	}
}

// Endpoint is the relay this controller runs.
func (c *Controller) Endpoint() Endpoint { return c.ep }

// Send sends a media packet (RTP or RTCP, already protected) to the relay.
func (c *Controller) Send(p []byte) error {
	select {
	case <-c.ready:
		return c.tr.Send(p)
	default:
		return errors.New("relay: not ready")
	}
}

// RTT is the transport's current round trip time, or 0 if unknown.
func (c *Controller) RTT() time.Duration { return c.tr.RTT() }

// Open reports whether the transport is connected.
func (c *Controller) Open() bool {
	select {
	case <-c.tr.open:
		return true
	default:
		return false
	}
}

func newTxID() TxID {
	var t TxID
	rand.Read(t[:])
	return t
}

// Candidates are the connect addresses worth trying for an endpoint: the
// default (3480 for IPv4) and, when different, the port the ack lists.
func (e Endpoint) Candidates() []Endpoint {
	def := e.ConnectAddr()
	out := []Endpoint{e}
	out[0].Connect = def
	if e.Addr != def {
		alt := e
		alt.Connect = e.Addr
		out = append(out, alt)
	}
	return out
}
