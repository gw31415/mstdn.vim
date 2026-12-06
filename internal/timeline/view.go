package timeline

// Op is a change of the lines of a buffer, which mstdn#internal#apply()
// makes:
//
//	{op: "reset", lines}         all the lines
//	{op: "delete", lnum, count}  delete count lines from lnum
//	{op: "insert", lnum, lines}  append lines below lnum (0: at the top)
//	{op: "set", lnum, lines}     set the lines from lnum
//
// Each op is in the line numbers the ops before it left.
type Op struct {
	Op    string   `json:"op"`
	Lnum  int      `json:"lnum"`
	Count int      `json:"count,omitempty"`
	Lines []string `json:"lines,omitempty"`
}

// View is what the buffer shows: the ids and the lines of its items, as the
// last ops left them. Only what changed since is sent to the editor.
type View struct {
	ids   []string
	lines []string
	shown bool
}

// Sync returns the ops that make the buffer show t, and remembers it.
func (v *View) Sync(t *Timeline) []Op {
	ids := make([]string, len(t.Items))
	lines := make([]string, len(t.Items))
	for i, it := range t.Items {
		ids[i], lines[i] = it.ID, Line(it)
	}
	ops, ok := diff(v.ids, v.lines, ids, lines)
	if !v.shown || !ok {
		ops = []Op{{Op: "reset", Lines: lines}}
	}
	v.ids, v.lines, v.shown = ids, lines, true
	return ops
}

// Reset makes the next Sync send all the lines (the buffer was reloaded).
func (v *View) Reset() { v.shown = false }

// diff compares two lists of ids in the same order (the items keep their
// order: some come, some go), and says false when they are not.
func diff(oldIDs, oldLines, newIDs, newLines []string) ([]Op, bool) {
	inOld := make(map[string]bool, len(oldIDs))
	for _, id := range oldIDs {
		inOld[id] = true
	}
	inNew := make(map[string]bool, len(newIDs))
	for _, id := range newIDs {
		inNew[id] = true
	}
	var ops []Op
	push := func(op Op) {
		if n := len(ops); n > 0 {
			last := &ops[n-1]
			switch {
			case op.Op == "set" && last.Op == "set" && last.Lnum+len(last.Lines) == op.Lnum,
				op.Op == "insert" && last.Op == "insert" && last.Lnum+len(last.Lines) == op.Lnum:
				last.Lines = append(last.Lines, op.Lines...)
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
			push(Op{Op: "delete", Lnum: line + 1, Count: 1})
			i++
		case j < len(newIDs) && !inOld[newIDs[j]]:
			push(Op{Op: "insert", Lnum: line, Lines: []string{newLines[j]}})
			line++
			j++
		case i < len(oldIDs) && j < len(newIDs) && oldIDs[i] == newIDs[j]:
			if oldLines[i] != newLines[j] {
				push(Op{Op: "set", Lnum: line + 1, Lines: []string{newLines[j]}})
			}
			line++
			i++
			j++
		default:
			return nil, false
		}
	}
	return ops, true
}
