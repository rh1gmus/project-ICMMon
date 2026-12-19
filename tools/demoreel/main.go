// Command demoreel plays a short scripted session in ICMMon, as an agent
// working through the sample workspace would, and writes each screen as an
// ANSI frame. tools/demoreel/make.sh turns the frames into docs/demo.gif.
//
//	go run ./tools/demoreel -out /tmp/frames
//
// It prints one line per frame: the frame's name, how long it is shown in
// milliseconds, and the theme's background colour.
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

const research = `# Research notes

- [x] Collect sources
- [x] Summarise each one
- [x] Flag disagreements

| Source | Says | Confidence |
| --- | --- | --- |
| Paper A | Folders cut tokens | Medium |
| Blog B | Agents scale better | Low |
| Talk C | Stage contracts help review | High |
`

const draft = `# Draft

Folder structure can replace **orchestration code** for sequential work.

## Why it works

- Each stage reads its ` + "`CONTEXT.md`" + ` contract
- Output lands in *output/* for the next stage
- A ` + "`check.md`" + ` says pass or fail before moving on
`

const draftMore = draft + `
## Where it stops

> Parallel work still wants more than one agent.
`

func main() {
	src := flag.String("src", "examples/sample-workspace", "workspace to copy")
	out := flag.String("out", "frames", "folder for the .ansi frames")
	themeName := flag.String("theme", "neon", "theme to draw with")
	w := flag.Int("w", 120, "width in cells")
	h := flag.Int("h", 30, "height in cells")
	flag.Parse()
	if err := run(*src, *out, *themeName, *w, *h); err != nil {
		fmt.Fprintln(os.Stderr, "demoreel:", err)
		os.Exit(1)
	}
}

func run(src, out, themeName string, w, h int) error {
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(true)

	var theme *ui.Theme
	for i := range ui.Themes {
		if ui.Themes[i].Name == themeName {
			theme = &ui.Themes[i]
		}
	}
	if theme == nil {
		return fmt.Errorf("no theme %q", themeName)
	}

	tmp, err := os.MkdirTemp("", "icmmon-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "icm", "sample-workspace")
	if err := copyTree(src, root); err != nil {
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
	// The draft stage has not run yet: no draft and no check.
	for _, rel := range []string{"02_draft/output/draft.md", "02_draft/output/check.md"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}

	m, err := ui.New(ui.Options{
		Root: root, Sort: tree.SortRecent, NoSession: true,
		Theme: theme, Now: func() time.Time { return now },
	})
	if err != nil {
		return err
	}
	defer m.Close()
	m.Init() // starts the watcher, so the title bar shows LIVE; its events are not read
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	n := 0
	shot := func(ms int) error {
		n++
		name := fmt.Sprintf("f%02d", n)
		if err := os.WriteFile(filepath.Join(out, name+".ansi"), []byte(m.View()+"\n"), 0o644); err != nil {
			return err
		}
		fmt.Printf("%s %d %s\n", name, ms, theme.Bg)
		return nil
	}
	press := func(keys ...string) {
		for _, k := range keys {
			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
			if cmd != nil {
				if msg := cmd(); msg != nil {
					m.Update(msg)
				}
			}
		}
	}
	write := func(rel, body string, after time.Duration) error {
		now = now.Add(after)
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return err
		}
		if err := os.Chtimes(p, now, now); err != nil {
			return err
		}
		m.Rescan()
		return nil
	}

	steps := []func() error{
		func() error { return shot(1800) },                  // the workspace, AGENTS.md open
		func() error { press("c", "f"); return shot(1200) }, // new session, follow on
		func() error {
			if err := write("01_research/output/research.md", research, 4*time.Second); err != nil {
				return err
			}
			return shot(1600)
		},
		func() error { press("d"); return shot(2200) }, // what changed
		func() error {
			if err := write("02_draft/output/draft.md", draft, 5*time.Second); err != nil {
				return err
			}
			return shot(1800)
		},
		func() error {
			if err := write("02_draft/output/draft.md", draftMore, 4*time.Second); err != nil {
				return err
			}
			return shot(2000)
		},
		func() error { press("d"); return shot(2200) }, // the file itself, rendered
		func() error {
			if err := write("02_draft/output/check.md", "pass\n", 3*time.Second); err != nil {
				return err
			}
			return shot(1800)
		},
		func() error { press("e"); return shot(2400) },                                                   // edit list
		func() error { press("o"); return shot(2800) },                                                   // stage summary
		func() error { press("o", "e"); now = now.Add(40 * time.Second); m.Rescan(); return shot(2000) }, // fade
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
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
