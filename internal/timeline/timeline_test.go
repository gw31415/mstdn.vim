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

func TestTimeline(t *testing.T) {
	var tl Timeline
	lm := tl.AddLoadMore()
	tl.Add([]*api.Status{st(1, "a"), st(3, "c"), st(2, "b")})
	if got := ids(&tl); got != "3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	if n, o, _ := tl.Around(lm); n.ID != "1" || o != nil {
		t.Fatalf("Around: %v %v", n, o)
	}
	lm2 := tl.AddLoadMore()
	tl.Add([]*api.Status{st(5, "e"), st(4, "d"), st(3, "C")})
	if got := ids(&tl); got != "5 4 LM 3 2 1 LM" {
		t.Fatalf("%q", got)
	}
	if tl.Items[3].Status.Content != "<p>C</p>" {
		t.Errorf("not replaced: %v", tl.Items[3].Status.Content)
	}
	if tl.Update(st(9, "x")) {
		t.Fatal("Update inserted")
	}
	tl.Delete(lm2)
	if got := ids(&tl); got != "5 4 3 2 1 LM" {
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
	for round := 0; round < 300; round++ {
		switch r.Intn(5) {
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
