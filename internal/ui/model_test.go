package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rh1gmus/project-ICMMon/internal/tree"
)

var t0 = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

func put(t *testing.T, root, rel, body string, at time.Time) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (string, *Model, *time.Time) {
	t.Helper()
	r := t.TempDir()
	put(t, r, "AGENTS.md", "# Entry\n\nRoutes to stages.\n", t0.Add(-time.Hour))
	put(t, r, "01_plan/CONTEXT.md", "# 01_plan - plan the work\n", t0.Add(-50*time.Minute))
	put(t, r, "01_plan/output/tasks.md", "# Tasks\n\n- [x] first\n", t0.Add(-10*time.Minute))
	put(t, r, "02_build/output.log", "line 1\n", t0.Add(-30*time.Second))
	put(t, r, "02_build/notes.md", "# Notes\n", t0.Add(-40*time.Minute))
	// Folder times change when entries are added; pin them so only the file
	// times above decide the order.
	old := t0.Add(-2 * time.Hour)
	_ = filepath.Walk(r, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.IsDir() {
			_ = os.Chtimes(p, old, old)
		}
		return nil
	})
	now := t0
	m, err := New(Options{Root: r, NoWatch: true, Style: "dark", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	return r, m, &now
}

func key(m *Model, keys ...string) {
	for _, k := range keys {
		m.Update(keyMsg(k))
	}
}

func keyMsg(k string) tea.KeyMsg {
	{
		var msg tea.KeyMsg
		switch k {
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "f1":
			msg = tea.KeyMsg{Type: tea.KeyF1}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		return msg
	}
}

func screen(m *Model) string { return ansi.Strip(m.View()) }

func TestStartsOnEntryFile(t *testing.T) {
	_, m, _ := setup(t)
	if m.Selected() != "AGENTS.md" || m.Shown() != "AGENTS.md" {
		t.Fatalf("selected %q shown %q, want AGENTS.md", m.Selected(), m.Shown())
	}
	s := screen(m)
	for _, want := range []string{"PROJECT TREE", "[Name]", "VIEW: AGENTS.md", "Routes to stages", "Sort: Name", "PAUSED", "3 folders, 5 files", "↑↓ move", "ICM 2 stages"} {
		if !strings.Contains(s, want) {
			t.Errorf("screen lacks %q\n%s", want, s)
		}
	}
	for i, line := range strings.Split(m.View(), "\n") {
		if w := ansi.StringWidth(line); w != 120 && i < 36 {
			t.Errorf("line %d is %d cells wide, want 120: %q", i, w, ansi.Strip(line))
		}
	}
	if n := len(strings.Split(m.View(), "\n")); n != 36 {
		t.Errorf("screen has %d lines, want 36", n)
	}
}

func TestNavigationAndFolderContract(t *testing.T) {
	_, m, _ := setup(t)
	// Name order: 01_plan, its output/ and CONTEXT.md, 02_build and its files, AGENTS.md.
	want := []string{"01_plan", "01_plan/output", "01_plan/CONTEXT.md", "02_build", "02_build/notes.md", "02_build/output.log", "AGENTS.md"}
	if got := m.Rows(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("rows = %v\nwant %v", got, want)
	}
	key(m, "g")
	if m.Selected() != "01_plan" {
		t.Fatalf("g selected %s", m.Selected())
	}
	// A folder with a CONTEXT.md shows its contract.
	if m.Shown() != "01_plan/CONTEXT.md" {
		t.Fatalf("folder view shows %q", m.Shown())
	}
	key(m, "down", "right", "down")
	if m.Selected() != "01_plan/output/tasks.md" {
		t.Fatalf("selected %s after expanding output/", m.Selected())
	}
	key(m, "left")
	if m.Selected() != "01_plan/output" {
		t.Fatalf("left on a file should go to its folder, got %s", m.Selected())
	}
	key(m, "left")
	if strings.Contains(strings.Join(m.Rows(), ","), "tasks.md") {
		t.Fatal("left on an open folder should close it")
	}
	key(m, "G")
	if m.Selected() != "AGENTS.md" {
		t.Fatalf("G selected %s", m.Selected())
	}
}

func TestSortPopupMostRecent(t *testing.T) {
	_, m, _ := setup(t)
	key(m, "s")
	if !strings.Contains(screen(m), "Sort Mode") {
		t.Fatal("popup not shown")
	}
	key(m, "down", "enter")
	if m.SortMode() != tree.SortRecent {
		t.Fatalf("sort = %v", m.SortMode())
	}
	rows := m.Rows()
	if rows[0] != "02_build" || rows[1] != "02_build/output.log" {
		t.Fatalf("recent order = %v", rows)
	}
	s := screen(m)
	if !strings.Contains(s, "[Recent Write]") || !strings.Contains(s, "Most recent [↓]") {
		t.Fatalf("recent sort not shown:\n%s", s)
	}
	// output.log was written 30s ago: hot.
	if !strings.Contains(s, "[!] output.log") {
		t.Fatalf("hot marker missing:\n%s", s)
	}
	// Selection stays on the same file after re-sorting.
	if m.Selected() != "AGENTS.md" {
		t.Fatalf("selection moved to %s", m.Selected())
	}
	// Popup shortcut letters work too.
	key(m, "s", "n")
	if m.SortMode() != tree.SortName {
		t.Fatal("n in the popup did not pick Name")
	}
}

func TestLiveReloadKeepsTailAndSelection(t *testing.T) {
	r, m, now := setup(t)
	key(m, "g", "down", "down", "down", "down", "down")
	if m.Selected() != "02_build/output.log" {
		t.Fatalf("selected %s", m.Selected())
	}
	// Grow the log well past the pane height and jump to the end.
	var b strings.Builder
	for i := 0; i < 200; i++ {
		b.WriteString("line\n")
	}
	*now = t0.Add(5 * time.Second)
	put(t, r, "02_build/output.log", b.String(), *now)
	m.Rescan()
	key(m, "tab", "G")
	if !m.vp.AtBottom() {
		t.Fatal("G did not reach the bottom")
	}
	// More output arrives: the view should follow the end, like tail -f.
	put(t, r, "02_build/output.log", b.String()+"NEWEST LINE\n", t0.Add(6*time.Second))
	m.Rescan()
	if !strings.Contains(m.ViewText(), "NEWEST LINE") {
		t.Fatalf("live reload did not show the new line:\n%s", m.ViewText())
	}
	if m.Selected() != "02_build/output.log" {
		t.Fatalf("selection lost on rescan: %s", m.Selected())
	}
	// A new file appears without moving the selection.
	put(t, r, "02_build/extra.md", "# x", t0.Add(7*time.Second))
	m.Rescan()
	if m.Selected() != "02_build/output.log" {
		t.Fatalf("selection moved to %s", m.Selected())
	}
}

func TestFollowNewest(t *testing.T) {
	r, m, now := setup(t)
	key(m, "f")
	if m.Selected() != "02_build/output.log" {
		t.Fatalf("follow picked %s", m.Selected())
	}
	*now = t0.Add(time.Minute)
	put(t, r, "01_plan/output/tasks.md", "# Tasks\n\n- [x] first\n- [x] second\n", *now)
	m.Rescan()
	if m.Selected() != "01_plan/output/tasks.md" {
		t.Fatalf("follow did not jump to the new write: %s", m.Selected())
	}
	if !strings.Contains(m.ViewText(), "second") {
		t.Fatal("followed file not shown")
	}
	if !strings.Contains(screen(m), "[Follow]") {
		t.Fatal("[Follow] tag missing")
	}
}

func TestFilterFlatRawHelp(t *testing.T) {
	_, m, _ := setup(t)
	key(m, "/", "t", "a", "s", "k")
	if got := m.Rows(); strings.Join(got, ",") != "01_plan,01_plan/output,01_plan/output/tasks.md" {
		t.Fatalf("filtered rows = %v", got)
	}
	if !strings.Contains(screen(m), "[/task]") {
		t.Fatal("filter tag missing")
	}
	key(m, "esc")
	if len(m.Rows()) != 7 {
		t.Fatalf("esc did not clear the filter: %v", m.Rows())
	}

	key(m, "t")
	rows := m.Rows()
	if rows[0] != "02_build/output.log" || len(rows) != 5 {
		t.Fatalf("flat list = %v", rows)
	}
	if !strings.Contains(screen(m), "RECENT FILES") {
		t.Fatal("flat title missing")
	}
	key(m, "t")

	key(m, "G") // AGENTS.md
	key(m, "r")
	if !strings.Contains(m.ViewText(), "# Entry") || !strings.Contains(screen(m), "[Raw]") {
		t.Fatalf("raw mode not shown:\n%s", m.ViewText())
	}
	key(m, "r")
	if strings.Contains(m.ViewText(), "# Entry") {
		t.Fatal("rendered mode still shows the # marker")
	}

	key(m, "f1")
	if !strings.Contains(screen(m), "follow the newest written file") {
		t.Fatal("help not shown")
	}
	key(m, "x")
	if strings.Contains(screen(m), "Press any key to close") {
		t.Fatal("help did not close")
	}
}

func TestStageWithoutContractAndSmallWindow(t *testing.T) {
	_, m, _ := setup(t)
	key(m, "g", "down", "down", "down") // 02_build has no CONTEXT.md
	if m.Selected() != "02_build" {
		t.Fatalf("selected %s", m.Selected())
	}
	if !strings.Contains(m.ViewText(), "no CONTEXT.md") {
		t.Fatalf("missing-contract note not shown:\n%s", m.ViewText())
	}
	if !strings.Contains(screen(m), "02_build/ ◇") {
		t.Fatal("◇ marker missing on stage without contract")
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 8})
	if !strings.Contains(m.View(), "needs a window") {
		t.Fatal("small window message missing")
	}
}

func TestNewRejectsFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.md")
	_ = os.WriteFile(p, []byte("x"), 0o644)
	if _, err := New(Options{Root: p, NoWatch: true}); err == nil {
		t.Fatal("New accepted a file as root")
	}
}

func TestWatcherDrivesRescan(t *testing.T) {
	r, m, _ := setup(t)
	m.opt.NoWatch = false
	m.opt.Poll = 50 * time.Millisecond
	cmd := m.Init()
	defer m.Close()
	if cmd == nil || m.WatchMode() != "poll" {
		t.Fatalf("watch mode %q", m.WatchMode())
	}
	time.Sleep(80 * time.Millisecond)
	put(t, r, "AGENTS.md", "# Entry\n\nCHANGED BY AGENT\n", time.Now())
	msg := waitWatch(m.watcher)()
	_, next := m.Update(msg)
	if next == nil {
		t.Fatal("no rescan command")
	}
	// Run the batch: one of its commands returns the scan result.
	found := false
	for _, c := range unbatch(next) {
		if sm, ok := c().(scanMsg); ok {
			m.Update(sm)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("rescan did not run")
	}
	if !strings.Contains(m.ViewText(), "CHANGED BY AGENT") {
		t.Fatalf("view not refreshed:\n%s", m.ViewText())
	}
}

// unbatch returns the commands inside a tea.Batch, skipping the one that
// blocks on the watcher.
func unbatch(c tea.Cmd) []tea.Cmd {
	done := make(chan tea.Msg, 1)
	go func() { done <- c() }()
	select {
	case msg := <-done:
		if b, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Cmd
			for _, x := range b {
				if x != nil {
					out = append(out, withTimeout(x))
				}
			}
			return out
		}
	case <-time.After(time.Second):
	}
	return nil
}

func withTimeout(c tea.Cmd) tea.Cmd {
	return func() tea.Msg {
		done := make(chan tea.Msg, 1)
		go func() { done <- c() }()
		select {
		case m := <-done:
			return m
		case <-time.After(500 * time.Millisecond):
			return nil
		}
	}
}
