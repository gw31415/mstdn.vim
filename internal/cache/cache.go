// Package cache keeps on disk what mstdn.vim fetched: the media of the
// statuses (their images), up to a size, the least recently used going
// first; and the latest statuses of each timeline, shown when it is opened
// again before the server answers.
//
// It is in $XDG_CACHE_HOME/mstdn.vim/cache (DefaultDir), readable only by
// the user: the statuses of a home timeline are not public.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// DefaultDir is $XDG_CACHE_HOME/mstdn.vim/cache (~/.cache/mstdn.vim/cache).
func DefaultDir() string {
	dir := os.Getenv("XDG_CACHE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".cache")
	}
	return filepath.Join(dir, "mstdn.vim", "cache")
}

// DefaultMediaBytes is how many bytes of media are kept by default.
const DefaultMediaBytes = 256 << 20

// Cache is the cache in a directory. Its zero value (no Dir) keeps nothing.
type Cache struct {
	Dir string
	// MediaBytes is how many bytes of media are kept (DefaultMediaBytes
	// when 0).
	MediaBytes int64

	mu    sync.Mutex
	size  int64 // of the media, -1 when not counted yet
	ready bool
}

// New returns the cache in dir.
func New(dir string) *Cache { return &Cache{Dir: dir} }

func key(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (c *Cache) mediaDir() string    { return filepath.Join(c.Dir, "media") }
func (c *Cache) timelineDir() string { return filepath.Join(c.Dir, "timelines") }

func (c *Cache) maxBytes() int64 {
	if c.MediaBytes > 0 {
		return c.MediaBytes
	}
	return DefaultMediaBytes
}

// write writes data to path through a temporary file: a reader never sees
// a part of it.
func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}

// Media returns the media of url kept, and makes it the most recently
// used.
func (c *Cache) Media(url string) ([]byte, bool) {
	if c == nil || c.Dir == "" {
		return nil, false
	}
	path := filepath.Join(c.mediaDir(), key(url))
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	now := time.Now()
	os.Chtimes(path, now, now)
	return data, true
}

// HasMedia says whether the media of url is kept.
func (c *Cache) HasMedia(url string) bool {
	if c == nil || c.Dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(c.mediaDir(), key(url)))
	return err == nil
}

// PutMedia keeps the media of url, and removes the least recently used
// when there are more than MediaBytes.
func (c *Cache) PutMedia(url string, data []byte) error {
	if c == nil || c.Dir == "" || int64(len(data)) > c.maxBytes() {
		return nil
	}
	path := filepath.Join(c.mediaDir(), key(url))
	old := int64(0)
	if fi, err := os.Stat(path); err == nil {
		old = fi.Size()
	}
	if err := write(path, data); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ready {
		c.size = c.countMedia()
		c.ready = true
	} else {
		c.size += int64(len(data)) - old
	}
	if c.size > c.maxBytes() {
		c.size = c.evict()
	}
	return nil
}

type entry struct {
	path string
	size int64
	used time.Time
}

func (c *Cache) mediaEntries() []entry {
	var es []entry
	filepath.WalkDir(c.mediaDir(), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			es = append(es, entry{path, fi.Size(), fi.ModTime()})
		}
		return nil
	})
	return es
}

func (c *Cache) countMedia() int64 {
	n := int64(0)
	for _, e := range c.mediaEntries() {
		n += e.size
	}
	return n
}

// evict removes the least recently used media down to 3/4 of the most
// (not again at the next one), and returns the size left.
func (c *Cache) evict() int64 {
	es := c.mediaEntries()
	sort.Slice(es, func(i, j int) bool { return es[i].used.After(es[j].used) })
	limit := c.maxBytes() * 3 / 4
	n := int64(0)
	for _, e := range es {
		if n+e.size > limit {
			os.Remove(e.path)
			continue
		}
		n += e.size
	}
	return n
}

// Statuses returns the statuses kept of the timeline name (as the server
// sent them), the latest first.
func (c *Cache) Statuses(name string) []json.RawMessage {
	if c == nil || c.Dir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(c.timelineDir(), key(name)+".json"))
	if err != nil {
		return nil
	}
	var v struct {
		Name     string            `json:"name"`
		Statuses []json.RawMessage `json:"statuses"`
	}
	if json.Unmarshal(data, &v) != nil || v.Name != name {
		return nil
	}
	return v.Statuses
}

// PutStatuses keeps the statuses of the timeline name.
func (c *Cache) PutStatuses(name string, statuses []json.RawMessage) error {
	if c == nil || c.Dir == "" {
		return nil
	}
	data, err := json.Marshal(map[string]any{"name": name, "statuses": statuses})
	if err != nil {
		return err
	}
	return write(filepath.Join(c.timelineDir(), key(name)+".json"), data)
}

// Clear removes all that is kept.
func (c *Cache) Clear() error {
	if c == nil || c.Dir == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.size, c.ready = 0, true
	return errors.Join(os.RemoveAll(c.mediaDir()), os.RemoveAll(c.timelineDir()))
}

// Size is the bytes of the media kept and the number of timelines.
func (c *Cache) Size() (media int64, timelines int) {
	if c == nil || c.Dir == "" {
		return 0, 0
	}
	media = c.countMedia()
	es, _ := os.ReadDir(c.timelineDir())
	return media, len(es)
}
