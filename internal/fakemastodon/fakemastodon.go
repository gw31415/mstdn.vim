// Package fakemastodon is a Mastodon server for the tests: the REST API and
// the streaming API that mstdn.vim uses, over a timeline in memory.
package fakemastodon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Token is the access token of the user "alice".
const Token = "tok"

// Server is the fake server.
type Server struct {
	*httptest.Server

	mu         sync.Mutex
	statuses   map[int]map[string]any
	nextID     int
	favourited map[int]bool
	reblogged  map[int]bool
	rich       bool
	// Requests are the requests other than GET ("METHOD path body"), and
	// those of the media ("GET path").
	Requests []string
	streams  []*websocket.Conn
	// Subscribed are the subscribe messages received.
	Subscribed []map[string]any
	// Slow is how long the timelines and the media take to send (to see
	// what is shown while they come).
	Slow time.Duration
}

// New starts a server with n statuses (ids 1..n, the greater the newer).
func New(n int) *Server { return start(n, false, "") }

// NewRich starts a server whose statuses are of every kind (boosts,
// replies, content warnings, images, Japanese), listening on addr ("" for
// any port).
func NewRich(n int, addr string) *Server { return start(n, true, addr) }

func start(n int, rich bool, addr string) *Server {
	s := &Server{statuses: map[int]map[string]any{}, favourited: map[int]bool{}, rich: rich}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	if addr != "" {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			panic(err)
		}
		s.Server.Listener.Close()
		s.Server.Listener = l
	}
	s.Server.Start()
	for i := 1; i <= n; i++ {
		s.statuses[i] = s.status(i, fmt.Sprintf("<p>status %d</p>", i), "")
	}
	s.reblogged = map[int]bool{}
	s.nextID = n + 1
	return s
}

// Addr is the "server" of mstdn://alice@{Addr}/home (with scheme http).
func (s *Server) Addr() string { return strings.TrimPrefix(s.URL, "http://") }

var base = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func (s *Server) status(id int, content, inReplyTo string) map[string]any {
	st := map[string]any{
		"id":                strconv.Itoa(id),
		"created_at":        base.Add(time.Duration(id) * time.Minute).Format(time.RFC3339Nano),
		"edited_at":         nil,
		"content":           content,
		"account":           map[string]any{"username": "bob_b", "acct": "bob_b", "display_name": "Bob"},
		"media_attachments": []any{},
		"tags":              []any{},
		"favourited":        s.favourited[id],
		"in_reply_to_id":    nil,
	}
	if inReplyTo != "" {
		st["in_reply_to_id"] = inReplyTo
	}
	if s.rich {
		s.enrich(id, st)
	}
	return st
}

var people = []map[string]any{
	{"username": "ama", "acct": "ama", "display_name": "あま"},
	{"username": "shougo", "acct": "shougo@mstdn.example", "display_name": "Shougo"},
	{"username": "very_long_username_here", "acct": "very_long_username_here", "display_name": "Long Name"},
	{"username": "vimmer", "acct": "vimmer@vim.example", "display_name": "Vimmer 🐱"},
	{"username": "bob_b", "acct": "bob_b", "display_name": "Bob"},
}

var contents = []string{
	`<p>今日は goda.vim でプラグインを書いた。Go で書けるのは<strong>快適</strong>。</p>`,
	`<p>Hello <span class="h-card"><a href="https://mstdn.example/@shougo" class="u-url mention">@<span>shougo</span></a></span>, how is <a href="https://mstdn.example/tags/vim" class="mention hashtag" rel="tag">#<span>vim</span></a> 9.2?</p>`,
	`<p>見て: <a href="https://github.com/gw31415/mstdn.vim" rel="nofollow noopener" target="_blank"><span class="invisible">https://</span><span class="ellipsis">github.com/gw31415/mstdn.vi</span><span class="invisible">m</span></a></p>`,
	`<p>一行目<br />二行目<br />三行目</p><p>次の段落 &amp; エスケープ &lt;tag&gt;</p>`,
	`<p>short</p>`,
	`<p>とても長い投稿です。とても長い投稿です。とても長い投稿です。とても長い投稿です。とても長い投稿です。とても長い投稿です。とても長い投稿です。最後まで読めますか?</p>`,
}

// enrich makes the status id of a kind of its own.
func (s *Server) enrich(id int, st map[string]any) {
	st["account"] = people[id%len(people)]
	st["content"] = contents[id%len(contents)]
	st["url"] = fmt.Sprintf("%s/@%s/%d", s.URL, people[id%len(people)]["username"], id)
	st["replies_count"] = float64(id % 3)
	st["reblogs_count"] = float64(id % 4)
	st["favourites_count"] = float64(id % 5)
	if id%4 == 1 {
		st["in_reply_to_id"] = strconv.Itoa(id - 1)
	}
	if id%6 == 2 {
		st["spoiler_text"] = "ネタバレ注意"
	}
	if id%9 == 4 {
		st["edited_at"] = base.Add(time.Duration(id)*time.Minute + 30*time.Second).Format(time.RFC3339Nano)
	}
	if id%5 == 3 {
		var media []any
		for k := 1; k <= 1+id%3; k++ {
			wd, ht := mediaSize(k, false)
			sw, sh := mediaSize(k, true)
			media = append(media, map[string]any{
				"type": "image", "url": fmt.Sprintf("%s/media/%d-%d.png", s.URL, id, k),
				"preview_url": fmt.Sprintf("%s/media/%d-%d-small.png", s.URL, id, k),
				"description": fmt.Sprintf("画像 %d", k),
				"meta": map[string]any{
					"original": map[string]any{"width": float64(wd), "height": float64(ht)},
					"small":    map[string]any{"width": float64(sw), "height": float64(sh)},
				},
			})
		}
		st["media_attachments"] = media
		st["sensitive"] = id%10 == 8
	}
	if id%7 == 5 {
		orig := map[string]any{}
		for k, v := range st {
			orig[k] = v
		}
		orig["id"] = strconv.Itoa(id + 100000)
		orig["account"] = people[(id+2)%len(people)]
		for k := range st {
			delete(st, k)
		}
		st["id"] = strconv.Itoa(id)
		st["created_at"] = orig["created_at"]
		st["account"] = people[(id+1)%len(people)]
		st["content"] = ""
		st["media_attachments"] = []any{}
		st["tags"] = []any{}
		st["reblog"] = orig
	}
}

// mediaSize is the size of the k-th image of a status (or of its preview).
func mediaSize(k int, small bool) (w, h int) {
	w, h = 800, 600
	if k%2 == 0 {
		w, h = 600, 900
	}
	if small {
		w, h = w/2, h/2
	}
	return w, h
}

// media is an image: a gradient, id-k.png (or its preview id-k-small.png).
func (s *Server) media(w http.ResponseWriter, r *http.Request) {
	var id, k int
	name := strings.TrimPrefix(r.URL.Path, "/media/")
	fmt.Sscanf(name, "%d-%d", &id, &k)
	wd, ht := mediaSize(k, strings.HasSuffix(name, "-small.png"))
	s.mu.Lock()
	s.Requests = append(s.Requests, "GET "+r.URL.Path)
	s.mu.Unlock()
	img := image.NewNRGBA(image.Rect(0, 0, wd, ht))
	for y := 0; y < ht; y++ {
		for x := 0; x < wd; x++ {
			c := color.NRGBA{uint8(x * 255 / wd), uint8(y * 255 / ht), uint8((id * 40 * k) % 256), 255}
			if (x/50+y/50)%2 == 0 {
				c.R /= 2
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	w.Header().Set("Content-Type", "image/png")
	s.send(w, buf.Bytes())
}

// send writes data in parts over s.Slow.
func (s *Server) send(w http.ResponseWriter, data []byte) {
	if s.Slow <= 0 {
		w.Write(data)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	const parts = 20
	for i := range parts {
		w.Write(data[len(data)*i/parts : len(data)*(i+1)/parts])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(s.Slow / parts)
	}
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/streaming" {
		if r.Header.Get("Authorization") != "Bearer "+Token && r.URL.Query().Get("access_token") != Token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		s.stream(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/media/") {
		s.media(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]any{"error": "The access token is invalid"})
		return
	}
	if r.Method != http.MethodGet {
		body, _ := io.ReadAll(r.Body)
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			body = []byte(fmt.Sprintf("multipart %d bytes", len(body)))
		}
		s.mu.Lock()
		s.Requests = append(s.Requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		s.mu.Unlock()
		r.Body = io.NopCloser(strings.NewReader(string(body)))
	}
	path := r.URL.Path
	switch {
	case path == "/api/v1/accounts/verify_credentials":
		writeJSON(w, map[string]any{"username": "alice"})
	case strings.HasPrefix(path, "/api/v1/timelines/"):
		s.timeline(w, r)
	case strings.HasPrefix(path, "/media/"):
		s.media(w, r)
	case strings.HasSuffix(path, "/favourite"), strings.HasSuffix(path, "/unfavourite"),
		strings.HasSuffix(path, "/reblog"), strings.HasSuffix(path, "/unreblog"):
		parts := strings.Split(path, "/")
		id, _ := strconv.Atoi(parts[4])
		s.mu.Lock()
		st := s.statuses[id]
		if st == nil && id > 100000 {
			if b := s.statuses[id-100000]; b != nil {
				st, _ = b["reblog"].(map[string]any)
			}
		}
		if st == nil {
			s.mu.Unlock()
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]any{"error": "Record not found"})
			return
		}
		if r, ok := st["reblog"].(map[string]any); ok {
			st = r
		}
		switch parts[5] {
		case "favourite", "unfavourite":
			st["favourited"] = parts[5] == "favourite"
			st["favourites_count"] = count(st["favourites_count"], parts[5] == "favourite")
		default:
			st["reblogged"] = parts[5] == "reblog"
			st["reblogs_count"] = count(st["reblogs_count"], parts[5] == "reblog")
		}
		var res any = st
		if parts[5] == "reblog" {
			res = map[string]any{"id": strconv.Itoa(1000000 + id), "created_at": time.Now().UTC().Format(time.RFC3339Nano),
				"account": map[string]any{"username": "alice", "acct": "alice", "display_name": "Alice"},
				"content": "", "reblog": st, "media_attachments": []any{}, "tags": []any{}}
		}
		s.mu.Unlock()
		writeJSON(w, res)
	case path == "/api/v1/statuses" && r.Method == http.MethodPost:
		var p struct {
			Status      string `json:"status"`
			InReplyToID string `json:"in_reply_to_id"`
		}
		json.NewDecoder(r.Body).Decode(&p)
		st := s.Post(p.Status, p.InReplyToID)
		writeJSON(w, st)
	case path == "/api/v2/media":
		writeJSON(w, map[string]any{"id": "m1"})
	default:
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{"error": "Record not found"})
	}
}

func (s *Server) timeline(w http.ResponseWriter, r *http.Request) {
	maxID, _ := strconv.Atoi(r.URL.Query().Get("max_id"))
	s.mu.Lock()
	var ids []int
	for id := range s.statuses {
		if maxID == 0 || id < maxID {
			ids = append(ids, id)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ids)))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 40)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	list := []any{}
	for _, id := range ids {
		list = append(list, s.statuses[id])
	}
	s.mu.Unlock()
	data, _ := json.Marshal(list)
	w.Header().Set("Content-Type", "application/json")
	s.send(w, data)
}

// Post adds a status, and sends it to the streams.
func (s *Server) Post(content, inReplyTo string) map[string]any {
	s.mu.Lock()
	id := s.nextID
	s.nextID++
	st := s.status(id, "<p>"+content+"</p>", inReplyTo)
	s.statuses[id] = st
	s.mu.Unlock()
	payload, _ := json.Marshal(st)
	s.Push("update", string(payload))
	return st
}

// Delete deletes a status, and says so to the streams.
func (s *Server) Delete(id int) {
	s.mu.Lock()
	delete(s.statuses, id)
	s.mu.Unlock()
	s.Push("delete", strconv.Itoa(id))
}

// Push sends an event of the stream "user" to the streams.
func (s *Server) Push(event, payload string) {
	s.mu.Lock()
	streams := append([]*websocket.Conn(nil), s.streams...)
	s.mu.Unlock()
	for _, c := range streams {
		wsjson.Write(context.Background(), c, map[string]any{
			"stream": []string{"user"}, "event": event, "payload": payload,
		})
	}
}

// DropStreams closes the connections of the streaming API.
func (s *Server) DropStreams() {
	s.mu.Lock()
	streams := s.streams
	s.streams = nil
	s.mu.Unlock()
	for _, c := range streams {
		c.Close(websocket.StatusGoingAway, "bye")
	}
}

// Streams is the number of open streams.
func (s *Server) Streams() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.streams)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.streams = append(s.streams, c)
	s.mu.Unlock()
	for {
		var m map[string]any
		if err := wsjson.Read(context.Background(), c, &m); err != nil {
			break
		}
		s.mu.Lock()
		s.Subscribed = append(s.Subscribed, m)
		s.mu.Unlock()
	}
	s.mu.Lock()
	for i, x := range s.streams {
		if x == c {
			s.streams = append(s.streams[:i], s.streams[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
}

func count(v any, up bool) float64 {
	f, _ := v.(float64)
	if up {
		return f + 1
	}
	return max(f-1, 0)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Mu guards Requests and Subscribed.
func (s *Server) Mu() *sync.Mutex { return &s.mu }
