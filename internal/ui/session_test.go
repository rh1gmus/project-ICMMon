package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// startSession takes the snapshot the way Init would, but synchronously.
func startSession(m *Model) {
	m.Update(m.sessionCmd()())
}

func TestDiffSinceSessionStart(t *testing.T) {
	r, m, now := setup(t)
	key(m, "d")
	if !strings.Contains(m.ViewText(), "No edit session yet") {
		t.Fatalf("diff before a session:\n%s", m.ViewText())
	}
	startSession(m)
	*now = t0.Add(time.Minute)
	put(t, r, "01_plan/output/tasks.md", "# Tasks\n\n- [x] first\n- [x] second\n", *now)
	m.Rescan()
	key(m, "f") // follow jumps to the write
	if m.Selected() != "01_plan/output/tasks.md" {
		t.Fatalf("selected %s", m.Selected())
	}
	v := m.ViewText()
	for _, want := range []string{"Changes since 09:00:00", "+1", "−0", "@@ -1,3 +1,4 @@", "+ - [x] second", "  - [x] first"} {
		if !strings.Contains(v, want) {
			t.Errorf("diff lacks %q:\n%s", want, v)
		}
	}
	s := screen(m)
	if !strings.Contains(s, "[Diff]") || !strings.Contains(s, "1 edited") {
		t.Fatalf("diff tag or edit count missing:\n%s", s)
	}
	// An unchanged file says so.
	key(m, "G")
	if !strings.Contains(m.ViewText(), "No changes since 09:00:00") {
		t.Fatalf("unchanged file:\n%s", m.ViewText())
	}
	// d goes back to the file itself.
	key(m, "d")
	if !strings.Contains(m.ViewText(), "Routes to stages") {
		t.Fatalf("d did not go back to the file:\n%s", m.ViewText())
	}
	// c starts a new baseline: the earlier change is no longer a change.
	key(m, "d")
	m.Update(m.handleKeyCmd("c"))
	if m.sess.Count() != 0 {
		t.Fatalf("new session still has %d edits", m.sess.Count())
	}
}

// handleKeyCmd presses a key and runs the command it returns.
func (m *Model) handleKeyCmd(k string) interface{} {
	_, cmd := m.handleKey(keyMsg(k))
	if cmd == nil {
		return nil
	}
	return cmd()
}

func TestEditListAndStepping(t *testing.T) {
	r, m, now := setup(t)
	startSession(m)
	*now = t0.Add(10 * time.Second)
	put(t, r, "02_build/output.log", "line 1\nline 2\n", t0.Add(5*time.Second))
	put(t, r, "03_ship/CONTEXT.md", "# ship\n", t0.Add(7*time.Second))
	if err := os.Remove(filepath.Join(r, "02_build", "notes.md")); err != nil {
		t.Fatal(err)
	}
	m.Rescan()
	got := m.Edited()
	want := []string{"02_build/notes.md", "03_ship/CONTEXT.md", "02_build/output.log"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("edited = %v, want %v", got, want)
	}
	key(m, "e")
	if strings.Join(m.Rows(), ",") != strings.Join(want, ",") {
		t.Fatalf("edit list rows = %v", m.Rows())
	}
	s := screen(m)
	for _, w := range []string{"EDITED THIS SESSION", "[Since 09:00:00]", "notes.md (deleted)", "CONTEXT.md (new) +1 −0", "output.log +1 −0", "3 edited"} {
		if !strings.Contains(s, w) {
			t.Errorf("screen lacks %q\n%s", w, s)
		}
	}

	// Stepping pauses follow and walks the list, newest first.
	key(m, "t", "f") // back to a list that isn't the edit list, follow on
	if !m.Following() {
		t.Fatal("follow not on")
	}
	key(m, "e", "]")
	if m.Following() {
		t.Fatal("stepping should pause follow")
	}
	if m.Selected() != "02_build/notes.md" {
		t.Fatalf("first step selected %s", m.Selected())
	}
	key(m, "d")
	if !strings.Contains(m.ViewText(), "Deleted since 09:00:00") || !strings.Contains(m.ViewText(), "- # Notes") {
		t.Fatalf("deleted file diff:\n%s", m.ViewText())
	}
	key(m, "[")
	if m.Selected() != "03_ship/CONTEXT.md" {
		t.Fatalf("older step selected %s", m.Selected())
	}
	if !strings.Contains(m.ViewText(), "New file since 09:00:00") {
		t.Fatalf("new file diff:\n%s", m.ViewText())
	}
	key(m, "[", "[")
	if m.Selected() != "02_build/output.log" {
		t.Fatalf("oldest step selected %s", m.Selected())
	}
	if !strings.Contains(screen(m), "Edit 3 of 3") {
		t.Fatalf("step status missing:\n%s", screen(m))
	}
	// From the tree, stepping to a deleted file switches to the edit list.
	key(m, "e", "]", "]")
	if m.Selected() != "02_build/notes.md" || !m.edits {
		t.Fatalf("selected %s, edit list %v", m.Selected(), m.edits)
	}
}

func TestStaleSnapshotIgnored(t *testing.T) {
	_, m, _ := setup(t)
	first := m.sessionCmd()
	second := m.sessionCmd()
	m.Update(first())
	if m.sess != nil {
		t.Fatal("an older snapshot replaced a newer one")
	}
	m.Update(second())
	if m.sess == nil || m.sessPending {
		t.Fatal("newest snapshot not installed")
	}
}

func TestFadingHighlight(t *testing.T) {
	_, m, _ := setup(t)
	cases := map[time.Duration]int{0: 5, 11 * time.Second: 5, 30 * time.Second: 3, 59 * time.Second: 1, 61 * time.Second: 0, -5 * time.Second: 5, -2 * time.Hour: 0}
	for age, want := range cases {
		if got := m.heatLevel(t0.Add(-age)); got != want {
			t.Errorf("age %s: level %d, want %d", age, got, want)
		}
	}
	if m.st.heat[5].GetForeground() == m.st.heat[1].GetForeground() {
		t.Fatal("the highlight does not fade")
	}
	if m.st.heat[5].GetForeground() != DefaultTheme.Hot {
		t.Fatalf("hottest step is %v, want the Hot colour", m.st.heat[5].GetForeground())
	}
	// A theme colour that can't be blended falls back to Hot for every step.
	th := DefaultTheme
	th.Text = "7"
	st := newStyles(th)
	if st.heat[1].GetForeground() != th.Hot {
		t.Fatal("non-hex theme did not fall back to Hot")
	}
}

func TestStageSummary(t *testing.T) {
	r, m, now := setup(t)
	key(m, "o")
	v := m.ViewText()
	for _, want := range []string{"ICM stages", "01_plan", "◆ yes", "02_build", "◇ missing", "Next stage: 01_plan (no check.md yet)"} {
		if !strings.Contains(v, want) {
			t.Errorf("summary lacks %q:\n%s", want, v)
		}
	}
	if !strings.Contains(screen(m), "VIEW: ICM stages") {
		t.Fatal("stage view title missing")
	}
	startSession(m)
	*now = t0.Add(time.Minute)
	put(t, r, "01_plan/output/check.md", "pass\n", *now)
	put(t, r, "02_build/output/check.md", "fail: tests missing\n", *now)
	m.Rescan()
	v = m.ViewText()
	for _, want := range []string{"✓ pass", "✗ fail", "Next stage: 02_build (its check says fail: tests missing)", "1 file"} {
		if !strings.Contains(v, want) {
			t.Errorf("summary lacks %q:\n%s", want, v)
		}
	}
	put(t, r, "02_build/output/check.md", "pass\n", t0.Add(2*time.Minute))
	m.Rescan()
	if !strings.Contains(m.ViewText(), "Every stage's check passes") {
		t.Fatalf("all-pass line missing:\n%s", m.ViewText())
	}
	key(m, "o")
	if strings.Contains(m.ViewText(), "ICM stages") {
		t.Fatal("o did not go back to the file")
	}
}
