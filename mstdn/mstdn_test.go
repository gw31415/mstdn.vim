package mstdn

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/internal/fakemastodon"
	"github.com/gw31415/mstdn.vim/internal/stream"
	"github.com/gw31415/mstdn.vim/internal/timeline"
)

// editor records the calls of the plugin, and keeps the lines of the
// buffers as mstdn#internal#apply() would.
type editor struct {
	mu    sync.Mutex
	calls []string
	bufs  map[int][]string
	ids   map[int][]string
	signs map[int]string
	last  map[string][]any
}

func newEditor() *editor {
	return &editor{bufs: map[int][]string{}, ids: map[int][]string{}, signs: map[int]string{}, last: map[string][]any{}}
}

func (e *editor) Meta() sdk.Meta { return sdk.Meta{Host: "vim"} }
func (e *editor) Call(ctx context.Context, fn string, args ...any) (any, error) {
	return nil, e.Notify(ctx, fn, args...)
}
func (e *editor) Eval(ctx context.Context, expr string) (any, error) { return nil, nil }
func (e *editor) Cmd(ctx context.Context, cmd string) error          { return nil }

func (e *editor) Notify(ctx context.Context, fn string, args ...any) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.last[fn] = args
	switch fn {
	case "mstdn#internal#msg":
		e.calls = append(e.calls, fmt.Sprint(args...))
	case "mstdn#preview#_image":
		res := args[1].(map[string]any)
		e.calls = append(e.calls, fmt.Sprintf("image %dx%d %dx%d room %d", res["width"], res["height"], res["cols"], res["rows"], res["room"]))
	case "mstdn#preview#_thumbs":
		res := args[1].(map[string]any)
		e.calls = append(e.calls, fmt.Sprintf("thumbs %dx%d %dx%d", res["width"], res["height"], res["cols"], res["rows"]))
	case "mstdn#preview#_error":
		e.calls = append(e.calls, fmt.Sprint("image error: ", args[1]))
	case "mstdn#internal#apply":
		bufnr := args[0].(int)
		lines, ids := e.bufs[bufnr], e.ids[bufnr]
		for _, op := range args[1].([]timeline.Op) {
			switch op.Op {
			case "reset":
				lines = append([]string(nil), op.Lines...)
				ids = append([]string(nil), op.IDs...)
			case "delete":
				lines = append(lines[:op.Lnum-1:op.Lnum-1], lines[op.Lnum-1+op.Count:]...)
				ids = append(ids[:op.Lnum-1:op.Lnum-1], ids[op.Lnum-1+op.Count:]...)
			case "insert":
				lines = append(lines[:op.Lnum:op.Lnum], append(append([]string(nil), op.Lines...), lines[op.Lnum:]...)...)
				ids = append(ids[:op.Lnum:op.Lnum], append(append([]string(nil), op.IDs...), ids[op.Lnum:]...)...)
			case "set":
				copy(lines[op.Lnum-1:], op.Lines)
				copy(ids[op.Lnum-1:], op.IDs)
			}
		}
		if len(ids) != len(lines) {
			panic(fmt.Sprintf("%d ids for %d lines", len(ids), len(lines)))
		}
		e.bufs[bufnr], e.ids[bufnr] = lines, ids
		e.signs[bufnr] = fmt.Sprint(args[2])
	}
	return nil
}

func (e *editor) lines(bufnr int) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.bufs[bufnr]...)
}

// id is the id of the item of the line, as mstdn#timeline#id() gives it.
func (e *editor) id(bufnr, lnum int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ids[bufnr][lnum-1]
}

func (e *editor) messages() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.calls, "\n")
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestPlugin(t *testing.T) {
	stream.Backoff = func(int) time.Duration { return 50 * time.Millisecond }
	srv := fakemastodon.New(30)
	defer srv.Close()
	p := New(Options{
		StorePath: filepath.Join(t.TempDir(), "users.json"),
		Client:    &api.Client{HTTP: &http.Client{}, Scheme: "http"},
		CacheDir:  t.TempDir(),
	})
	defer p.Close(context.Background())
	e := newEditor()
	ctx := context.Background()
	hs := p.Handlers()
	call := func(method string, params ...any) (any, error) { return hs[method](ctx, e, params) }

	// Login.
	call("login", srv.Addr(), "bad")
	waitFor(t, "the error of login", func() bool { return strings.Contains(e.messages(), "login failed") })
	call("login", "https://"+srv.Addr()+"/", fakemastodon.Token)
	user := "alice@" + srv.Addr()
	waitFor(t, "login", func() bool {
		u, _ := call("users")
		return fmt.Sprint(u) == "["+user+"]"
	})

	// A timeline: the 20 latest, then LOAD MORE.
	call("open", int64(3), "mstdn://"+user+"/home")
	waitFor(t, "the timeline", func() bool { return len(e.lines(3)) == 21 })
	if l := e.lines(3); !strings.Contains(l[0], "status 30") || l[20] != timeline.LoadMoreLine {
		t.Fatalf("%q", l)
	}
	waitFor(t, "the stream", func() bool { return srv.Streams() == 1 })

	// LOAD MORE: the 10 older ones, and it goes once there are no more.
	call("loadMore", int64(3), e.id(3, 21))
	waitFor(t, "loadMore", func() bool { return len(e.lines(3)) == 31 })
	call("loadMore", int64(3), e.id(3, 31))
	waitFor(t, "the end", func() bool { return len(e.lines(3)) == 30 })

	// The stream.
	srv.Post("new", "")
	waitFor(t, "update", func() bool { return strings.Contains(e.lines(3)[0], "new") })
	srv.Delete(30)
	waitFor(t, "delete", func() bool { return len(e.lines(3)) == 30 && !strings.Contains(e.lines(3)[1], "status 30") })

	// The status of a line.
	s, err := call("status", int64(3), e.id(3, 1))
	if err != nil || s.(map[string]any)["inReplyToId"] != nil || s.(map[string]any)["account"].(map[string]any)["display_name"] != "Bob" {
		t.Fatalf("%v %v", s, err)
	}
	if id, _ := call("statusId", int64(3), e.id(3, 2)); id != "29" {
		t.Fatalf("%v", id)
	}
	if u, _ := call("user", int64(3)); u != user {
		t.Fatal(u)
	}
	if _, err := call("status", int64(3), "nonexistent"); err == nil {
		t.Fatal("no error for an unknown id")
	}
	if _, err := call("user", int64(4)); err == nil {
		t.Fatal("no error for buffer 4")
	}
	d, err := call("detail", int64(3), e.id(3, 2))
	if err != nil || !strings.Contains(fmt.Sprint(d), "status 29") {
		t.Fatal(d, err)
	}

	// Favourite: the sign.
	res, err := call("request", user, "POST", "/api/v1/statuses/29/favourite")
	if err != nil || res.(map[string]any)["favourited"] != true {
		t.Fatalf("%v %v", res, err)
	}
	if got := e.signs[3]; got != "[map[lnum:2 name:mstdn_fav]]" {
		t.Fatalf("%v", got)
	}
	if _, err := call("request", user, "POST", "/api/v1/statuses/999/favourite"); err == nil {
		t.Fatal("no error for 404")
	}

	// Post and edit send their bodies.
	call("post", user, "POST", "/api/v1/statuses", map[string]any{"status": "hi"})
	call("post", user, "PUT", "/api/v1/statuses/29", map[string]any{"status": "edited"})
	// (In the background: they do not keep the editor waiting.)
	waitFor(t, "post and edit", func() bool {
		srv.Mu().Lock()
		got := strings.Join(srv.Requests, "\n")
		srv.Mu().Unlock()
		return strings.Contains(got, `POST /api/v1/statuses {"status":"hi"}`) && strings.Contains(got, `PUT /api/v1/statuses/29 {"status":"edited"}`)
	})

	// The connection lost: connected again, the latest fetched behind a
	// LOAD MORE (that goes once they reach those of the timeline).
	srv.DropStreams()
	waitFor(t, "disconnected", func() bool { return strings.Contains(e.messages(), "disconnected") })
	waitFor(t, "reconnected", func() bool { return strings.Contains(e.messages(), "reconnected") && srv.Streams() == 1 })
	waitFor(t, "the latest", func() bool {
		l := e.lines(3)
		return strings.Contains(l[0], "hi") && !strings.Contains(l[1], "LOAD MORE")
	})

	// Upload.
	img := filepath.Join(t.TempDir(), "a.png")
	f, _ := os.Create(img)
	png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 4, 3)))
	f.Close()
	if id, err := call("upload", user, img); err != nil || id != "m1" {
		t.Fatalf("%v %v", id, err)
	}
	if _, err := call("upload", user, "/nonexistent"); err == nil {
		t.Fatal("no error")
	}

	// Defaults, timelines, close, logout.
	call("open", int64(5), "mstdn://"+user+"/local/tag/vim")
	if d, _ := call("statusDefaults", int64(5)); fmt.Sprint(d) != "map[status: #vim]" {
		t.Fatal(d)
	}
	if b, _ := call("timelines"); fmt.Sprint(b) != "[3 5]" {
		t.Fatal(b)
	}
	call("close", int64(5))
	call("close", int64(3))
	waitFor(t, "closed", func() bool { return srv.Streams() == 0 })
	if _, err := call("logout", user); err != nil {
		t.Fatal(err)
	}
	if u, _ := call("users"); len(u.([]any)) != 0 {
		t.Fatal(u)
	}
}

// The image of a status: the preview when it has the pixels shown, else
// the original; and the thumbnails side by side.
func TestImage(t *testing.T) {
	srv := fakemastodon.NewRich(20, "")
	defer srv.Close()
	p := New(Options{
		StorePath: filepath.Join(t.TempDir(), "users.json"),
		Client:    &api.Client{HTTP: &http.Client{}, Scheme: "http"},
		CacheDir:  t.TempDir(),
	})
	defer p.Close(context.Background())
	e := newEditor()
	ctx := context.Background()
	hs := p.Handlers()
	call := func(method string, params ...any) (any, error) { return hs[method](ctx, e, params) }
	call("login", srv.Addr(), fakemastodon.Token)
	user := "alice@" + srv.Addr()
	waitFor(t, "login", func() bool { u, _ := call("users"); return fmt.Sprint(u) == "["+user+"]" })
	call("open", int64(1), "mstdn://"+user+"/home")
	waitFor(t, "the timeline", func() bool { return len(e.lines(1)) == 21 })
	gets := func() string {
		srv.Mu().Lock()
		defer srv.Mu().Unlock()
		var g []string
		for _, r := range srv.Requests {
			if strings.HasPrefix(r, "GET /media/") {
				g = append(g, strings.TrimPrefix(r, "GET /media/"))
			}
		}
		sort.Strings(g)
		return fmt.Sprint(g)
	}
	images := func() int { return strings.Count(e.messages(), "image ") }

	// The thumbnails of status 8: 400x300, 300x450 and 400x300, 4 lines
	// of 8x16 high (85, 42 and 85 pixels wide), a cell between them.
	strip := map[string]any{"backend": "kitty", "cols": 40, "rows": 4, "cellWidth": 8, "cellHeight": 16, "exact": true, "kittyId": 2, "selected": 2}
	if _, err := call("thumbnails", int64(1), "8", strip, int64(1)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the thumbnails", func() bool { return strings.Contains(e.messages(), "thumbs ") })
	if m := e.messages(); !strings.Contains(m, "thumbs 232x64 29x4") {
		t.Fatalf("%q", m)
	}
	// Too wide for 20 columns: lower.
	strip["cols"] = 20
	call("thumbnails", int64(1), "8", strip, int64(1))
	waitFor(t, "the thumbnails lower", func() bool { return strings.Contains(e.messages(), "thumbs 160x48 20x3") })
	if g := gets(); g != "[8-1-small.png 8-2-small.png 8-3-small.png]" {
		t.Fatal(g)
	}

	// Status 8: 800x600 (preview 400x300), in 60x20 cells of 8x16: 427x320
	// on the screen: the original.
	req := map[string]any{"backend": "kitty", "rooms": []any{map[string]any{"rows": 20, "cols": 60}, map[string]any{"rows": 2, "cols": 2}},
		"cellWidth": 8, "cellHeight": 16, "exact": true, "kittyId": 1}
	if _, err := call("image", int64(1), "8", int64(1), req, int64(2)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the image", func() bool { return images() == 1 })
	if m := e.messages(); !strings.Contains(m, "image 426x320 54x20 room 0") {
		t.Fatalf("%q", m)
	}
	if g := gets(); g != "[8-1-small.png 8-1.png 8-2-small.png 8-3-small.png]" {
		t.Fatal(g)
	}
	// Smaller: the preview has the pixels (downloaded for the thumbnails).
	req["rooms"] = []any{map[string]any{"rows": 10, "cols": 30}}
	call("image", int64(1), "8", int64(2), req, int64(3))
	waitFor(t, "the preview", func() bool { return images() == 2 })
	if g := gets(); g != "[8-1-small.png 8-1.png 8-2-small.png 8-3-small.png]" {
		t.Fatal(g)
	}
}

// TestCache: the statuses of a timeline are shown again from the cache,
// before (here: without) the server; the fetch is shown as it goes.
func TestCache(t *testing.T) {
	srv := fakemastodon.New(30)
	dir, store := t.TempDir(), filepath.Join(t.TempDir(), "users.json")
	user := "alice@" + srv.Addr()
	api.NewStore(store).Put(api.Account{Username: "alice", Server: srv.Addr(), Token: fakemastodon.Token})
	newPlugin := func() (*Plugin, *editor, func(string, ...any) (any, error)) {
		p := New(Options{StorePath: store, Client: &api.Client{HTTP: &http.Client{}, Scheme: "http"}, CacheDir: dir})
		e := newEditor()
		hs := p.Handlers()
		return p, e, func(method string, params ...any) (any, error) {
			return hs[method](context.Background(), e, params)
		}
	}

	p, e, call := newPlugin()
	call("open", int64(3), "mstdn://"+user+"/home")
	waitFor(t, "the timeline", func() bool { return len(e.lines(3)) == 21 })
	waitFor(t, "the end of the fetch", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		a := e.last["mstdn#internal#progress"]
		return len(a) == 4 && a[1] == "latest" && a[2] == int64(-1)
	})
	call("close", int64(3))
	p.Close(context.Background())
	if n, _ := call("cacheSize"); n.(map[string]any)["timelines"] != 1 {
		t.Fatal(n)
	}
	srv.Close()

	p, e, call = newPlugin()
	defer p.Close(context.Background())
	call("open", int64(5), "mstdn://"+user+"/home")
	waitFor(t, "the cached timeline", func() bool {
		l := e.lines(5)
		return len(l) == 22 && strings.Contains(l[1], "status 30") && l[21] == timeline.LoadMoreLine
	})
	call("clearCache")
	if n, _ := call("cacheSize"); n.(map[string]any)["timelines"] != 0 {
		t.Fatal(n)
	}
}
