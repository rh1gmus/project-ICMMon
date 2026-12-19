// Package diff compares two texts line by line and groups the changes into
// hunks with a few lines of context, like `diff -u`.
package diff

import "strings"

// OpKind says what happened to a line.
type OpKind int

const (
	Equal OpKind = iota
	Delete
	Insert
)

// Line is one line of a diff. OldNum and NewNum are 1-based line numbers in
// the old and new text; the side a line is missing from has 0.
type Line struct {
	Kind   OpKind
	Text   string
	OldNum int
	NewNum int
}

// Hunk is a run of changes with context around it.
type Hunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Lines              []Line
}

// Result is a whole comparison.
type Result struct {
	Hunks   []Hunk
	Added   int
	Removed int
	// Approx is true when the texts differ so much that the line matcher gave
	// up and reported the old text as removed and the new text as added.
	Approx bool
}

// Changed reports whether anything differs.
func (r Result) Changed() bool { return r.Added > 0 || r.Removed > 0 }

// MaxEdits caps the work the matcher does. Past it, the change is reported
// as "everything replaced", which is still correct, only less precise.
const MaxEdits = 2000

// SplitLines splits text into lines without their line endings. A final line
// ending does not make an extra empty line.
func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// Compare diffs old against new and groups the result into hunks with
// context lines on each side.
func Compare(old, new string, context int) Result {
	ops, approx := Lines(SplitLines(old), SplitLines(new))
	res := Result{Approx: approx}
	for _, op := range ops {
		switch op.Kind {
		case Insert:
			res.Added++
		case Delete:
			res.Removed++
		}
	}
	res.Hunks = group(ops, context)
	return res
}

// Count returns how many lines were added and removed, without building hunks.
func Count(old, new string) (added, removed int) {
	ops, _ := Lines(SplitLines(old), SplitLines(new))
	for _, op := range ops {
		switch op.Kind {
		case Insert:
			added++
		case Delete:
			removed++
		}
	}
	return added, removed
}

// Lines returns the edit script that turns a into b: every line of both,
// marked Equal, Delete or Insert, in order. It uses Myers' algorithm after
// trimming the common start and end.
func Lines(a, b []string) (ops []Line, approx bool) {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	for i := 0; i < pre; i++ {
		ops = append(ops, Line{Kind: Equal, Text: a[i], OldNum: i + 1, NewNum: i + 1})
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	mid, ok := myers(ma, mb)
	if !ok {
		approx = true
		mid = nil
		for _, s := range ma {
			mid = append(mid, Line{Kind: Delete, Text: s})
		}
		for _, s := range mb {
			mid = append(mid, Line{Kind: Insert, Text: s})
		}
	}
	oi, ni := pre, pre
	for _, l := range mid {
		switch l.Kind {
		case Equal:
			oi++
			ni++
			l.OldNum, l.NewNum = oi, ni
		case Delete:
			oi++
			l.OldNum = oi
		case Insert:
			ni++
			l.NewNum = ni
		}
		ops = append(ops, l)
	}
	for i := 0; i < suf; i++ {
		oi++
		ni++
		ops = append(ops, Line{Kind: Equal, Text: a[oi-1], OldNum: oi, NewNum: ni})
	}
	return ops, approx
}

// myers finds a shortest edit script. It returns false if more than MaxEdits
// edits would be needed.
func myers(a, b []string) ([]Line, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, true
	}
	max := n + m
	if max > MaxEdits {
		max = MaxEdits
	}
	off := max + 1
	v := make([]int, 2*max+3)
	var trace [][]int
	found := -1
	for d := 0; d <= max && found < 0; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
	}
	if found < 0 {
		return nil, false
	}
	// Walk back through the saved states to recover the path.
	var rev []Line
	x, y := n, m
	for d := found; d > 0; d-- {
		pv := trace[d]
		k := x - y
		var pk int
		if k == -d || (k != d && pv[off+k-1] < pv[off+k+1]) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := pv[off+pk]
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, Line{Kind: Equal, Text: a[x]})
		}
		if x == px {
			y--
			rev = append(rev, Line{Kind: Insert, Text: b[y]})
		} else {
			x--
			rev = append(rev, Line{Kind: Delete, Text: a[x]})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, Line{Kind: Equal, Text: a[x]})
	}
	out := make([]Line, len(rev))
	for i := range rev {
		out[i] = rev[len(rev)-1-i]
	}
	return out, true
}

// group turns an edit script into hunks, keeping context lines of equal text
// around each change and merging changes that are close together.
func group(ops []Line, context int) []Hunk {
	if context < 0 {
		context = 0
	}
	var hunks []Hunk
	i := 0
	for i < len(ops) {
		// Find the next change.
		for i < len(ops) && ops[i].Kind == Equal {
			i++
		}
		if i >= len(ops) {
			break
		}
		start := i - context
		if start < 0 {
			start = 0
		}
		// Extend while changes are within 2*context equal lines of each other.
		end := i
		for end < len(ops) {
			if ops[end].Kind != Equal {
				end++
				continue
			}
			run := end
			for run < len(ops) && ops[run].Kind == Equal {
				run++
			}
			if run >= len(ops) || run-end > 2*context {
				break
			}
			end = run
		}
		stop := end + context
		if stop > len(ops) {
			stop = len(ops)
		}
		h := Hunk{Lines: append([]Line(nil), ops[start:stop]...)}
		for _, l := range h.Lines {
			if l.Kind != Insert {
				if h.OldStart == 0 {
					h.OldStart = l.OldNum
				}
				h.OldLines++
			}
			if l.Kind != Delete {
				if h.NewStart == 0 {
					h.NewStart = l.NewNum
				}
				h.NewLines++
			}
		}
		hunks = append(hunks, h)
		i = stop
	}
	return hunks
}
