package ui

import (
	"math"
	"strings"
	"testing"

	glamourstyles "github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/rh1gmus/project-ICMMon/internal/preview"
)

// trueColor makes Lip Gloss emit colours in this test, as a real terminal
// would; tests otherwise run without a terminal and get plain text.
func trueColor(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

// contrast is the WCAG contrast ratio between two #RRGGBB colours.
func contrast(t *testing.T, a, b lipgloss.Color) float64 {
	t.Helper()
	lum := func(c lipgloss.Color) float64 {
		rgb, ok := parseHex(string(c))
		if !ok {
			t.Fatalf("colour %q is not #RRGGBB", c)
		}
		var l [3]float64
		for i, v := range rgb {
			s := float64(v) / 255
			if s <= 0.03928 {
				l[i] = s / 12.92
			} else {
				l[i] = math.Pow((s+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

func TestThemesAreComplete(t *testing.T) {
	if Themes[0].Name != DefaultTheme.Name {
		t.Fatalf("first theme is %q, want the default", Themes[0].Name)
	}
	seen := map[string]bool{}
	for _, th := range Themes {
		if th.Name == "" || th.Name != strings.ToLower(th.Name) || strings.ContainsAny(th.Name, " ,") {
			t.Errorf("bad theme name %q", th.Name)
		}
		if seen[th.Name] {
			t.Errorf("theme %q listed twice", th.Name)
		}
		seen[th.Name] = true
		if th.About == "" {
			t.Errorf("%s: no About line", th.Name)
		}
		for _, c := range []lipgloss.Color{th.Accent, th.Hot, th.Live, th.Fail, th.Warn, th.Text, th.Muted, th.Border, th.BorderHot, th.BarBg, th.BarFg, th.SelBg, th.SelFg, th.PopupBg} {
			if _, ok := parseHex(string(c)); !ok {
				t.Errorf("%s: colour %q is not #RRGGBB", th.Name, c)
			}
		}
		if th.Name != DefaultTheme.Name {
			if th.Bg == "" || (th.Markdown != "dark" && th.Markdown != "light") {
				t.Errorf("%s: a cyber theme needs Bg and Markdown", th.Name)
			}
		}
	}
	for _, want := range []string{"default", "neon", "matrix", "techno", "acid", "ultraviolet", "redline", "cream"} {
		if !seen[want] {
			t.Errorf("theme %q missing", want)
		}
	}
}

// Every theme must stay readable: body text, the selected row and the title
// bar. The light "cream" theme was asked for as high contrast.
func TestThemeContrast(t *testing.T) {
	for _, th := range Themes {
		bg := th.Bg
		if bg == "" {
			bg = "#0B1015" // a typical dark terminal
		}
		min := 4.5
		if th.Name == "cream" {
			min = 12
		}
		pairs := []struct {
			what   string
			fg, bg lipgloss.Color
			min    float64
		}{
			{"text", th.Text, bg, min},
			{"selected row", th.SelFg, th.SelBg, 4.5},
			{"title bar", th.BarFg, th.BarBg, 4.5},
			{"title bar LIVE", or(th.BarLive, th.Live), th.BarBg, 3},
			{"muted text", th.Muted, bg, 3},
			{"recent write", th.Hot, bg, 4.5},
			{"accent", th.Accent, bg, 4.5},
		}
		for _, p := range pairs {
			if c := contrast(t, p.fg, p.bg); c < p.min {
				t.Errorf("%s: %s contrast %.1f, want at least %.1f", th.Name, p.what, c, p.min)
			}
		}
	}
}

func TestThemeByName(t *testing.T) {
	for _, n := range []string{"neon", "NEON", " Matrix "} {
		if _, ok := ThemeByName(n); !ok {
			t.Errorf("ThemeByName(%q) not found", n)
		}
	}
	if _, ok := ThemeByName("bogus"); ok {
		t.Error("ThemeByName(bogus) found a theme")
	}
	if got := len(strings.Split(strings.TrimSpace(ThemeList()), "\n")); got != len(Themes) {
		t.Errorf("ThemeList has %d lines, want %d", got, len(Themes))
	}
}

func TestMarkdownStyleLeavesGlamourAlone(t *testing.T) {
	before := *glamourstyles.DarkStyleConfig.Document.Color
	neon, _ := ThemeByName("neon")
	c := MarkdownStyle(neon)
	if c == nil || *c.Document.Color != string(neon.Text) {
		t.Fatal("neon has no Markdown colours of its own")
	}
	if got := *glamourstyles.DarkStyleConfig.Document.Color; got != before {
		t.Fatalf("Glamour's dark style changed: %q -> %q", before, got)
	}
	if MarkdownStyle(DefaultTheme) != nil {
		t.Fatal("the default theme should leave Markdown to --style")
	}
}

// Glamour registers code colours once per process under a shared name; each
// theme must still get its own code colours.
func TestCodeBlockColoursFollowTheme(t *testing.T) {
	src := []byte("```go\nfunc main() {}\n```\n")
	render := func(name string) string {
		th, _ := ThemeByName(name)
		out, err := preview.Render(preview.Content{Path: "x.md", Body: src, Size: int64(len(src))},
			preview.Options{Width: 60, Styles: MarkdownStyle(th)})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a, b := render("neon"), render("matrix")
	if a == b {
		t.Fatal("neon and matrix render code blocks the same")
	}
	// neon's accent is #05D9E8 (5;217;232) and colours the keyword.
	if !strings.Contains(a, "5;217;232") {
		t.Errorf("neon code block lacks its accent colour:\n%q", a)
	}
}

func TestPainterFillsBackground(t *testing.T) {
	trueColor(t)
	neon, _ := ThemeByName("neon")
	p := newPainter(neon)
	if p.set == "" {
		t.Fatal("no background sequence")
	}
	styled := lipgloss.NewStyle().Foreground(lipgloss.Color("#FF0000")).Render("hi")
	out := p.paint(styled+" there\nx", 12)
	for i, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, p.set) {
			t.Errorf("line %d doesn't start with the theme colours: %q", i, l)
		}
		if w := ansi.StringWidth(l); w != 12 {
			t.Errorf("line %d is %d cells, want 12", i, w)
		}
	}
	if !strings.Contains(out, "\x1b[0m"+p.set) {
		t.Error("theme colours not set again after a reset")
	}
	if newPainter(DefaultTheme).paint("abc", 10) != "abc" {
		t.Error("the default theme should not paint")
	}
}

func TestThemeKeyCycles(t *testing.T) {
	trueColor(t)
	_, m, _ := setup(t)
	if m.ThemeName() != "default" {
		t.Fatalf("starts on %q", m.ThemeName())
	}
	neon, _ := ThemeByName("neon")
	bgSeq := newPainter(neon).set
	if strings.Contains(m.View(), bgSeq) {
		t.Fatal("default theme painted neon's background")
	}
	key(m, "T")
	if m.ThemeName() != "neon" {
		t.Fatalf("after T: %q, want neon", m.ThemeName())
	}
	v := m.View()
	if !strings.Contains(v, bgSeq) {
		t.Error("neon background not painted")
	}
	if !strings.Contains(ansi.Strip(v), "Theme: neon") {
		t.Error("no status naming the theme")
	}
	for i := 1; i < len(Themes); i++ {
		key(m, "T")
	}
	if m.ThemeName() != "default" {
		t.Fatalf("after a full cycle: %q, want default", m.ThemeName())
	}
	m.status = ""
	if !strings.Contains(screen(m), "T theme") {
		t.Error("key bar doesn't mention T")
	}
	key(m, "?")
	if !strings.Contains(screen(m), "next colour theme") {
		t.Error("help doesn't mention T")
	}
}

func TestNoBgKeepsTerminalBackground(t *testing.T) {
	trueColor(t)
	r := t.TempDir()
	put(t, r, "a.md", "# A\n", t0)
	neon, _ := ThemeByName("neon")
	m, err := New(Options{Root: r, NoWatch: true, Theme: &neon, NoBg: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.View(), newPainter(neon).set) {
		t.Fatal("NoBg still painted the background")
	}
	if style, custom := m.markdownStyle(); custom == nil || style != "theme" {
		t.Errorf("NoBg should keep the theme's Markdown colours, got %q", style)
	}
	m.opt.Style = "light"
	if style, custom := m.markdownStyle(); custom != nil || style != "light" {
		t.Errorf("--style should win over the theme, got %q", style)
	}
}
