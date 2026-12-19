package watch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitFor(t *testing.T, w *Watcher, match func(p string) bool, within time.Duration) bool {
	t.Helper()
	deadline := time.After(within)
	for {
		select {
		case ev := <-w.C:
			for _, p := range ev.Paths {
				if match(p) {
					return true
				}
			}
		case <-deadline:
			return false
		}
	}
}

func skipGit(name string) bool { return name == ".git" }

func TestEventsSeeNewFolders(t *testing.T) {
	root := t.TempDir()
	w := New(root, Options{Skip: skipGit, Settle: 20 * time.Millisecond})
	defer w.Close()
	if w.Mode != "events" {
		t.Skipf("file events not available here (%v); poll mode is tested separately", w.Err)
	}
	// A folder created after the watcher started must be watched too.
	sub := filepath.Join(root, "01_stage", "output")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	target := filepath.Join(sub, "draft.md")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !waitFor(t, w, func(p string) bool { return p == target }, 3*time.Second) {
		t.Fatal("no event for a file written in a new folder")
	}
}

func TestEventsSkipIgnored(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := New(root, Options{Skip: skipGit, Settle: 20 * time.Millisecond})
	defer w.Close()
	if w.Mode != "events" {
		t.Skip("file events not available here")
	}
	_ = os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("x"), 0o644)
	if waitFor(t, w, func(p string) bool { return strings.Contains(p, ".git") }, 500*time.Millisecond) {
		t.Fatal("got an event from an ignored folder")
	}
}

func TestPollMode(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "a.md")
	if err := os.WriteFile(f, []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := New(root, Options{Poll: 50 * time.Millisecond})
	defer w.Close()
	if w.Mode != "poll" || w.Interval() != 50*time.Millisecond {
		t.Fatalf("mode %s interval %v", w.Mode, w.Interval())
	}
	time.Sleep(80 * time.Millisecond)
	// Change the size so the poll sees it even on coarse file clocks.
	if err := os.WriteFile(f, []byte("one two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !waitFor(t, w, func(p string) bool { return p == f }, 3*time.Second) {
		t.Fatal("poll did not report the change")
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	if !waitFor(t, w, func(p string) bool { return p == f }, 3*time.Second) {
		t.Fatal("poll did not report the removal")
	}
}

func TestCloseIsSafeTwice(t *testing.T) {
	w := New(t.TempDir(), Options{})
	w.Close()
	w.Close()
}
