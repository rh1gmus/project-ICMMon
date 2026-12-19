package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"

	"github.com/charmbracelet/glamour/ansi"
	glamourstyles "github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
)

// Themes lists every built-in theme, in the order the T key cycles through
// them. The first is the default.
var Themes = []Theme{
	DefaultTheme,
	{
		Name:  "neon",
		About: "Cyberdelia: hot pink and cyan on deep indigo",
		Bg:    "#0B0220", Text: "#E4E8FF", Muted: "#8B7DB5",
		Accent: "#05D9E8", Hot: "#F9F871", Live: "#39FF88", Fail: "#FF4040", Warn: "#FFB000",
		Border: "#4A3580", BorderHot: "#FF2A6D",
		BarBg: "#2A0B52", BarFg: "#FF71CE",
		SelBg: "#FF2A6D", SelFg: "#0B0220", PopupBg: "#1A0838",
		Markdown: "dark",
	},
	{
		Name:  "matrix",
		About: "green phosphor on black; new writes glow white like falling code",
		Bg:    "#010801", Text: "#9CF5A6", Muted: "#2F8A3B",
		Accent: "#00FF41", Hot: "#F0FFF0", Live: "#00FF41", Fail: "#FF3B30", Warn: "#C8FF00",
		Border: "#145A20", BorderHot: "#00FF41",
		BarBg: "#003B00", BarFg: "#00FF41",
		SelBg: "#00FF41", SelFg: "#001A00", PopupBg: "#021A05",
		Markdown: "dark",
	},
	{
		Name:  "techno",
		About: "club lights: electric blue with acid yellow selection",
		Bg:    "#05070F", Text: "#D6E4FF", Muted: "#5F7099",
		Accent: "#00B3FF", Hot: "#FFE600", Live: "#00FFA3", Fail: "#FF2E63", Warn: "#FF9F1C",
		Border: "#24365C", BorderHot: "#00B3FF",
		BarBg: "#0A1F3D", BarFg: "#7FDBFF",
		SelBg: "#FFE600", SelFg: "#05070F", PopupBg: "#0B1426",
		Markdown: "dark",
	},
	{
		Name:  "acid",
		About: "green tint: toxic lime and teal on a dark green base",
		Bg:    "#07120D", Text: "#D8F5E3", Muted: "#5E8C74",
		Accent: "#2DE2C1", Hot: "#F5FF5C", Live: "#A6FF00", Fail: "#FF4D6D", Warn: "#FFC857",
		Border: "#24503A", BorderHot: "#A6FF00",
		BarBg: "#133524", BarFg: "#A6FF00",
		SelBg: "#A6FF00", SelFg: "#07120D", PopupBg: "#0E2219",
		Markdown: "dark",
	},
	{
		Name:  "ultraviolet",
		About: "purple tint: violet and orchid on blacklight purple",
		Bg:    "#120A1F", Text: "#ECE0FF", Muted: "#8A76AD",
		Accent: "#B967FF", Hot: "#FF9DE2", Live: "#7CFFCB", Fail: "#FF5C7A", Warn: "#FFD36E",
		Border: "#3E2A60", BorderHot: "#B967FF",
		BarBg: "#2D1650", BarFg: "#D9B8FF",
		SelBg: "#B967FF", SelFg: "#120A1F", PopupBg: "#1F1236",
		Markdown: "dark",
	},
	{
		Name:  "redline",
		About: "red tint: warning-light red and amber on near-black",
		Bg:    "#140606", Text: "#F7E1E1", Muted: "#9A6464",
		Accent: "#FF4545", Hot: "#FFB347", Live: "#9BE564", Fail: "#FF5CC8", Warn: "#FFD166",
		Border: "#5A2020", BorderHot: "#FF4545",
		BarBg: "#4A0D0D", BarFg: "#FFB3B3",
		SelBg: "#FF4545", SelFg: "#140606", PopupBg: "#260B0B",
		Markdown: "dark",
	},
	{
		Name:  "cream",
		About: "high contrast light: near-black ink on soft cream paper",
		Bg:    "#F5EEDC", Text: "#1E1A15", Muted: "#6B6052",
		Accent: "#0B5D73", Hot: "#B4470A", Live: "#25702A", Fail: "#B3261E", Warn: "#8A5A00",
		Border: "#A89C86", BorderHot: "#0B5D73",
		BarBg: "#0B5D73", BarFg: "#FBF7EC", BarLive: "#A8F0AC", BarWarn: "#FFD98A",
		SelBg: "#0B5D73", SelFg: "#FBF7EC", PopupBg: "#EADFC5",
		Markdown: "light",
	},
}

// ThemeByName finds a built-in theme, ignoring case and spaces.
func ThemeByName(name string) (Theme, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, t := range Themes {
		if t.Name == name {
			return t, true
		}
	}
	return Theme{}, false
}

// ThemeNames lists the built-in theme names in cycling order.
func ThemeNames() []string {
	out := make([]string, len(Themes))
	for i, t := range Themes {
		out[i] = t.Name
	}
	return out
}

// themeIndex is where t sits in Themes, or -1 for a custom theme.
func themeIndex(name string) int {
	for i, t := range Themes {
		if t.Name == name {
			return i
		}
	}
	return -1
}

// MarkdownStyle builds Glamour colours from the theme, so rendered Markdown
// matches the panes around it. It returns nil when the theme leaves Markdown
// to --style.
func MarkdownStyle(t Theme) *ansi.StyleConfig {
	var base ansi.StyleConfig
	switch t.Markdown {
	case "dark":
		base = glamourstyles.DarkStyleConfig
	case "light":
		base = glamourstyles.LightStyleConfig
	default:
		return nil
	}
	// Deep copy through JSON: the Glamour configs are package variables full
	// of pointers, and they must not change under other users.
	raw, err := json.Marshal(base)
	if err != nil {
		return nil
	}
	var c ansi.StyleConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil
	}
	col := func(x lipgloss.Color) *string { s := string(x); return &s }
	yes := true

	c.Document.Color = col(t.Text)
	c.Heading.Color = col(t.Accent)
	c.H1.Color = col(t.SelFg)
	c.H1.BackgroundColor = col(t.SelBg)
	c.H6.Color = col(t.Muted)
	c.Link.Color = col(t.Accent)
	c.LinkText.Color = col(t.Hot)
	c.Image.Color = col(t.Accent)
	c.ImageText.Color = col(t.Muted)
	c.HorizontalRule.Color = col(t.Muted)
	c.BlockQuote.Color = col(t.Muted)
	c.Item.Color = nil
	c.Enumeration.Color = nil
	c.Strong.Color = col(t.Hot)
	c.Strong.Bold = &yes
	c.Code.Color = col(t.Hot)
	c.Code.BackgroundColor = col(t.PopupBg)
	c.Table.Color = col(t.Text)

	// Glamour registers its code colours with Chroma under one shared name,
	// once per process, so a second theme would get the first theme's code
	// colours. Each theme registers its own Chroma style instead.
	c.CodeBlock.Color = col(t.Text)
	c.CodeBlock.Chroma = nil
	c.CodeBlock.Theme = chromaStyle(t)
	return &c
}

var chromaMu sync.Mutex

// chromaStyle registers (once) and names the Chroma style for t's code blocks.
func chromaStyle(t Theme) string {
	name := "icmmon-" + t.Name
	chromaMu.Lock()
	defer chromaMu.Unlock()
	if _, ok := chromastyles.Registry[name]; ok {
		return name
	}
	fg := func(c lipgloss.Color) string { return string(c) }
	chromastyles.Register(chroma.MustNewStyle(name, chroma.StyleEntries{
		chroma.Text:                  fg(t.Text),
		chroma.Error:                 fg(t.Fail),
		chroma.Comment:               "italic " + fg(t.Muted),
		chroma.CommentPreproc:        fg(t.Warn),
		chroma.Keyword:               fg(t.Accent),
		chroma.KeywordType:           fg(t.Warn),
		chroma.Operator:              fg(t.Muted),
		chroma.Punctuation:           fg(t.Muted),
		chroma.Name:                  fg(t.Text),
		chroma.NameBuiltin:           fg(t.Warn),
		chroma.NameTag:               fg(t.Accent),
		chroma.NameAttribute:         fg(t.Live),
		chroma.NameClass:             "bold " + fg(t.Hot),
		chroma.NameDecorator:         fg(t.Warn),
		chroma.NameFunction:          fg(t.Live),
		chroma.LiteralNumber:         fg(t.Warn),
		chroma.LiteralString:         fg(t.Hot),
		chroma.LiteralStringEscape:   fg(t.Accent),
		chroma.LiteralStringInterpol: fg(t.Accent),
		chroma.GenericDeleted:        fg(t.Fail),
		chroma.GenericInserted:       fg(t.Live),
		chroma.GenericEmph:           "italic",
		chroma.GenericStrong:         "bold",
		chroma.GenericSubheading:     fg(t.Muted),
	}))
	return name
}

// ThemeList describes the built-in themes for --theme list.
func ThemeList() string {
	w := 0
	for _, t := range Themes {
		if len(t.Name) > w {
			w = len(t.Name)
		}
	}
	var b strings.Builder
	for _, t := range Themes {
		fmt.Fprintf(&b, "%-*s  %s\n", w, t.Name, t.About)
	}
	return b.String()
}

// painter paints a theme's background (and its text colour, so unstyled text
// stays readable on a light theme) behind a whole frame. Styled runs end with
// a reset, which would drop back to the terminal's own colours, so the theme
// colours are set again after every reset.
type painter struct {
	set string // escape sequence that selects the theme's background and text
}

func newPainter(t Theme) painter {
	if t.Bg == "" {
		return painter{}
	}
	// Let Lip Gloss pick the sequence, so the colours follow what the terminal
	// supports (true colour, 256, 16, or none at all).
	r := lipgloss.NewStyle().Background(t.Bg).Foreground(t.Text).Render("x")
	i := strings.Index(r, "x")
	if i <= 0 {
		return painter{}
	}
	return painter{set: r[:i]}
}

// paint returns the frame with the theme colours behind every cell. Each line
// is padded to width so the background reaches the right edge.
func (p painter) paint(frame string, width int) string {
	if p.set == "" {
		return frame
	}
	lines := strings.Split(frame, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\x1b[0m", "\x1b[0m"+p.set)
		l = strings.ReplaceAll(l, "\x1b[m", "\x1b[m"+p.set)
		if pad := width - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = p.set + l + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
