package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

type ws struct {
	t    *testing.T
	root string
}

func (w ws) put(rel, body string, at time.Time) {
	p := filepath.Join(w.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		w.t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		w.t.Fatal(err)
	}
}

func (w ws) files(rels ...string) []File {
	var out []File
	for _, r := range rels {
		p := filepath.Join(w.root, filepath.FromSlash(r))
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		out = append(out, File{Rel: r, Path: p, ModTime: st.ModTime(), Size: st.Size()})
	}
	return out
}

func TestTracksWritesCreatesAndDeletes(t *testing.T) {
	w := ws{t, t.TempDir()}
	w.put("a.md", "one\ntwo\n", t0.Add(-time.Hour))
	w.put("b.md", "keep\n", t0.Add(-time.Hour))
	s := New(t0, w.files("a.md", "b.md"), Limits{})
	if s.Count() != 0 {
		t.Fatal("touched before any write")
	}

	w.put("a.md", "one\nTWO\nthree\n", t0.Add(time.Second))
	w.put("new.md", "fresh\n", t0.Add(2*time.Second))
	got := s.Observe(w.files("a.md", "b.md", "new.md"), t0.Add(3*time.Second), nil)
	if len(got) != 2 || got[0] != "a.md" || got[1] != "new.md" {
		t.Fatalf("changed = %v", got)
	}
	a, _ := s.Touch("a.md")
	if a.Added != 2 || a.Removed != 1 || a.Writes != 1 || a.Created {
		t.Fatalf("a.md touch = %+v", a)
	}
	n, _ := s.Touch("new.md")
	if !n.Created || n.Added != 1 {
		t.Fatalf("new.md touch = %+v", n)
	}
	list := s.Touched()
	if list[0].Rel != "new.md" || list[1].Rel != "a.md" {
		t.Fatalf("order = %v", list)
	}

	// Nothing changed: no new records.
	if got := s.Observe(w.files("a.md", "b.md", "new.md"), t0.Add(4*time.Second), nil); len(got) != 0 {
		t.Fatalf("idle observe changed %v", got)
	}

	// A second write counts.
	w.put("a.md", "one\n", t0.Add(5*time.Second))
	s.Observe(w.files("a.md", "b.md", "new.md"), t0.Add(6*time.Second), nil)
	a, _ = s.Touch("a.md")
	if a.Writes != 2 || a.Added != 0 || a.Removed != 1 {
		t.Fatalf("after second write %+v", a)
	}

	// Deleting b.md records a deletion with every line removed.
	os.Remove(filepath.Join(w.root, "b.md"))
	s.Observe(w.files("a.md", "new.md"), t0.Add(7*time.Second), nil)
	b, ok := s.Touch("b.md")
	if !ok || !b.Deleted || b.Removed != 1 {
		t.Fatalf("b.md touch = %+v", b)
	}
	base, ok := s.Baseline("b.md")
	if !ok || string(base.Data) != "keep\n" {
		t.Fatalf("baseline lost: %+v", base)
	}
}

func TestHiddenFilesAreNotEdits(t *testing.T) {
	w := ws{t, t.TempDir()}
	w.put("a.md", "x\n", t0.Add(-time.Hour))
	w.put(".dot", "y\n", t0.Add(-time.Hour))
	s := New(t0, w.files("a.md"), Limits{})
	// The dot file shows up (made visible), then is hidden again.
	if got := s.Observe(w.files("a.md", ".dot"), t0.Add(time.Second), nil); len(got) != 0 {
		t.Fatalf("revealed old file counted as an edit: %v", got)
	}
	if got := s.Observe(w.files("a.md"), t0.Add(2*time.Second), nil); len(got) != 0 {
		t.Fatalf("hidden file counted as deleted: %v", got)
	}
}

func TestLimits(t *testing.T) {
	w := ws{t, t.TempDir()}
	w.put("big.txt", "0123456789\n", t0.Add(-time.Hour))
	w.put("small.txt", "ok\n", t0.Add(-time.Hour))
	s := New(t0, w.files("big.txt", "small.txt"), Limits{PerFile: 5, Total: 100})
	if b, _ := s.Baseline("big.txt"); !b.TooBig || b.Data != nil {
		t.Fatalf("big baseline %+v", b)
	}
	if b, _ := s.Baseline("small.txt"); b.TooBig || string(b.Data) != "ok\n" {
		t.Fatalf("small baseline %+v", b)
	}
	w.put("big.txt", "changed\n", t0.Add(time.Second))
	s.Observe(w.files("big.txt", "small.txt"), t0.Add(2*time.Second), nil)
	if tt, _ := s.Touch("big.txt"); !tt.NoDiff {
		t.Fatalf("big file should have no diff: %+v", tt)
	}
}
