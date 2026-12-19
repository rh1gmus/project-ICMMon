// Command icmmon is a terminal monitor for ICM workspaces: a folder tree on the
// left and a live, rendered view of the selected file on the right.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"

	"github.com/rh1gmus/project-ICMMon/internal/tree"
	"github.com/rh1gmus/project-ICMMon/internal/ui"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("icmmon", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: icmmon [flags] [folder]\n\nWatch an ICM workspace (default: the current folder).\n\nFlags:\n")
		fs.PrintDefaults()
	}
	sortFlag := fs.String("sort", "name", "sort order: name, recent, size or type")
	flat := fs.Bool("flat", false, "start with the flat list of newest files instead of the tree")
	follow := fs.Bool("follow", false, "always show the most recently written file")
	raw := fs.Bool("raw", false, "show Markdown source instead of rendering it")
	hidden := fs.Bool("hidden", false, "show dot files and folders")
	ignore := fs.String("ignore", strings.Join(tree.DefaultIgnore, ","), "comma-separated names to skip")
	defTheme := os.Getenv("ICMMON_THEME")
	if defTheme == "" {
		defTheme = ui.DefaultTheme.Name
	}
	theme := fs.String("theme", defTheme, "colour theme: "+strings.Join(ui.ThemeNames(), ", ")+"; \"list\" describes them (default from ICMMON_THEME)")
	noBg := fs.Bool("no-bg", false, "keep the terminal's own background instead of the theme's")
	style := fs.String("style", "auto", "Markdown style: auto (follow the theme), dark, light, notty, dracula, tokyo-night, pink, ascii")
	poll := fs.Duration("poll", 0, "poll for changes at this interval instead of using file events (try 2s on network drives or WSL /mnt paths)")
	hot := fs.Duration("hot", time.Minute, "how long a written file stays marked [!]; its highlight fades over this time")
	noSession := fs.Bool("no-session", false, "skip the start-up snapshot (no diff or edit list until you press c); for very large folders")
	version := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Println("icmmon", ui.Version)
		return 0
	}
	if strings.EqualFold(strings.TrimSpace(*theme), "list") {
		fmt.Print(ui.ThemeList())
		return 0
	}
	th, ok := ui.ThemeByName(*theme)
	if !ok {
		fmt.Fprintf(os.Stderr, "icmmon: unknown theme %q (use %s, or --theme list)\n", *theme, strings.Join(ui.ThemeNames(), ", "))
		return 2
	}
	root := "."
	if fs.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "icmmon: give at most one folder")
		return 2
	}
	if fs.NArg() == 1 {
		root = fs.Arg(0)
	}
	sm, ok := tree.ParseSortMode(*sortFlag)
	if !ok {
		fmt.Fprintf(os.Stderr, "icmmon: unknown sort %q (use name, recent, size or type)\n", *sortFlag)
		return 2
	}
	st := *style
	if _, ok := styles.DefaultStyles[st]; !ok && st != "auto" {
		fmt.Fprintf(os.Stderr, "icmmon: unknown style %q\n", st)
		return 2
	}
	// With auto, themes colour Markdown themselves; the default theme (and any
	// theme without its own Markdown colours) uses dark or light to match the
	// terminal. Decide before the interface starts: asking the terminal later
	// would race with keyboard input.
	fallback := "dark"
	if st == "auto" {
		st = ""
		if !lipgloss.HasDarkBackground() {
			fallback = "light"
		}
	}
	var ign []string
	for _, s := range strings.Split(*ignore, ",") {
		if s = strings.TrimSpace(s); s != "" {
			ign = append(ign, s)
		}
	}
	if ign == nil {
		ign = []string{}
	}

	m, err := ui.New(ui.Options{
		Root: root, Sort: sm, Flat: *flat, Follow: *follow, Raw: *raw,
		ShowHidden: *hidden, Ignore: ign, Style: st, FallbackStyle: fallback, Poll: *poll, Hot: *hot, NoSession: *noSession,
		Theme: &th, NoBg: *noBg,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "icmmon:", err)
		return 1
	}
	defer m.Close()
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "icmmon:", err)
		return 1
	}
	return 0
}
