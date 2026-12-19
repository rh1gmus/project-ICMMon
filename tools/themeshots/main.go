// Command themeshots draws one frame of ICMMon per built-in theme, as ANSI
// text, so docs/themes/make.sh can turn each into a picture. It copies the
// sample workspace to a temporary folder and backdates the files so the
// fading recent-write highlight shows several steps.
//
//	go run ./tools/themeshots -out docs/themes
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/rh1gmus/project-ICMMon/internal/tree"
	"github.com/rh1gmus/project-ICMMon/internal/ui"
)

// draft is a richer stand-in for the sample draft, so the preview shows
// headings, emphasis, a list, a link, inline code, a quote and a code block.
const draft = `# Draft

Folder structure can replace **orchestration code** for sequential work.

## Why it works

- Each stage reads its ` + "`CONTEXT.md`" + ` contract
- Output lands in *output/* for the next stage
- See [the ICM notes](https://example.com/icm)

> Plain words, short sentences.

` + "```python" + `
def stage(n):
    # stage folders sort in order
    return f"{n:02d}_stage"
` + "```" + `
`

func main() {
	src := flag.String("src", "examples/sample-workspace", "workspace to copy")
	out := flag.String("out", "docs/themes", "folder for the .ansi frames")
	w := flag.Int("w", 120, "width in cells")
	h := flag.Int("h", 30, "height in cells")
	flag.Parse()
	if err := run(*src, *out, *w, *h); err != nil {
		fmt.Fprintln(os.Stderr, "themeshots:", err)
		os.Exit(1)
	}
}

func run(src, out string, w, h int) error {
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)

	tmp, err := os.MkdirTemp("", "icmmon-shots-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "icm", "sample-workspace")
	if err := copyTree(src, root); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "02_draft/output/draft.md"), []byte(draft), 0o644); err != nil {
		return err
	}

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	old := now.Add(-3 * time.Hour)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(p, old, old)
	})
	if err != nil {
		return err
	}
	// Recent writes at different ages, so the highlight shows its fade.
	for rel, ago := range map[string]time.Duration{
		"02_draft/output/draft.md":       time.Second,
		"02_draft/output/check.md":       15 * time.Second,
		"01_research/output/research.md": 30 * time.Second,
		"03_review/notes.md":             45 * time.Second,
	} {
		t := now.Add(-ago)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(rel)), t, t); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	for _, th := range ui.Themes {
		th := th
		m, err := ui.New(ui.Options{
			Root: root, Sort: tree.SortRecent, Follow: true, NoSession: true,
			Theme: &th, Now: func() time.Time { return now },
		})
		if err != nil {
			return err
		}
		m.Init() // starts the watcher, so the title bar shows LIVE
		m.Update(tea.WindowSizeMsg{Width: w, Height: h})
		frame := m.View()
		m.Close()
		path := filepath.Join(out, th.Name+".ansi")
		if err := os.WriteFile(path, []byte(frame+"\n"), 0o644); err != nil {
			return err
		}
		bg := string(th.Bg)
		if bg == "" {
			bg = "#0B1015" // a typical dark terminal, for the default theme
		}
		fmt.Printf("%s %s\n", th.Name, bg)
	}
	return nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}
