// Package mstdn is the goda.vim plugin "mstdn", the Go side of mstdn.vim, a
// Mastodon client.
//
// A timeline is a buffer (":edit mstdn://alice@example.com/home"), and each
// buffer has its own state: its statuses (timeline.Timeline) and what the
// buffer shows of them (timeline.View). A change (a status that came by
// the streaming API, one fetched, one favourited) changes the state, and
// only the lines that changed are sent to the editor
// (mstdn#internal#apply()). The connections to the streaming API are
// shared by the timelines of an account (stream.Hub), and connected again
// when they are lost: the statuses missed meanwhile are behind a LOAD MORE.
package mstdn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/internal/cache"
	"github.com/gw31415/mstdn.vim/internal/imageview"
	"github.com/gw31415/mstdn.vim/internal/stream"
	"github.com/gw31415/mstdn.vim/internal/timeline"
)

// ScriptVersion goes with s:version of autoload/goda_mstdn.vim: bump both
// when the methods change.
const ScriptVersion = 2

// Plugin is the plugin "mstdn".
type Plugin struct {
	store  *api.Store
	client *api.Client
	hub    *stream.Hub
	images imageview.Cache // the last images, in memory
	cache  *cache.Cache    // the media and the statuses, on disk
	tmp    string          // the directory of the images prepared

	ctx    context.Context // ended by Close
	cancel context.CancelFunc

	mu      sync.Mutex
	host    sdk.Host // the editor, for what is done in the background
	buffers map[int]*buffer
}

// buffer is a timeline buffer.
type buffer struct {
	bufnr int
	acc   api.Account
	src   api.Source

	mu      sync.Mutex // the state, and the order of what is sent
	tl      timeline.Timeline
	view    timeline.View
	signs   string          // the signs sent last
	loading map[string]bool // the LOAD MOREs being fetched
	closed  bool            // the buffer was closed (or opened again)
	name    string          // of the timeline in the cache: user@server/path
	saving  *time.Timer     // the statuses are kept in the cache soon
	limit   int             // how many statuses are fetched at once (0: as the server does)
}

// MaxFetch is how many statuses are fetched at once at most (the most the
// servers give).
const MaxFetch = 40

// Options are those of New.
type Options struct {
	// StorePath is the file of the accounts (api.DefaultStorePath()).
	StorePath string
	// Client talks to the servers (api.NewClient()).
	Client *api.Client
	// CacheDir is the directory of the cache (cache.DefaultDir()); "-":
	// none.
	CacheDir string
}

// New returns the plugin.
func New(o Options) *Plugin {
	if o.StorePath == "" {
		o.StorePath = api.DefaultStorePath()
	}
	if o.Client == nil {
		o.Client = api.NewClient()
	}
	switch o.CacheDir {
	case "":
		o.CacheDir = cache.DefaultDir()
	case "-":
		o.CacheDir = ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Plugin{
		store:   api.NewStore(o.StorePath),
		client:  o.Client,
		images:  imageview.Cache{Size: 32},
		cache:   cache.New(o.CacheDir),
		ctx:     ctx,
		cancel:  cancel,
		buffers: map[int]*buffer{},
	}
	p.hub = stream.New(ctx, o.Client, p)
	return p
}

func (p *Plugin) Name() string       { return "mstdn" }
func (p *Plugin) ScriptVersion() int { return ScriptVersion }

// Close closes the connections, keeps the statuses of the timelines in the
// cache and removes the images prepared.
func (p *Plugin) Close(ctx context.Context) error {
	p.cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, b := range p.buffers {
		p.save(b)
	}
	if p.tmp != "" {
		os.RemoveAll(p.tmp)
	}
	return nil
}

// Handlers are the methods. Those that Vim script notifies (goda#notify())
// show their errors with mstdn#internal#msg() instead of returning them.
func (p *Plugin) Handlers() map[string]sdk.Handler {
	return map[string]sdk.Handler{
		// Accounts.
		"login":  p.notified(p.login),
		"users":  p.handler(p.users),
		"logout": p.handler(p.logout),
		// The REST API.
		"request": p.handler(p.request),
		"post":    p.notified(p.post),
		"upload":  p.handler(p.upload),
		// Timelines.
		"open":           p.notified(p.open),
		"close":          p.notified(p.closeBuffer),
		"timelines":      p.handler(p.timelines),
		"user":           p.handler(p.user),
		"status":         p.handler(p.status),
		"statusId":       p.handler(p.statusID),
		"statusDefaults": p.handler(p.statusDefaults),
		"loadMore":       p.notified(p.loadMore),
		"reconnect":      p.notified(p.reconnect),
		"redraw":         p.notified(p.redraw),
		"clearCache":     p.handler(p.clearCache),
		"cacheSize":      p.handler(p.cacheSize),
		// The popup of a status.
		"detail":     p.handler(p.detail),
		"image":      p.notified(p.image),
		"thumbnails": p.notified(p.thumbnails),
	}
}

type method func(ctx context.Context, params []any) (any, error)

func (p *Plugin) handler(fn method) sdk.Handler {
	return func(ctx context.Context, h sdk.Host, params []any) (any, error) {
		p.setHost(h)
		return fn(ctx, params)
	}
}

func (p *Plugin) notified(fn method) sdk.Handler {
	return func(ctx context.Context, h sdk.Host, params []any) (any, error) {
		p.setHost(h)
		if _, err := fn(ctx, params); err != nil {
			p.msgError(err)
		}
		return nil, nil
	}
}

func (p *Plugin) setHost(h sdk.Host) {
	p.mu.Lock()
	p.host = h
	p.mu.Unlock()
}

// notify calls a function of the editor without waiting: the calls run in
// the order they were made.
func (p *Plugin) notify(fn string, args ...any) {
	p.mu.Lock()
	h := p.host
	p.mu.Unlock()
	if h == nil {
		return
	}
	if err := h.Notify(p.ctx, fn, args...); err != nil && p.ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "mstdn: %s: %v\n", fn, err)
	}
}

// setState shows the state of the timeline bufnr: "live", "connecting"...
// (b:mstdn_state).
func (p *Plugin) setState(bufnr int, state string) {
	p.notify("mstdn#internal#state", bufnr, state)
}

func serverOf(user string) string {
	if _, server, err := api.ParseUser(user); err == nil {
		return server
	}
	return "server"
}

func (p *Plugin) msg(text string) { p.notify("mstdn#internal#msg", text, "INFO") }

// secret is what must not be shown: a token in a URL.
var secret = regexp.MustCompile(`(access_token=)[^&\s"]+`)

func (p *Plugin) msgError(err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		p.notify("mstdn#internal#msg", secret.ReplaceAllString(err.Error(), "${1}..."), "ERROR")
	}
}

// background runs fn in a goroutine, showing its error; a panic does not
// end the binary.
func (p *Plugin) background(fn func() error) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "mstdn: panic: %v\n%s", r, debug.Stack())
				p.msgError(fmt.Errorf("internal error: %v", r))
			}
		}()
		p.msgError(fn())
	}()
}

// --- Accounts ---

// login(server, token)
func (p *Plugin) login(ctx context.Context, params []any) (any, error) {
	var server, token string
	if err := sdk.DecodeArgs(params, &server, &token); err != nil {
		return nil, err
	}
	server = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(server, "https://"), "http://"), "/")
	p.background(func() error {
		username, err := p.client.VerifyCredentials(p.ctx, server, token)
		if err != nil {
			return err
		}
		acc := api.Account{Username: username, Server: server, Token: token}
		if err := p.store.Put(acc); err != nil {
			return err
		}
		// The timelines open use the new token.
		if bs := p.buffersOf(acc.String()); len(bs) > 0 {
			p.mu.Lock()
			for _, b := range bs {
				b.acc = acc
			}
			p.mu.Unlock()
			p.hub.SetAccount(acc)
		}
		p.msg(fmt.Sprintf("Logged in as %s. Open mstdn://%s/home", acc, acc))
		// The timelines opened before (empty) are opened again.
		p.notify("mstdn#internal#logged_in", acc.String())
		return nil
	})
	return nil, nil
}

// users() returns the accounts: ["username@server", ...].
func (p *Plugin) users(ctx context.Context, params []any) (any, error) {
	accs, err := p.store.List()
	if err != nil {
		return nil, err
	}
	users := make([]any, len(accs))
	for i, a := range accs {
		users[i] = a.String()
	}
	return users, nil
}

// logout(user)
func (p *Plugin) logout(ctx context.Context, params []any) (any, error) {
	var user string
	if err := sdk.DecodeArgs(params, &user); err != nil {
		return nil, err
	}
	username, server, err := api.ParseUser(user)
	if err != nil {
		return nil, err
	}
	if err := p.store.Remove(username, server); err != nil {
		return nil, err
	}
	// Its timelines stop.
	for _, b := range p.buffersOf(user) {
		p.closeBufnr(b.bufnr)
	}
	return nil, nil
}

// --- The REST API ---

// request(user, method, endpoint [, body]) calls the REST API and returns
// its answer. A status in the answer (a favourite, a boost, an edit) is
// shown in the timelines of the user.
func (p *Plugin) request(ctx context.Context, params []any) (any, error) {
	var user, method, endpoint string
	var body any
	if err := sdk.DecodeArgs(params, &user, &method, &endpoint, sdk.Optional(&body)); err != nil {
		return nil, err
	}
	acc, err := p.store.Get(user)
	if err != nil {
		return nil, err
	}
	res, err := p.client.REST(p.ctx, acc, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if s, err := api.ParseStatus(res); err == nil {
		p.updated(user, s)
	}
	return res, nil
}

// post(user, method, endpoint [, body]) is request() in the background:
// what Vim script notifies does not wait for the server.
// A 5th parameter is a message to show once it is done.
func (p *Plugin) post(ctx context.Context, params []any) (any, error) {
	done := ""
	if len(params) > 4 {
		done, _ = params[4].(string)
		params = params[:4]
	}
	p.background(func() error {
		if _, err := p.request(p.ctx, params); err != nil {
			return err
		}
		if done != "" {
			p.msg(done)
		}
		return nil
	})
	return nil, nil
}

// updated shows the status s changed (or a boost of s, the boost and s) in
// the timelines of user.
func (p *Plugin) updated(user string, s *api.Status) {
	for _, b := range p.buffersOf(user) {
		b.mu.Lock()
		changed := b.tl.Update(s)
		if s.Reblog != nil {
			changed = b.tl.Update(s.Reblog) || changed
		}
		if changed {
			p.sync(b)
		}
		b.mu.Unlock()
	}
}

// upload(user, src) uploads an image and returns the id of the media. src
// is "clipboard", a file, a URL (http, https) or a List of bytes.
func (p *Plugin) upload(ctx context.Context, params []any) (any, error) {
	var user string
	var src any
	if err := sdk.DecodeArgs(params, &user, &src); err != nil {
		return nil, err
	}
	acc, err := p.store.Get(user)
	if err != nil {
		return nil, err
	}
	var data []byte
	switch v := src.(type) {
	case string:
		switch {
		case v == "clipboard":
			data, err = imageview.Clipboard(ctx)
		case strings.HasPrefix(v, "http://"), strings.HasPrefix(v, "https://"):
			data, err = p.client.Download(ctx, v)
		default:
			data, err = os.ReadFile(v)
		}
	case []any:
		data = make([]byte, len(v))
		for i, x := range v {
			n, ok := sdk.Int(x)
			if !ok || n < 0 || n > 255 {
				return nil, fmt.Errorf("byte %d is %v", i, x)
			}
			data[i] = byte(n)
		}
	default:
		return nil, fmt.Errorf("not an image: %v", src)
	}
	if err != nil {
		return nil, err
	}
	jpg, err := imageview.ToJPEG(data)
	if err != nil {
		return nil, err
	}
	return p.client.UploadMedia(ctx, acc, "image.jpeg", jpg)
}

// --- Timelines ---

// sync sends what changed of b to the editor; the caller holds b.mu.
func (p *Plugin) sync(b *buffer) {
	if b.closed {
		return
	}
	ops := b.view.Sync(&b.tl)
	var signs []any
	var key strings.Builder
	for i, it := range b.tl.Items {
		if m := timeline.Marks(it); m != "" {
			signs = append(signs, map[string]any{"lnum": int64(i + 1), "name": "mstdn_" + m})
			fmt.Fprintf(&key, "%d%s ", i, m)
		}
	}
	if len(ops) == 0 && key.String() == b.signs {
		return
	}
	b.signs = key.String()
	if signs == nil {
		signs = []any{}
	}
	if ops == nil {
		ops = []timeline.Op{}
	}
	p.notify("mstdn#internal#apply", b.bufnr, ops, signs)
	if len(ops) > 0 {
		p.saveSoon(b)
	}
}

func (p *Plugin) buffersOf(user string) []*buffer {
	p.mu.Lock()
	defer p.mu.Unlock()
	var bs []*buffer
	for _, b := range p.buffers {
		if b.acc.String() == user {
			bs = append(bs, b)
		}
	}
	return bs
}

func (p *Plugin) buffer(params []any) (*buffer, error) {
	var bufnr int
	if len(params) == 0 {
		return nil, errors.New("no buffer number")
	}
	if err := sdk.Decode(params[0], &bufnr); err != nil {
		return nil, fmt.Errorf("buffer number: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.buffers[bufnr]
	if !ok {
		return nil, fmt.Errorf("buffer %d is not a timeline", bufnr)
	}
	return b, nil
}

// itemAt returns the item of the buffer: (bufnr, id). id is that of the
// line (b:mstdn_ids), or the id of a status.
func (p *Plugin) itemAt(params []any) (*buffer, timeline.Item, error) {
	b, err := p.buffer(params)
	if err != nil {
		return nil, timeline.Item{}, err
	}
	var id string
	if err := sdk.DecodeArgs(params[1:min(2, len(params))], &id); err != nil {
		return nil, timeline.Item{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	it, ok := b.tl.Find(id)
	if !ok {
		return nil, timeline.Item{}, fmt.Errorf("%s is not in the timeline", id)
	}
	return b, it, nil
}

func (p *Plugin) statusAt(params []any) (*buffer, *api.Status, error) {
	b, it, err := p.itemAt(params)
	if err != nil {
		return nil, nil, err
	}
	if it.LoadMore {
		return nil, nil, errors.New("LOAD MORE is not a status")
	}
	return b, it.Status, nil
}

// open(bufnr, bufname [, rows]) starts the timeline of a mstdn:// buffer
// (again when it was). rows: the lines of its window, the statuses
// fetched at once (MaxFetch at most; those of the cache are all shown).
func (p *Plugin) open(ctx context.Context, params []any) (any, error) {
	var bufnr, rows int
	var bufname string
	if err := sdk.DecodeArgs(params, &bufnr, &bufname, sdk.Optional(&rows)); err != nil {
		return nil, err
	}
	p.closeBufnr(bufnr)
	uri, err := api.ParseURI(bufname)
	if err != nil {
		return nil, err
	}
	acc, err := p.store.Get(uri.User)
	if err != nil {
		p.setState(bufnr, "not logged in: :call mstdn#user#login('"+serverOf(uri.User)+"')")
		return nil, fmt.Errorf("%w (log in with :call mstdn#user#login('%s'))", err, serverOf(uri.User))
	}
	b := &buffer{bufnr: bufnr, acc: acc, src: uri.Source, loading: map[string]bool{},
		limit: min(max(rows, 0), MaxFetch),
		name:  strings.TrimSuffix(strings.TrimPrefix(bufname, "mstdn://"), "/")}
	p.mu.Lock()
	p.buffers[bufnr] = b
	p.mu.Unlock()
	p.restore(b)
	if p.hub.State(acc.String()) == stream.Open {
		p.setState(bufnr, "live")
	} else {
		p.setState(bufnr, "connecting")
	}
	p.hub.Subscribe(acc, uri.Source.Stream)
	p.refresh(b)
	return nil, nil
}

// closeBuffer(bufnr) forgets the timeline of a buffer deleted.
func (p *Plugin) closeBuffer(ctx context.Context, params []any) (any, error) {
	var bufnr int
	if err := sdk.DecodeArgs(params, &bufnr); err != nil {
		return nil, err
	}
	p.closeBufnr(bufnr)
	return nil, nil
}

func (p *Plugin) closeBufnr(bufnr int) {
	p.mu.Lock()
	b, ok := p.buffers[bufnr]
	delete(p.buffers, bufnr)
	p.mu.Unlock()
	if ok {
		b.mu.Lock()
		b.closed = true
		if b.saving != nil {
			b.saving.Stop()
		}
		b.mu.Unlock()
		p.save(b)
		p.hub.Unsubscribe(b.acc, b.src.Stream)
	}
}

// --- Cache ---

// cachedStatuses is how many of the latest statuses of a timeline are kept.
const cachedStatuses = 40

// saveAfter is how long after a change the statuses are kept.
const saveAfter = 3 * time.Second

// restore shows the statuses of b kept in the cache, before the server
// answers.
func (p *Plugin) restore(b *buffer) {
	raws := p.cache.Statuses(b.name)
	var ss []*api.Status
	for _, r := range raws {
		if s, err := api.ParseStatusJSON(r); err == nil {
			ss = append(ss, s)
		}
	}
	if len(ss) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tl.Add(ss)
	b.tl.AddOlder()
	p.sync(b)
}

// save keeps the latest statuses of b in the cache.
func (p *Plugin) save(b *buffer) {
	b.mu.Lock()
	ss := b.tl.Latest(cachedStatuses)
	b.mu.Unlock()
	if len(ss) == 0 {
		return
	}
	raws := make([]json.RawMessage, 0, len(ss))
	for _, s := range ss {
		if data, err := json.Marshal(s.Raw); err == nil {
			raws = append(raws, data)
		}
	}
	p.cache.PutStatuses(b.name, raws)
}

// saveSoon keeps the statuses of b a little later, once they settle; the
// caller holds b.mu.
func (p *Plugin) saveSoon(b *buffer) {
	if b.closed || p.cache == nil || p.cache.Dir == "" {
		return
	}
	if b.saving != nil {
		b.saving.Stop()
	}
	b.saving = time.AfterFunc(saveAfter, func() { p.save(b) })
}

// clearCache() removes the media and the statuses kept.
func (p *Plugin) clearCache(ctx context.Context, params []any) (any, error) {
	return nil, p.cache.Clear()
}

// cacheSize() returns {media: bytes, timelines: count} of the cache.
func (p *Plugin) cacheSize(ctx context.Context, params []any) (any, error) {
	media, timelines := p.cache.Size()
	return map[string]any{"media": media, "timelines": timelines, "dir": p.cache.Dir}, nil
}

func (p *Plugin) timelines(ctx context.Context, params []any) (any, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	bufnrs := make([]int, 0, len(p.buffers))
	for n := range p.buffers {
		bufnrs = append(bufnrs, n)
	}
	slices.Sort(bufnrs)
	res := make([]any, len(bufnrs))
	for i, n := range bufnrs {
		res[i] = int64(n)
	}
	return res, nil
}

// user(bufnr) is the account of the timeline.
func (p *Plugin) user(ctx context.Context, params []any) (any, error) {
	b, err := p.buffer(params)
	if err != nil {
		return nil, err
	}
	return b.acc.String(), nil
}

// status(bufnr, id) is the status of the line (the one boosted, of a
// boost), the keys of its top level in camelCase.
func (p *Plugin) status(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	return s.Target().CamelRaw(), nil
}

// statusId(bufnr, id) is the id of the status to act on (the status
// boosted, of a boost).
func (p *Plugin) statusID(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	return s.Target().ID, nil
}

// statusDefaults(bufnr) is what a new status of the timeline starts with:
// the hashtag of a hashtag timeline.
func (p *Plugin) statusDefaults(ctx context.Context, params []any) (any, error) {
	b, err := p.buffer(params)
	if err != nil {
		return map[string]any{"status": ""}, nil
	}
	if tag := b.src.Stream.Tag; tag != "" {
		return map[string]any{"status": " #" + tag}, nil
	}
	return map[string]any{"status": ""}, nil
}

// refresh puts a LOAD MORE at the top of b and fetches the latest statuses
// into it: the first ones, or those missed while not connected.
func (p *Plugin) refresh(b *buffer) {
	b.mu.Lock()
	lm := b.tl.AddLoadMore()
	p.sync(b)
	b.mu.Unlock()
	p.background(func() error { return p.fill(b, lm) })
}

// fill fetches the statuses of the LOAD MORE lm: those older than the
// status above it (the latest at the top). lm goes once they reach the
// status below it, or there are no more.
func (p *Plugin) fill(b *buffer, lm string) error {
	b.mu.Lock()
	newer, older, err := b.tl.Around(lm)
	loading := err == nil && b.loading[lm]
	if err == nil {
		b.loading[lm] = true
	}
	b.mu.Unlock()
	if err != nil || loading {
		return err // (a press while it loads does nothing)
	}
	b.mu.Lock()
	b.tl.SetLoading(lm, true)
	p.sync(b)
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.loading, lm)
		b.tl.SetLoading(lm, false)
		p.sync(b)
		b.mu.Unlock()
	}()
	maxID := ""
	if newer != nil {
		maxID = newer.ID
	}
	// (How much came, on the line of lm.)
	meter := newMeter(func(done, total int64) {
		if done < 0 {
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.tl.SetProgress(lm, done, total)
		p.sync(b)
	})
	defer meter.done()
	statuses, err := p.client.Timeline(api.WithProgress(p.ctx, meter.part(0)), b.acc, b.src, maxID, b.limit)
	if err != nil {
		return fmt.Errorf("%s: %w", b.acc, err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tl.Add(statuses)
	reached := older != nil && slices.ContainsFunc(statuses, func(s *api.Status) bool { return s.ID == older.ID })
	// (No statuses: none newer than newer, or the timeline is empty.)
	if reached || len(statuses) == 0 {
		b.tl.Delete(lm)
	}
	p.sync(b)
	return nil
}

// loadMore(bufnr, id) fetches the statuses of the LOAD MORE id.
func (p *Plugin) loadMore(ctx context.Context, params []any) (any, error) {
	b, it, err := p.itemAt(params)
	if err != nil {
		return nil, err
	}
	if !it.LoadMore {
		return nil, errors.New("not a LOAD MORE")
	}
	if p.hub.State(b.acc.String()) == stream.Closed {
		p.hub.Reconnect(b.acc.String())
	}
	p.background(func() error { return p.fill(b, it.ID) })
	return nil, nil
}

// reconnect(bufnr) connects the account of the timeline again, or all
// those whose connection is lost with 0.
func (p *Plugin) reconnect(ctx context.Context, params []any) (any, error) {
	var bufnr int
	if err := sdk.DecodeArgs(params, sdk.Optional(&bufnr)); err != nil {
		return nil, err
	}
	if bufnr != 0 {
		b, err := p.buffer(params)
		if err != nil {
			return nil, err
		}
		p.hub.Reconnect(b.acc.String())
		return nil, nil
	}
	p.mu.Lock()
	users := map[string]bool{}
	for _, b := range p.buffers {
		users[b.acc.String()] = true
	}
	p.mu.Unlock()
	for u := range users {
		if p.hub.State(u) == stream.Closed {
			p.hub.Reconnect(u)
		}
	}
	return nil, nil
}

// redraw(bufnr) sends all the lines again.
func (p *Plugin) redraw(ctx context.Context, params []any) (any, error) {
	b, err := p.buffer(params)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tl.Rerender()
	b.view.Reset()
	b.signs = "?"
	p.sync(b)
	return nil, nil
}

// --- stream.Handler ---

// Event shows an event of the streaming API in the timelines it is for.
func (p *Plugin) Event(user string, ev stream.Event) {
	if len(ev.Stream) == 0 {
		return
	}
	var s *api.Status
	switch ev.Event {
	case "update", "status.update":
		var err error
		if s, err = api.ParseStatusJSON([]byte(ev.Payload)); err != nil {
			return
		}
	case "delete":
	default:
		return
	}
	for _, b := range p.buffersOf(user) {
		if b.src.Stream.Stream != ev.Stream[0] {
			continue
		}
		if tag := b.src.Stream.Tag; tag != "" && (len(ev.Stream) < 2 || !strings.EqualFold(ev.Stream[1], tag)) {
			continue
		}
		b.mu.Lock()
		switch ev.Event {
		case "update":
			b.tl.Add([]*api.Status{s})
		case "status.update":
			b.tl.Update(s)
		case "delete":
			b.tl.Delete(ev.Payload)
		}
		p.sync(b)
		b.mu.Unlock()
	}
}

// Opened fetches what the timelines missed while the connection was lost.
func (p *Plugin) Opened(user string, reconnected bool) {
	for _, b := range p.buffersOf(user) {
		p.setState(b.bufnr, "live")
	}
	if !reconnected {
		return // (open() fetched the latest)
	}
	p.msg(user + ": reconnected.")
	for _, b := range p.buffersOf(user) {
		p.refresh(b)
	}
}

// Lost says the connection was lost.
func (p *Plugin) Lost(user string, err error) {
	bs := p.buffersOf(user)
	if len(bs) == 0 {
		return
	}
	for _, b := range bs {
		p.setState(b.bufnr, "disconnected, reconnecting")
	}
	p.msgError(fmt.Errorf("%s: disconnected, reconnecting (%v)", user, err))
}
