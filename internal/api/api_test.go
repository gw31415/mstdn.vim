package api

import (
	"path/filepath"
	"testing"
)

func TestParseURI(t *testing.T) {
	for uri, want := range map[string]string{
		"mstdn://a@x/home":             "user /api/v1/timelines/home ",
		"mstdn://a@x/public":           "public /api/v1/timelines/public local=false&only_media=false&remote=false",
		"mstdn://a@x/public/media":     "public:media /api/v1/timelines/public local=false&only_media=true&remote=false",
		"mstdn://a@x/local":            "public:local /api/v1/timelines/public local=true&only_media=false&remote=false",
		"mstdn://a@x/local/media":      "public:local:media /api/v1/timelines/public local=true&only_media=true&remote=false",
		"mstdn://a@x/remote":           "public:remote /api/v1/timelines/public local=false&only_media=false&remote=true",
		"mstdn://a@x/remote/media":     "public:remote:media /api/v1/timelines/public local=false&only_media=true&remote=true",
		"mstdn://a@x/public/tag/vim":   "hashtag#vim /api/v1/timelines/tag/vim local=false",
		"mstdn://a@x/local/tag/neovim": "hashtag:local#neovim /api/v1/timelines/tag/neovim local=true",
	} {
		u, err := ParseURI(uri)
		if err != nil {
			t.Errorf("%s: %v", uri, err)
			continue
		}
		got := u.Source.Stream.Stream
		if u.Source.Stream.Tag != "" {
			got += "#" + u.Source.Stream.Tag
		}
		got += " " + u.Source.Path + " " + u.Source.Query.Encode()
		if got != want || u.User != "a@x" {
			t.Errorf("%s: %q, want %q", uri, got, want)
		}
	}
	for _, uri := range []string{"mstdn://a@x/list", "mstdn://ax/home", "http://a@x/home", "mstdn://a@x/public/tag/"} {
		if _, err := ParseURI(uri); err == nil {
			t.Errorf("%s: no error", uri)
		}
	}
}

func TestText(t *testing.T) {
	for in, want := range map[string]string{
		`<p>a<br>b</p><p>c</p>`:    "a\nb\n\nc",
		`<p>&lt;tag&gt; &amp;</p>`: "<tag> &",
		`<p><a href="https://x.example/abcdef"><span class="invisible">https://</span><span class="ellipsis">x.example/ab</span><span class="invisible">cdef</span></a></p>`: "x.example/ab…",
	} {
		if got := Text(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestStatus(t *testing.T) {
	s, err := ParseStatus(map[string]any{
		"id": "1", "created_at": "2026-01-01T00:00:00.000Z", "in_reply_to_id": "0",
		"account": map[string]any{"display_name": "A"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m := s.CamelRaw()
	if m["inReplyToId"] != "0" || m["account"].(map[string]any)["display_name"] != "A" {
		t.Errorf("%v", m)
	}
	if _, err := ParseStatus(map[string]any{"error": "x"}); err == nil {
		t.Error("an error is a status")
	}
}

func TestStore(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "a", "users.json"))
	if accs, err := s.List(); err != nil || len(accs) != 0 {
		t.Fatal(accs, err)
	}
	s.Put(Account{"alice", "x", "t1"})
	s.Put(Account{"alice", "x", "t2"})
	s.Put(Account{"bob", "y", "t3"})
	if a, err := s.Get("alice@x"); err != nil || a.Token != "t2" {
		t.Fatal(a, err)
	}
	if err := s.Remove("alice", "x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("alice", "x"); err == nil {
		t.Fatal("removed twice")
	}
	if _, err := s.Get("alice@x"); err == nil {
		t.Fatal("still there")
	}
}

func TestImageURL(t *testing.T) {
	m := Media{Type: "image", URL: "full", PreviewURL: "small", Width: 1600, Height: 1200, PreviewWidth: 640, PreviewHeight: 480}
	if u := m.ImageURL(600, 450); u != "small" {
		t.Error(u)
	}
	if u := m.ImageURL(1200, 900); u != "full" {
		t.Error(u)
	}
	if w, h := m.Size(); w != 1600 || h != 1200 {
		t.Error(w, h)
	}
	m.PreviewWidth, m.PreviewHeight = 0, 0 // (no meta)
	if u := m.ImageURL(10, 10); u != "full" {
		t.Error(u)
	}
	if u := (Media{Type: "video", URL: "mp4", PreviewURL: "small"}).ImageURL(1<<30, 1<<30); u != "small" {
		t.Error(u)
	}
	st, err := ParseStatusJSON([]byte(`{"id":"1","created_at":"2026-12-07T00:00:00Z","account":{},"media_attachments":[{"type":"image","url":"u","preview_url":"p","meta":{"original":{"width":1600,"height":1200},"small":{"width":640,"height":480}}}]}`))
	if err != nil || len(st.Media) != 1 || st.Media[0].Width != 1600 || st.Media[0].PreviewHeight != 480 {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestLinks(t *testing.T) {
	got := Links(`<p><a href="https://m.example/@bob" class="u-url mention">@bob</a> <a href="https://m.example/tags/vim" class="mention hashtag">#vim</a> <a href="https://a.example/very/long"><span class="invisible">https://</span><span class="ellipsis">a.example/very/lo</span></a> <a href="https://a.example/very/long">again</a></p>`)
	if len(got) != 1 || got[0] != "https://a.example/very/long" {
		t.Errorf("%q", got)
	}
}
