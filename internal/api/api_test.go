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
