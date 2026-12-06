// Package stream keeps the connections to the streaming API of Mastodon:
// one per account, shared by its timelines, connected again when it is lost.
package stream

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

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
	ws     *websocket.Conn
	cancel context.CancelFunc
	kick   chan struct{} // connect now, instead of waiting
	manual bool          // closed by Reconnect
}

// New returns a Hub; ctx ends its connections.
func New(ctx context.Context, client *api.Client, handler Handler) *Hub {
	return &Hub{client: client, handler: handler, ctx: ctx, conns: map[string]*conn{}}
}

type message struct {
	Type string `json:"type"`
	api.Stream
}

func (h *Hub) send(c *conn, typ string, s api.Stream) {
	if c.state != Open || c.ws == nil {
		return // (subscribed once open)
	}
	ws := c.ws
	go wsjson.Write(h.ctx, ws, message{typ, s})
}

// Subscribe subscribes a timeline of acc to s, and connects acc if it is
// not.
func (h *Hub) Subscribe(acc api.Account, s api.Stream) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[acc.String()]
	if c == nil {
		ctx, cancel := context.WithCancel(h.ctx)
		c = &conn{acc: acc, subs: map[api.Stream]int{}, cancel: cancel, kick: make(chan struct{}, 1)}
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

// Reconnect connects user again now: at once when the connection is lost
// (instead of waiting), after closing it when it is open.
func (h *Hub) Reconnect(user string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.conns[user]
	if c == nil {
		return
	}
	if c.ws != nil {
		c.manual = true
		go c.ws.Close(websocket.StatusNormalClosure, "reconnect")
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

func (h *Hub) setState(c *conn, s State, ws *websocket.Conn) []api.Stream {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.state, c.ws = s, ws
	var streams []api.Stream
	for s := range c.subs {
		streams = append(streams, s)
	}
	return streams
}

// run connects c until ctx ends.
func (h *Hub) run(ctx context.Context, c *conn) {
	user := c.acc.String()
	opened, failures := false, 0
	for ctx.Err() == nil {
		h.setState(c, Connecting, nil)
		ws, _, err := websocket.Dial(ctx, h.client.StreamingURL(c.acc), &websocket.DialOptions{HTTPClient: h.client.HTTP})
		if err == nil {
			ws.SetReadLimit(16 << 20)
			streams := h.setState(c, Open, ws)
			for _, s := range streams {
				if err = wsjson.Write(ctx, ws, message{"subscribe", s}); err != nil {
					break
				}
			}
			if err == nil {
				h.handler.Opened(user, opened)
				opened, failures = true, 0
				err = h.read(ctx, ws, user)
			}
			ws.CloseNow()
		}
		h.setState(c, Closed, nil)
		if ctx.Err() != nil {
			return
		}
		failures++
		h.mu.Lock()
		manual := c.manual
		c.manual = false
		h.mu.Unlock()
		if failures == 1 && !manual {
			h.handler.Lost(user, err) // (once, not at each try)
		}
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		case <-time.After(Backoff(failures)):
		}
	}
}

func (h *Hub) read(ctx context.Context, ws *websocket.Conn, user string) error {
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		var ev Event
		if json.Unmarshal(data, &ev) == nil {
			h.handler.Event(user, ev)
		}
	}
}
