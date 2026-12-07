package cache

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMedia(t *testing.T) {
	c := New(t.TempDir())
	c.MediaBytes = 100
	if _, ok := c.Media("a"); ok {
		t.Fatal("empty cache has a")
	}
	c.PutMedia("a", bytes.Repeat([]byte("a"), 40))
	// a is older: it goes first.
	os.Chtimes(filepath.Join(c.mediaDir(), key("a")), time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	c.PutMedia("b", bytes.Repeat([]byte("b"), 40))
	if d, ok := c.Media("a"); !ok || len(d) != 40 {
		t.Fatal("a is not kept")
	}
	// (a is used now: b is the least recently used.)
	os.Chtimes(filepath.Join(c.mediaDir(), key("b")), time.Now().Add(-2*time.Hour), time.Now().Add(-2*time.Hour))
	c.PutMedia("c", bytes.Repeat([]byte("c"), 40))
	if _, ok := c.Media("b"); ok {
		t.Error("b is kept: over the size")
	}
	if _, ok := c.Media("c"); !ok {
		t.Error("c is not kept")
	}
	if fi, err := os.Stat(c.Dir); err != nil || fi.Mode().Perm()&0o077 != 0 {
		// (The directory of the test is not made by the cache.)
		if fi, err := os.Stat(c.mediaDir()); err != nil || fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("readable by others: %v", fi.Mode())
		}
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Media("c"); ok {
		t.Error("cleared, c is kept")
	}
}

func TestStatuses(t *testing.T) {
	c := New(t.TempDir())
	if c.Statuses("x") != nil {
		t.Fatal("empty cache has statuses")
	}
	sts := []json.RawMessage{json.RawMessage(`{"id":"1"}`), json.RawMessage(`{"id":"2"}`)}
	if err := c.PutStatuses("alice@example.com/home", sts); err != nil {
		t.Fatal(err)
	}
	got := c.Statuses("alice@example.com/home")
	if len(got) != 2 || string(got[1]) != `{"id":"2"}` {
		t.Errorf("%s", got)
	}
	if c.Statuses("alice@example.com/local") != nil {
		t.Error("another timeline")
	}
	var zero *Cache
	if zero.Statuses("x") != nil || zero.PutStatuses("x", sts) != nil {
		t.Error("nil cache")
	}
}
