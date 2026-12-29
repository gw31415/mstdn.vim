package timeline

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/gw31415/mstdn.vim/internal/api"
)

func st(id int, content string) *api.Status {
	s, err := api.ParseStatus(map[string]any{
		"id":         fmt.Sprint(id),
		"created_at": time.Date(2026, 1, 1, 0, id, 0, 0, time.UTC).Format(time.RFC3339),
		"content":    "<p>" + content + "</p>",
		"account":    map[string]any{"username": "alice", "acct": "alice"},
	})
	if err != nil {
		panic(err)
	}
	return s
}

func ids(t *Timeline) string {
	var s []string
	for _, it := range t.Items {
		if it.LoadMore {
			s = append(s, "LM")
		} else {
			s = append(s, it.ID)
		}
	}
	return strings.Join(s, " ")
}

func sts(ids ...int) []*api.Status {
	var ss []*api.Status
	for _, id := range ids {
		ss = append(ss, st(id, fmt.Sprint("s", id)))
	}
	return ss
}

func TestTimeline(t *testing.T) {
	var tl Timeline
	// The first page: LOAD MORE goes below it (the older ones).
	lm := tl.AddLoadMore()
	tl.Fill(lm, []*api.Status{st(1, "a"), st(3, "c"), st(2, "b")})
	if got := ids(&tl); got != "3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	if n, o, _ := tl.Around(lm); n.ID != "1" || o != nil {
		t.Fatalf("Around: %v %v", n, o)
	}
	// Reconnected: the latest page does not reach 3: a gap.
	lm2 := tl.AddLoadMore()
	if got := ids(&tl); got != "LM 3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	tl.Fill(lm2, []*api.Status{st(7, "g"), st(6, "f")})
	if got := ids(&tl); got != "7 6 LM 3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	// The gap filled up to 3 (replaced): it goes.
	tl.Fill(lm2, []*api.Status{st(5, "e"), st(4, "d"), st(3, "C")})
	if got := ids(&tl); got != "7 6 5 4 3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	if tl.Items[4].Status.Content != "<p>C</p>" {
		t.Errorf("not replaced: %v", tl.Items[4].Status.Content)
	}
	if tl.Update(st(9, "x")) {
		t.Fatal("Update inserted")
	}
	// No more older ones: it goes.
	tl.Fill(lm, nil)
	if got := ids(&tl); got != "7 6 5 4 3 2 1" {
		t.Fatalf("%q", got)
	}
}

// A LOAD MORE stays where it is put, whatever comes and goes around it.
func TestLoadMoreStays(t *testing.T) {
	var tl Timeline
	// From the cache: the older ones below.
	tl.Add(sts(10, 9, 8))
	tl.AddOlder()
	top := tl.AddLoadMore()
	if got := ids(&tl); got != "LM 10 9 8 LM" {
		t.Fatalf("%q", got)
	}
	// A status of the stream while the latest come: above it.
	tl.Add(sts(20))
	if got := ids(&tl); got != "20 LM 10 9 8 LM" {
		t.Fatalf("%q", got)
	}
	tl.Fill(top, sts(20, 19, 18))
	if got := ids(&tl); got != "20 19 18 LM 10 9 8 LM" {
		t.Fatalf("%q", got)
	}
	// The older ones, at the bottom: LOAD MORE stays the last.
	_, _, _ = tl.Around(tl.Items[len(tl.Items)-1].ID)
	bottom := tl.Items[len(tl.Items)-1].ID
	tl.Fill(bottom, sts(7, 6))
	if got := ids(&tl); got != "20 19 18 LM 10 9 8 7 6 LM" {
		t.Fatalf("%q", got)
	}
	// The status above a LOAD MORE deleted: it goes below the one above.
	tl.Delete("18")
	if got := ids(&tl); got != "20 19 LM 10 9 8 7 6 LM" {
		t.Fatalf("%q", got)
	}
	tl.Delete("6")
	if got := ids(&tl); got != "20 19 LM 10 9 8 7 LM" {
		t.Fatalf("%q", got)
	}
	// All the statuses between two LOAD MOREs deleted: one is left.
	for _, id := range []string{"10", "9", "8", "7"} {
		tl.Delete(id)
	}
	if got := ids(&tl); got != "20 19 LM" {
		t.Fatalf("%q", got)
	}
	// Too many: the oldest go, behind a LOAD MORE.
	MaxItems = 3
	defer func() { MaxItems = 1000 }()
	tl.Add(sts(21, 22))
	if got := ids(&tl); got != "22 21 20 LM" {
		t.Fatalf("%q", got)
	}
}

func TestBoost(t *testing.T) {
	orig := st(1, "orig")
	boost, _ := api.ParseStatus(map[string]any{
		"id": "10", "created_at": time.Date(2026, 1, 1, 0, 10, 0, 0, time.UTC).Format(time.RFC3339),
		"account": map[string]any{"username": "bob"}, "reblog": orig.Raw,
	})
	var tl Timeline
	tl.Add([]*api.Status{boost})
	fav := st(1, "orig")
	fav.Favourited = true
	if !tl.Update(fav) || !tl.Items[0].Status.Target().Favourited || Marks(tl.Items[0]) != "fav" {
		t.Fatal("the boost was not updated")
	}
	if l := Line(tl.Items[0]); !strings.Contains(l, "@alice") || !strings.HasSuffix(l, "↻@bob orig") {
		t.Errorf("%q", l)
	}
	tl.Delete("1")
	if len(tl.Items) != 0 {
		t.Error("the boost of a status deleted stays")
	}
}

func TestLine(t *testing.T) {
	Clock = func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local) }
	defer func() { Clock = time.Now }()
	s := st(1, `Hello <span class="h-card"><a href="x" class="mention">@<span>bob</span></a></span><br>world <a href="https://a.example/x"><span class="invisible">https://</span><span class="ellipsis">a.example/very/lo</span><span class="invisible">ng</span></a> &amp;`)
	s.InReplyToID = "9"
	s.Media = []api.Media{{Type: "image"}, {Type: "image"}}
	s.CreatedAt = time.Date(2026, 1, 1, 9, 5, 0, 0, time.Local)
	got := Line(Item{ID: s.ID, Status: s})
	want := "      09:05 @alice          ↳ [2 img] Hello @bob world a.example/very/lo… &"
	if got != want {
		t.Errorf("\n%q\n%q", got, want)
	}
	s.SpoilerText = "spoiler"
	s.CreatedAt = time.Date(2025, 12, 31, 9, 5, 0, 0, time.Local)
	if got := Line(Item{ID: s.ID, Status: s}); got != "12/31 09:05 @alice          ↳ [2 img] CW: spoiler" {
		t.Errorf("%q", got)
	}
}

// apply makes the ops on lines, as mstdn#internal#apply() does.
func apply(lines []string, ops []Op) []string {
	for _, op := range ops {
		switch op.Op {
		case "reset":
			lines = append([]string(nil), op.Lines...)
		case "delete":
			lines = append(lines[:op.Lnum-1:op.Lnum-1], lines[op.Lnum-1+op.Count:]...)
		case "insert":
			lines = append(lines[:op.Lnum:op.Lnum], append(append([]string(nil), op.Lines...), lines[op.Lnum:]...)...)
		case "set":
			copy(lines[op.Lnum-1:], op.Lines)
		}
	}
	return lines
}

func TestViewSync(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var tl Timeline
	var v View
	var buf []string
	next := 1
	MaxItems = 60 // (the oldest go too)
	defer func() { MaxItems = 1000 }()
	for round := 0; round < 2000; round++ {
		switch r.Intn(7) {
		case 0, 1:
			var add []*api.Status
			for range r.Intn(4) + 1 {
				add = append(add, st(next, fmt.Sprint("s", next)))
				next++
			}
			tl.Add(add)
		case 2:
			if len(tl.Items) > 0 {
				tl.Delete(tl.Items[r.Intn(len(tl.Items))].ID)
			}
		case 3:
			if len(tl.Items) > 0 && !tl.Items[0].LoadMore {
				u := st(0, "edited")
				it := tl.Items[r.Intn(len(tl.Items))]
				if it.Status != nil {
					*u = *it.Status
					u.Content = "<p>edited " + fmt.Sprint(round) + "</p>"
					tl.Update(u)
				}
			}
		case 4:
			tl.AddLoadMore()
		case 5:
			tl.AddOlder()
		case 6:
			for _, it := range tl.Items {
				if it.LoadMore {
					var add []*api.Status
					for range r.Intn(3) {
						add = append(add, st(r.Intn(next+1), "f"))
					}
					tl.Fill(it.ID, add)
					break
				}
			}
		}
		for i := 1; i < len(tl.Items); i++ {
			if tl.Items[i-1].LoadMore && tl.Items[i].LoadMore {
				t.Fatalf("round %d: two LOAD MOREs: %s", round, ids(&tl))
			}
		}
		ops := v.Sync(&tl)
		if round > 0 && len(ops) == 1 && ops[0].Op == "reset" {
			t.Fatalf("round %d: reset", round)
		}
		buf = apply(buf, ops)
		want := make([]string, len(tl.Items))
		for i, it := range tl.Items {
			want[i] = Line(it)
			if it.LoadMore {
				want[i] = loadMoreLine(it, i == len(tl.Items)-1)
			}
		}
		if strings.Join(buf, "\n") != strings.Join(want, "\n") {
			t.Fatalf("round %d: ops %v\n%q\n%q", round, ops, buf, want)
		}
	}
}

func TestDetailHidden(t *testing.T) {
	s := st(1, `<p>secret <a href="https://a.example/x">x</a></p>`)
	s.SpoilerText = "spoiler"
	s.Sensitive = true
	s.Media = []api.Media{{Type: "image"}}
	hidden := strings.Join(Detail(s, false, false), "\n")
	if strings.Contains(hidden, "secret") || strings.Contains(hidden, "a.example") || !strings.Contains(hidden, "(sensitive)") {
		t.Errorf("hidden:\n%s", hidden)
	}
	shown := strings.Join(Detail(s, true, true), "\n")
	if !strings.Contains(shown, "secret") || !strings.Contains(shown, "→ https://a.example/x") || strings.Contains(shown, "sensitive") {
		t.Errorf("shown:\n%s", shown)
	}
}

func TestBar(t *testing.T) {
	for _, c := range []struct {
		done, total int64
		want        string
	}{
		{1536, 4096, "▰▰▰▱▱▱▱▱▱▱ 37% 2 KB/4 KB"},
		{300, -1, "300 B"},
		{3 << 20, 3 << 20, "▰▰▰▰▰▰▰▰▰▰ 100% 3.0 MB/3.0 MB"},
	} {
		if got := Bar(c.done, c.total); got != c.want {
			t.Errorf("Bar(%d, %d) = %q", c.done, c.total, got)
		}
	}
	var tl Timeline
	lm := tl.AddLoadMore()
	tl.SetLoading(lm, true)
	tl.SetProgress(lm, 1536, 4096)
	if l := loadMoreLine(tl.Items[0], true); l != "            ⋯ loading ▰▰▰▱▱▱▱▱▱▱ 37% 2 KB/4 KB ⋯" {
		t.Error(l)
	}
	tl.SetLoading(lm, false)
	if tl.Items[0].Progress != "" {
		t.Error("progress kept")
	}
}

func TestSyncOnlyChangedLines(t *testing.T) {
	var tl Timeline
	var v View
	tl.Add(sts(4, 3, 2, 1))
	first := v.Sync(&tl)
	before := strings.Join(first[0].Lines, "\n")
	for _, id := range []int{4, 3, 1} {
		tl.Update(st(id, "edited"))
	}
	changes := v.Sync(&tl)
	if len(changes) != 2 || changes[0].Op != "set" || changes[0].Lnum != 1 || strings.Join(changes[0].IDs, ",") != "4,3" || changes[1].Lnum != 4 {
		t.Fatalf("changes: %#v", changes)
	}
	if got := v.Sync(&tl); got != nil {
		t.Fatalf("unchanged: %v", got)
	}
	if strings.Join(first[0].Lines, "\n") != before {
		t.Fatal("later changes overwrote the reset")
	}
	v.Reset()
	if got := v.Sync(&tl); len(got) != 1 || got[0].Op != "reset" {
		t.Fatalf("reload: %v", got)
	}
	// Even a repeated list of duplicate IDs must reset.
	dup := Timeline{Items: []Item{tl.Items[0], tl.Items[0]}}
	for range 2 {
		if got := v.Sync(&dup); len(got) != 1 || got[0].Op != "reset" {
			t.Fatalf("duplicate: %v", got)
		}
	}
}

func TestTrimKeepsLoadingGap(t *testing.T) {
	old := MaxItems
	MaxItems = 3
	defer func() { MaxItems = old }()
	var tl Timeline
	tl.Add(sts(3, 2, 1))
	tl.AddOlder()
	id := tl.Items[3].ID
	tl.SetLoading(id, true)
	tl.SetProgress(id, 5, 10)
	tl.Add(sts(4))
	if ids(&tl) != "4 3 2 LM" || tl.Items[3].ID != id || !tl.Items[3].Loading || tl.Items[3].Progress != Bar(5, 10) {
		t.Fatalf("trim: %v", tl.Items)
	}
	tl.SetLoading(id, false)
	if tl.Items[3].Loading || tl.Items[3].Progress != "" {
		t.Fatal("stale loading state")
	}
}
