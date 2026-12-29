// Package timeline is the content of a timeline buffer: its statuses in
// order, the LOAD MOREs where statuses are missing, and their lines.
package timeline

import (
	"crypto/rand"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/gw31415/mstdn.vim/internal/api"
)

// Item is a line: a status, or a LOAD MORE where the statuses below the
// one above it were not fetched (yet).
type Item struct {
	LoadMore  bool
	Loading   bool   // a LOAD MORE being fetched
	Progress  string // how much of it came (Bar), while it is fetched
	ID        string
	CreatedAt time.Time
	Status    *api.Status // nil for a LOAD MORE
	line      string      // Line(), made once
	// Of a LOAD MORE: the id of the status right above it, else of the
	// one right below it (the latest come above it), else it is the top.
	below, above string
}

func statusKey(s *api.Status) Item {
	return Item{ID: s.ID, CreatedAt: s.CreatedAt}
}

func statusItem(s *api.Status) Item {
	it := statusKey(s)
	it.Status = s
	it.line = Line(it)
	return it
}

// MaxItems is how many statuses a timeline keeps: the oldest go, behind a
// LOAD MORE.
var MaxItems = 1000

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return fmt.Sprintf("loadmore-%x", b)
}

// before says whether the status a comes before b: newer first, the
// greater id first.
func before(a, b Item) bool {
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.After(b.CreatedAt)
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

// Timeline is the items of a buffer, in order (Items). The statuses are in
// the order of their times; a LOAD MORE is not: it stays right below the
// status it was put below (the statuses older than that one are those it
// fetches), whatever comes.
type Timeline struct {
	Items []Item // read-only lines, valid until the next change

	statuses []Item // newest first
	lms      []Item
}

// layout makes Items of the statuses and the LOAD MOREs.
func (t *Timeline) layout() {
	if len(t.lms) == 0 {
		t.Items = append(make([]Item, 0, len(t.statuses)), t.statuses...)
		return
	}
	at := make(map[string][]Item, len(t.lms))
	over := make(map[string][]Item, len(t.lms))
	var top []Item
	for _, lm := range t.lms {
		switch {
		case lm.below != "":
			at[lm.below] = append(at[lm.below], lm)
		case lm.above != "":
			over[lm.above] = append(over[lm.above], lm)
		default:
			top = append(top, lm)
		}
	}
	items := make([]Item, 0, len(t.statuses)+len(t.lms))
	items = append(items, top...)
	for _, s := range t.statuses {
		items = append(items, over[s.ID]...)
		items = append(items, s)
		items = append(items, at[s.ID]...)
	}
	// (None is left: each LOAD MORE is below a status it has, see
	// t.anchor.)
	t.Items = items
}

// anchor keeps the LOAD MOREs right: below a status that is there (that of
// a status gone: the status above it), one at a place, and never two in a
// row (with no status between, one is enough: the one being fetched, else
// the upper one).
func (t *Timeline) anchor(gone map[string][2]string) {
	if len(t.lms) == 0 {
		t.layout()
		return
	}
	// A single gap is common and needs only one lookup.
	var present map[string]bool
	if len(t.lms) > 1 {
		present = make(map[string]bool, len(t.statuses))
		for i := range t.statuses {
			present[t.statuses[i].ID] = true
		}
	}
	has := func(id string) bool {
		if present != nil {
			return present[id]
		}
		for i := range t.statuses {
			if t.statuses[i].ID == id {
				return true
			}
		}
		return false
	}
	for i := range t.lms {
		lm := &t.lms[i]
		if lm.below != "" && !has(lm.below) {
			// (Below the status above the one gone.)
			lm.below = gone[lm.below][0]
		}
		if lm.above != "" && !has(lm.above) {
			// (Above the status below the one gone, else below the one
			// above it.)
			g := gone[lm.above]
			lm.above = g[1]
			if lm.above == "" {
				lm.below = g[0]
			}
		}
	}
	t.layout()
	if len(t.lms) < 2 {
		return
	}
	drop := map[string]bool{}
	var prev *Item // the item kept last
	for i := range t.Items {
		it := &t.Items[i]
		if prev != nil && prev.LoadMore && it.LoadMore {
			if it.Loading && !prev.Loading {
				drop[prev.ID] = true
			} else {
				drop[it.ID] = true
				continue
			}
		}
		prev = it
	}
	if len(drop) > 0 {
		t.lms = slices.DeleteFunc(t.lms, func(lm Item) bool { return drop[lm.ID] })
		t.layout()
	}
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

func (t *Timeline) lm(id string) *Item {
	for i := range t.lms {
		if t.lms[i].ID == id {
			return &t.lms[i]
		}
	}
	return nil
}

// Add inserts the statuses at their places, or replaces those it has.
func (t *Timeline) Add(statuses []*api.Status) {
	byID := make(map[string]*api.Status, len(statuses))
	for _, s := range statuses {
		byID[s.ID] = s
	}
	for i, it := range t.statuses {
		if s, ok := byID[it.ID]; ok {
			t.statuses[i] = statusItem(s)
			delete(byID, it.ID)
		}
	}
	added := false
	for _, s := range statuses {
		if _, ok := byID[s.ID]; ok {
			t.statuses = append(t.statuses, statusItem(s))
			delete(byID, s.ID)
			added = true
		}
	}
	if added {
		sort.SliceStable(t.statuses, func(i, j int) bool { return before(t.statuses[i], t.statuses[j]) })
	}
	gone := map[string][2]string{}
	if len(t.statuses) > MaxItems {
		// The oldest go: a LOAD MORE below the last one fetches them again.
		last := t.statuses[MaxItems-1].ID
		for _, s := range t.statuses[MaxItems:] {
			gone[s.ID] = [2]string{last, ""}
		}
		clear(t.statuses[MaxItems:])
		t.statuses = t.statuses[:MaxItems]
		// A gap below a trimmed status will move to the new end. Move
		// it first so addBelow can reuse it (including its loading state).
		for i := range t.lms {
			lm := &t.lms[i]
			if _, trimmed := gone[lm.below]; lm.below != "" && trimmed && last != "" {
				lm.below = last
			}
		}
		t.addBelow(last)
	}
	t.anchor(gone)
}

// addBelow puts a LOAD MORE below the status id, unless there is one.
func (t *Timeline) addBelow(id string) string {
	for _, lm := range t.lms {
		if lm.below == id {
			return lm.ID
		}
	}
	lm := Item{LoadMore: true, ID: newID(), below: id}
	t.lms = append(t.lms, lm)
	return lm.ID
}

// AddLoadMore puts a LOAD MORE at the top, unless there is one, and returns
// its id: it fetches the latest statuses, which come above it (and so do
// those of the stream meanwhile).
func (t *Timeline) AddLoadMore() string {
	if len(t.Items) > 0 && t.Items[0].LoadMore {
		return t.Items[0].ID
	}
	lm := Item{LoadMore: true, ID: newID()}
	if len(t.statuses) > 0 {
		lm.above = t.statuses[0].ID
	}
	t.lms = append(t.lms, lm)
	t.anchor(nil)
	return lm.ID
}

// AddOlder puts a LOAD MORE at the bottom, unless there is one: it fetches
// the statuses older than those shown.
func (t *Timeline) AddOlder() {
	if len(t.statuses) == 0 {
		return
	}
	t.addBelow(t.statuses[len(t.statuses)-1].ID)
	t.anchor(nil)
}

// Fill puts the statuses fetched for the LOAD MORE id (those older than
// the status above it), and moves it below them; it goes once they reach
// the status below it, or none came (there are no more).
func (t *Timeline) Fill(id string, statuses []*api.Status) {
	lm := t.lm(id)
	if lm == nil {
		t.Add(statuses)
		return
	}
	i := t.Index(id)
	var older *Item
	if i >= 0 && i+1 < len(t.Items) && !t.Items[i+1].LoadMore {
		o := t.Items[i+1]
		older = &o
	}
	t.Add(statuses)
	if len(statuses) == 0 {
		t.Delete(id)
		return
	}
	oldest := statusKey(statuses[0])
	for _, s := range statuses[1:] {
		if it := statusKey(s); before(oldest, it) {
			oldest = it
		}
	}
	if older != nil && !before(oldest, *older) {
		// (They reached it.)
		t.Delete(id)
		return
	}
	if lm = t.lm(id); lm != nil {
		lm.below, lm.above = oldest.ID, ""
	}
	t.anchor(nil)
}

func (t *Timeline) setLM(id string, fn func(*Item)) {
	if lm := t.lm(id); lm != nil {
		was := *lm
		fn(lm)
		if was.Loading == lm.Loading && was.Progress == lm.Progress {
			return
		}
		// Neither the anchor nor the order changed. Only this LOAD MORE
		// needs the updated loading state.
		for i := range t.Items {
			if t.Items[i].LoadMore && t.Items[i].ID == id {
				t.Items[i] = *lm
				break
			}
		}
	}
}

// SetLoading says whether the LOAD MORE id is being fetched.
func (t *Timeline) SetLoading(id string, loading bool) {
	t.setLM(id, func(lm *Item) { lm.Loading, lm.Progress = loading, "" })
}

// SetProgress shows how much of the LOAD MORE id came: done of total
// bytes (total < 0: not known).
func (t *Timeline) SetProgress(id string, done, total int64) {
	t.setLM(id, func(lm *Item) {
		if lm.Loading {
			lm.Progress = Bar(done, total)
		}
	})
}

// Rerender makes the lines again (the day changed: the times are shown
// otherwise).
func (t *Timeline) Rerender() {
	for i := range t.statuses {
		t.statuses[i].line = Line(t.statuses[i])
	}
	t.layout()
}

// Update replaces the statuses whose target is s (s itself, or the boosts
// of it) and says whether there was one.
func (t *Timeline) Update(s *api.Status) bool {
	found := false
	for i, it := range t.statuses {
		if it.ID == s.ID || it.Status.Target().ID == s.ID {
			t.statuses[i].Status = it.Status.WithTarget(s)
			t.statuses[i].line = Line(t.statuses[i])
			found = true
		}
	}
	if found {
		t.layout()
	}
	return found
}

// Delete removes the item id: a LOAD MORE, or a status deleted (its
// boosts too).
func (t *Timeline) Delete(id string) bool {
	if t.lm(id) != nil {
		t.lms = slices.DeleteFunc(t.lms, func(lm Item) bool { return lm.ID == id })
		t.anchor(nil)
		return true
	}
	// (Of each status gone: the status kept above it, and below it.)
	gone := map[string][2]string{}
	up := ""
	var down []string
	kept := t.statuses[:0]
	for _, it := range t.statuses {
		if it.ID == id || (it.Status.Reblog != nil && it.Status.Reblog.ID == id) {
			gone[it.ID] = [2]string{up, ""}
			down = append(down, it.ID)
			continue
		}
		for _, g := range down {
			gone[g] = [2]string{gone[g][0], it.ID}
		}
		down = down[:0]
		kept = append(kept, it)
		up = it.ID
	}
	clear(t.statuses[len(kept):])
	t.statuses = kept
	if len(gone) == 0 {
		return false
	}
	t.anchor(gone)
	return true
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
