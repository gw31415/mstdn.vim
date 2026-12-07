// Package timeline is the content of a timeline buffer: its statuses in
// order, the LOAD MOREs where statuses are missing, and their lines.
package timeline

import (
	"crypto/rand"
	"fmt"
	"sort"
	"time"

	"github.com/gw31415/mstdn.vim/internal/api"
)

// Item is a line: a status, or a LOAD MORE where the statuses between
// those around it were not fetched (the connection was lost).
type Item struct {
	LoadMore  bool
	Loading   bool   // a LOAD MORE being fetched
	Progress  string // how much of it came (Bar), while it is fetched
	ID        string
	CreatedAt time.Time
	Status    *api.Status // nil for a LOAD MORE
	line      string      // Line(), made once
}

func statusItem(s *api.Status) Item {
	it := Item{ID: s.ID, CreatedAt: s.CreatedAt, Status: s}
	it.line = Line(it)
	return it
}

func loadMoreItem(createdAt time.Time) Item {
	return Item{LoadMore: true, ID: newID(), CreatedAt: createdAt}
}

// MaxItems is how many items a timeline keeps: the oldest go, behind a LOAD
// MORE.
var MaxItems = 1000

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("loadmore-%x", b)
}

// before says whether a comes before b: newer first, a LOAD MORE before a
// status of the same time, the greater id first.
func before(a, b Item) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
	}
	if a.LoadMore != b.LoadMore {
		return a.LoadMore
	}
	return idLess(b.ID, a.ID)
}

// idLess compares the ids of Mastodon: numbers in strings.
func idLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// Timeline is the items of a buffer, in order.
type Timeline struct {
	Items []Item
}

// Find returns the item id (a status, a LOAD MORE), or a status whose
// target is id.
func (t *Timeline) Find(id string) (Item, bool) {
	for _, it := range t.Items {
		if it.ID == id {
			return it, true
		}
	}
	for _, it := range t.Items {
		if it.Status != nil && it.Status.Target().ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// Index is the index of the item id, or -1.
func (t *Timeline) Index(id string) int {
	for i, it := range t.Items {
		if it.ID == id {
			return i
		}
	}
	return -1
}

// Add inserts the statuses at their places, or replaces those it has.
func (t *Timeline) Add(statuses []*api.Status) {
	byID := make(map[string]*api.Status, len(statuses))
	for _, s := range statuses {
		byID[s.ID] = s
	}
	for i, it := range t.Items {
		if s, ok := byID[it.ID]; ok && !it.LoadMore {
			t.Items[i] = statusItem(s)
			delete(byID, it.ID)
		}
	}
	added := false
	for _, s := range statuses {
		if _, ok := byID[s.ID]; ok {
			t.Items = append(t.Items, statusItem(s))
			delete(byID, s.ID)
			added = true
		}
	}
	if added {
		sort.SliceStable(t.Items, func(i, j int) bool { return before(t.Items[i], t.Items[j]) })
	}
	if len(t.Items) > MaxItems {
		t.Items = t.Items[:MaxItems-1]
		if last := t.Items[len(t.Items)-1]; !last.LoadMore {
			t.Items = append(t.Items, loadMoreItem(last.CreatedAt.Add(-time.Nanosecond)))
		}
	}
}

// SetLoading says whether the LOAD MORE id is being fetched.
func (t *Timeline) SetLoading(id string, loading bool) {
	if i := t.Index(id); i >= 0 && t.Items[i].LoadMore {
		t.Items[i].Loading = loading
		t.Items[i].Progress = ""
	}
}

// SetProgress shows how much of the LOAD MORE id came: done of total
// bytes (total < 0: not known).
func (t *Timeline) SetProgress(id string, done, total int64) {
	if i := t.Index(id); i >= 0 && t.Items[i].Loading {
		t.Items[i].Progress = Bar(done, total)
	}
}

// Rerender makes the lines again (the day changed: the times are shown
// otherwise).
func (t *Timeline) Rerender() {
	for i := range t.Items {
		if !t.Items[i].LoadMore {
			t.Items[i].line = Line(t.Items[i])
		}
	}
}

// Update replaces the statuses whose target is s (s itself, or the boosts
// of it) and says whether there was one.
func (t *Timeline) Update(s *api.Status) bool {
	found := false
	for i, it := range t.Items {
		if it.Status == nil {
			continue
		}
		if it.ID == s.ID || it.Status.Target().ID == s.ID {
			t.Items[i].Status = it.Status.WithTarget(s)
			t.Items[i].line = Line(t.Items[i])
			found = true
		}
	}
	return found
}

// AddLoadMore puts a LOAD MORE at the top, unless there is one, and returns
// its id: the statuses fetched next (the latest) go above it.
func (t *Timeline) AddLoadMore() string {
	if len(t.Items) > 0 && t.Items[0].LoadMore {
		return t.Items[0].ID
	}
	createdAt := time.Unix(0, 0)
	if len(t.Items) > 0 {
		createdAt = t.Items[0].CreatedAt
	}
	lm := loadMoreItem(createdAt)
	t.Items = append([]Item{lm}, t.Items...)
	return lm.ID
}

// Delete removes the item id (a status deleted: its boosts too).
func (t *Timeline) Delete(id string) bool {
	n := len(t.Items)
	kept := t.Items[:0]
	for _, it := range t.Items {
		if it.ID == id || (it.Status != nil && it.Status.Reblog != nil && it.Status.Reblog.ID == id) {
			continue
		}
		kept = append(kept, it)
	}
	t.Items = kept
	return len(kept) != n
}

// Around returns the statuses next to the LOAD MORE id: newer (above it)
// and older (below it); nil where there is none.
func (t *Timeline) Around(id string) (newer, older *api.Status, err error) {
	i := t.Index(id)
	if i < 0 || !t.Items[i].LoadMore {
		return nil, nil, fmt.Errorf("LOAD MORE not found")
	}
	if i > 0 {
		newer = t.Items[i-1].Status
	}
	if i+1 < len(t.Items) {
		older = t.Items[i+1].Status
	}
	return newer, older, nil
}

// AddOlder puts a LOAD MORE at the bottom, unless there is one: the
// statuses older than those shown can be fetched.
func (t *Timeline) AddOlder() {
	if len(t.Items) == 0 || t.Items[len(t.Items)-1].LoadMore {
		return
	}
	last := t.Items[len(t.Items)-1]
	t.Items = append(t.Items, loadMoreItem(last.CreatedAt.Add(-time.Nanosecond)))
}

// Latest returns the latest statuses up to n, until the first LOAD MORE
// below them: those shown without a gap.
func (t *Timeline) Latest(n int) []*api.Status {
	var ss []*api.Status
	for i, it := range t.Items {
		if it.LoadMore {
			if i == 0 {
				continue
			}
			break
		}
		if len(ss) == n {
			break
		}
		ss = append(ss, it.Status)
	}
	return ss
}
