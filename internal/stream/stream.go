// Package stream keeps the connections to the streaming API of Mastodon:
// one per account, shared by its timelines, connected again when it is lost.
package stream

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/gw31415/mstdn.vim/internal/api"
)

// Event is a message of the streaming API.
type Event struct {
	Stream  []string `json:"stream"`
	Event   string   `json:"event"`
	Payload string   `json:"payload"`
}

// State is the state of a connection.
type State int

const (
	Closed State = iota
	Connecting
	Open
)

// Handler gets what happens to the connections, from their goroutines.
type Handler interface {
	// Event is an event of the account (username@server).
	Event(user string, ev Event)
	// Opened says the connection is open: reconnected is true when it was
	// open before (statuses may have been missed meanwhile).
	Opened(user string, reconnected bool)
	// Lost says the connection was lost (it is tried again).
	Lost(user string, err error)
}

// Backoff is how long to wait before connecting again after the n-th
// failure in a row (n from 1).
var Backoff = func(n int) time.Duration {
	d := time.Second << min(n-1, 6)
	return min(d, time.Minute)
}

// PingInterval is how often an open connection is checked: one that does
// not answer in PingTimeout is lost (a sleep, another network).
var (
	PingInterval = 30 * time.Second
	PingTimeout  = 10 * time.Second
)

// Hub is the connections.
type Hub struct {
	client  *api.Client
	handler Handler
	ctx     context.Context

	mu    sync.Mutex
	conns map[string]*conn
}

type conn struct {
	acc    api.Account
	subs   map[api.Stream]int // the timelines subscribed to each stream
	state  State
	cancel context.CancelFunc
	kick   chan struct{} // connect now, instead of waiting
	manual bool          // closed by Reconnect
	// out is the messages to send, in order, while open (one writer).
	out    chan message
	closer func() // closes the open connection
}

// New returns a Hub; ctx ends its connections.
func New(ctx context.Context, client *api.Client, handler Handler) *Hub {
	return &Hub{client: client, handler: handler, ctx: ctx, conns: map[string]*conn{}}
}

type message struct {
	Type string `json:"type"`
	api.Stream
}

// send queues a message, when open (the subscriptions are sent as it
// opens otherwise).
func (h *Hub) send(c *conn, typ string, s api.Stream) {
	if c.state != Open {
		return
	}
	select {
	case c.out <- message{typ, s}:
	default:
		// (Full: the connection is stuck. Connect again, which subscribes
		// everything.)
		if c.closer != nil {
			c.closer()
		}
	}
}

// Subscribe subscribes a timeline of acc to s, and connects acc if it is
// not.
func (h *Hub) Subscribe(acc api.Account, s api.Stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[acc.String()]
	if c == nil {
		ctx, cancel := context.WithCancel(h.ctx)
		c = &conn{acc: acc, subs: map[api.Stream]int{}, cancel: cancel,
			kick: make(chan struct{}, 1), out: make(chan message, 256)}
		h.conns[acc.String()] = c
		go h.run(ctx, c)
	}
	c.subs[s]++
	if c.subs[s] == 1 {
		h.send(c, "subscribe", s)
	}
}

// Unsubscribe undoes a Subscribe; the connection is closed with the last
// one.
func (h *Hub) Unsubscribe(acc api.Account, s api.Stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[acc.String()]
	if c == nil || c.subs[s] == 0 {
		return
	}
	c.subs[s]--
	if c.subs[s] > 0 {
		return
	}
	delete(c.subs, s)
	if len(c.subs) == 0 {
		c.cancel()
		delete(h.conns, acc.String())
		return
	}
	h.send(c, "unsubscribe", s)
}

// SetAccount changes the token of the account (logged in again), and
// connects again with it.
func (h *Hub) SetAccount(acc api.Account) {
	h.mu.Lock()
	c := h.conns[acc.String()]
	if c != nil {
		c.acc = acc
	}
	h.mu.Unlock()
	h.Reconnect(acc.String())
}

// Reconnect connects user again now: at once when the connection is lost
// (instead of waiting), after closing it when it is open.
func (h *Hub) Reconnect(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[user]
	if c == nil {
		return
	}
	if c.closer != nil {
		c.manual = true
		c.closer()
	}
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// State is the state of the connection of user.
func (h *Hub) State(user string) State {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.conns[user]; c != nil {
		return c.state
	}
	return Closed
}

// run connects c until ctx ends.
func (h *Hub) run(ctx context.Context, c *conn) {
	defer recoverPanic()
	h.mu.Lock()
	user := c.acc.String()
	h.mu.Unlock()
	opened, failures := false, 0
	for ctx.Err() == nil {
		h.mu.Lock()
		c.state = Connecting
		acc := c.acc
		h.mu.Unlock()
		ws, _, err := websocket.Dial(ctx, h.client.StreamingURL(acc), &websocket.DialOptions{
			HTTPClient: h.client.HTTP, HTTPHeader: h.client.StreamingHeader(acc),
		})
		if err == nil {
			err = h.serve(ctx, c, ws, user, opened)
			opened, failures = true, 0
		}
		h.mu.Lock()
		c.state, c.closer = Closed, nil
		manual := c.manual
		c.manual = false
		h.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		failures++
		if failures == 1 && !manual {
			h.handler.Lost(user, err) // (once, not at each try)
		}
		wait := Backoff(failures)
		if manual {
			wait = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		case <-time.After(wait):
		}
	}
}

// serve subscribes the streams, and reads the events and writes what is
// sent until the connection is lost.
func (h *Hub) serve(ctx context.Context, c *conn, ws *websocket.Conn, user string, reconnected bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer ws.CloseNow()
	ws.SetReadLimit(16 << 20)

	h.mu.Lock()
	for len(c.out) > 0 { // (of a connection before)
		<-c.out
	}
	for s := range c.subs {
		c.out <- message{"subscribe", s}
	}
	c.state = Open
	c.closer = cancel
	h.mu.Unlock()

	errc := make(chan error, 3)
	go func() { // the writer
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-c.out:
				data, _ := json.Marshal(m)
				if err := ws.Write(ctx, websocket.MessageText, data); err != nil {
					errc <- err
					return
				}
			}
		}
	}()
	go func() { // the pings
		t := time.NewTicker(PingInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pctx, pcancel := context.WithTimeout(ctx, PingTimeout)
				err := ws.Ping(pctx)
				pcancel()
				if err != nil {
					errc <- fmt.Errorf("no answer to ping: %w", err)
					return
				}
			}
		}
	}()
	go func() { // the reader
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "mstdn: panic: %v\n%s", r, debug.Stack())
				errc <- fmt.Errorf("panic: %v", r)
			}
		}()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				errc <- err
				return
			}
			var ev Event
			if json.Unmarshal(data, &ev) == nil {
				h.handler.Event(user, ev)
			}
		}
	}()
	h.handler.Opened(user, reconnected)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func recoverPanic() {
	if r := recover(); r != nil {
		fmt.Fprintf(os.Stderr, "mstdn: panic: %v\n%s", r, debug.Stack())
	}
}
