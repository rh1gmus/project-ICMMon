package diff

import (
	"fmt"
	"strings"
	"testing"
)

// apply rebuilds both texts from an edit script.
func apply(ops []Line) (old, new []string) {
	for _, l := range ops {
		if l.Kind != Insert {
			old = append(old, l.Text)
		}
		if l.Kind != Delete {
			new = append(new, l.Text)
		}
	}
	return
}

func TestLinesRebuildsBothSides(t *testing.T) {
	cases := [][2]string{
		{"", ""},
		{"", "a\nb\n"},
		{"a\nb\n", ""},
		{"a\nb\nc\n", "a\nc\n"},
		{"a\nb\nc\n", "a\nB\nc\nd\n"},
		{"x\ny\nz\n", "z\ny\nx\n"},
		{"same\n", "same\n"},
		{"a\r\nb\r\n", "a\nb\n"},
	}
	for _, c := range cases {
		a, b := SplitLines(c[0]), SplitLines(c[1])
		ops, approx := Lines(a, b)
		if approx {
			t.Fatalf("%q: approx", c)
		}
		gotA, gotB := apply(ops)
		if strings.Join(gotA, "|") != strings.Join(a, "|") || strings.Join(gotB, "|") != strings.Join(b, "|") {
			t.Fatalf("%q: rebuilt %q / %q", c, gotA, gotB)
		}
	}
}

func TestCompareCountsAndHunks(t *testing.T) {
	var old, new strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&old, "line %d\n", i)
		switch i {
		case 5:
			fmt.Fprintf(&new, "line 5 changed\n")
		case 25:
			// removed
		default:
			fmt.Fprintf(&new, "line %d\n", i)
		}
	}
	new.WriteString("line 31\n")
	r := Compare(old.String(), new.String(), 3)
	if r.Added != 2 || r.Removed != 2 {
		t.Fatalf("added %d removed %d", r.Added, r.Removed)
	}
	if len(r.Hunks) != 2 {
		t.Fatalf("%d hunks, want 2", len(r.Hunks))
	}
	h := r.Hunks[0]
	if h.OldStart != 2 || h.NewStart != 2 || h.OldLines != 7 || h.NewLines != 7 {
		t.Fatalf("first hunk header %+v", h)
	}
	a, rm := Count(old.String(), new.String())
	if a != 2 || rm != 2 {
		t.Fatalf("Count = %d %d", a, rm)
	}
	if !r.Changed() || Compare("x\n", "x\n", 3).Changed() {
		t.Fatal("Changed is wrong")
	}
}

func TestCloseChangesMerge(t *testing.T) {
	r := Compare("a\nb\nc\nd\ne\n", "A\nb\nc\nd\nE\n", 3)
	if len(r.Hunks) != 1 {
		t.Fatalf("%d hunks, want one merged hunk", len(r.Hunks))
	}
}

func TestHugeChangeFallsBack(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < MaxEdits; i++ {
		fmt.Fprintf(&a, "a%d\n", i)
		fmt.Fprintf(&b, "b%d\n", i)
	}
	r := Compare(a.String(), b.String(), 3)
	if !r.Approx || r.Added != MaxEdits || r.Removed != MaxEdits {
		t.Fatalf("approx %v added %d removed %d", r.Approx, r.Added, r.Removed)
	}
}
