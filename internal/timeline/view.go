package timeline

import "slices"

// Op is a change of the lines of a buffer, which mstdn#internal#apply()
// makes:
//
//	{op: "reset", lines, ids}         all the lines
//	{op: "delete", lnum, count}       delete count lines from lnum
//	{op: "insert", lnum, lines, ids}  append lines below lnum (0: at the top)
//	{op: "set", lnum, lines, ids}     set the lines from lnum
//
// Each op is in the line numbers the ops before it left. ids are those of
// the items of the lines, which the buffer keeps too (b:mstdn_ids): the
// editor asks for a status by its id, not its line, which the plugin may
// have changed meanwhile.
type Op struct {
	Op    string   `json:"op"`
	Lnum  int      `json:"lnum"`
	Count int      `json:"count,omitempty"`
	Lines []string `json:"lines"`
	IDs   []string `json:"ids"`
}

// View is what the buffer shows: the ids and the lines of its items, as the
// last ops left them. Only what changed since is sent to the editor.
type View struct {
	ids    []string
	lines  []string
	unique bool // diff verified both ID lists on the last layout change
	shown  bool
}

// A progress tick or a status edit often changes only the text. After
// diff has checked ID uniqueness, equal IDs need no new lookup tables.
func (v *View) sameIDs(items []Item) bool {
	if !v.shown || !v.unique || len(v.ids) != len(items) {
		return false
	}
	for i := range items {
		if items[i].ID != v.ids[i] {
			return false
		}
	}
	return true
}

func itemLine(items []Item, i int) string {
	if items[i].LoadMore {
		return loadMoreLine(items[i], i == len(items)-1)
	}
	return items[i].line
}

func (v *View) syncLines(items []Item) []Op {
	var ops []Op
	for i := range items {
		line := itemLine(items, i)
		if v.lines[i] == line {
			continue
		}
		if len(ops) == 0 {
			// An earlier reset can still be using the old slice.
			v.lines = slices.Clone(v.lines)
		}
		v.lines[i] = line
		if n := len(ops); n == 0 || ops[n-1].Lnum+len(ops[n-1].Lines) != i+1 {
			ops = append(ops, Op{Op: "set", Lnum: i + 1})
		}
		op := &ops[len(ops)-1]
		op.Lines = append(op.Lines, line)
		op.IDs = append(op.IDs, v.ids[i])
	}
	return ops
}

// Sync returns the ops that make the buffer show t, and remembers it.
func (v *View) Sync(t *Timeline) []Op {
	if v.sameIDs(t.Items) {
		return v.syncLines(t.Items)
	}
	ids := make([]string, len(t.Items))
	lines := make([]string, len(t.Items))
	for i := range t.Items {
		ids[i], lines[i] = t.Items[i].ID, itemLine(t.Items, i)
	}
	ops, ok := diff(v.ids, v.lines, ids, lines)
	v.unique = ok
	if !v.shown || !ok {
		ops = []Op{{Op: "reset", Lines: lines, IDs: ids}}
	}
	v.ids, v.lines, v.shown = ids, lines, true
	return ops
}

// Reset makes the next Sync send all the lines (the buffer was reloaded).
func (v *View) Reset() { v.shown = false }

// diff compares two lists of ids: the items keep their order mostly (some
// come, some go); one that moved (a LOAD MORE) goes and comes again. It
// says false when it cannot tell (an id twice).
func diff(oldIDs, oldLines, newIDs, newLines []string) ([]Op, bool) {
	inOld := make(map[string]bool, len(oldIDs))
	for _, id := range oldIDs {
		inOld[id] = true
	}
	inNew := make(map[string]bool, len(newIDs))
	for _, id := range newIDs {
		inNew[id] = true
	}
	if len(inOld) != len(oldIDs) || len(inNew) != len(newIDs) {
		return nil, false
	}
	moved := map[string]bool{}
	var ops []Op
	push := func(op Op) {
		if n := len(ops); n > 0 {
			last := &ops[n-1]
			switch {
			case op.Op == "set" && last.Op == "set" && last.Lnum+len(last.Lines) == op.Lnum,
				op.Op == "insert" && last.Op == "insert" && last.Lnum+len(last.Lines) == op.Lnum:
				last.Lines = append(last.Lines, op.Lines...)
				last.IDs = append(last.IDs, op.IDs...)
				return
			case op.Op == "delete" && last.Op == "delete" && last.Lnum == op.Lnum:
				last.Count += op.Count
				return
			}
		}
		ops = append(ops, op)
	}
	i, j, line := 0, 0, 0 // line: the lines done, in the new numbering
	for i < len(oldIDs) || j < len(newIDs) {
		switch {
		case i < len(oldIDs) && !inNew[oldIDs[i]]:
			push(Op{Op: "delete", Lnum: line + 1, Count: 1, Lines: []string{}, IDs: []string{}})
			i++
		case j < len(newIDs) && (!inOld[newIDs[j]] || moved[newIDs[j]]):
			push(Op{Op: "insert", Lnum: line, Lines: []string{newLines[j]}, IDs: []string{newIDs[j]}})
			line++
			j++
		case i < len(oldIDs) && j < len(newIDs) && oldIDs[i] == newIDs[j]:
			if oldLines[i] != newLines[j] {
				push(Op{Op: "set", Lnum: line + 1, Lines: []string{newLines[j]}, IDs: []string{newIDs[j]}})
			}
			line++
			i++
			j++
		case i < len(oldIDs):
			// (It is further down now: it goes, and comes there.)
			moved[oldIDs[i]] = true
			push(Op{Op: "delete", Lnum: line + 1, Count: 1, Lines: []string{}, IDs: []string{}})
			i++
		default:
			return nil, false
		}
	}
	return ops, true
}
