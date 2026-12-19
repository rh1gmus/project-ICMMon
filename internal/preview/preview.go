// Package preview loads a file and turns it into text for the right-hand pane:
// Markdown rendered for reading, anything else as plain text.
package preview

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"

	"github.com/rh1gmus/project-ICMMon/internal/icm"
)

// DefaultMaxBytes is how much of a file is read for the preview.
const DefaultMaxBytes = 2 << 20 // 2 MiB

// Content is a loaded file.
type Content struct {
	Path      string
	Body      []byte
	Size      int64
	ModTime   time.Time
	Binary    bool
	Truncated bool
	IsDir     bool
}

// Load reads up to maxBytes of path.
func Load(path string, maxBytes int64) (Content, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	c := Content{Path: path}
	st, err := os.Stat(path)
	if err != nil {
		return c, err
	}
	c.Size, c.ModTime, c.IsDir = st.Size(), st.ModTime(), st.IsDir()
	if c.IsDir {
		return c, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return c, err
	}
	if int64(len(body)) > maxBytes {
		body = body[:maxBytes]
		c.Truncated = true
	}
	c.Body = body
	c.Binary = IsBinary(body)
	return c, nil
}

// IsBinary guesses whether b is not text: a NUL byte in the first 8 KiB, or
// mostly invalid UTF-8.
func IsBinary(b []byte) bool {
	head := b
	if len(head) > 8192 {
		head = head[:8192]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	if utf8.Valid(head) {
		return false
	}
	bad := 0
	for len(head) > 0 {
		r, size := utf8.DecodeRune(head)
		if r == utf8.RuneError && size == 1 {
			bad++
		}
		head = head[size:]
	}
	return bad > 16
}

// Options control rendering.
type Options struct {
	Width int    // wrap width in cells
	Style string // glamour style: "dark", "light", "notty", "ascii", "dracula", ...
	// Styles, when set, replaces Style with custom colours (ICMMon's themes).
	Styles *ansi.StyleConfig
	Raw    bool // show Markdown source instead of rendering it
}

// Render turns loaded content into display text.
func Render(c Content, opt Options) (string, error) {
	switch {
	case c.IsDir:
		return "", nil
	case c.Binary:
		return fmt.Sprintf("(binary file, %s, not shown)", HumanSize(c.Size)), nil
	case len(c.Body) == 0:
		return "(empty file)", nil
	}
	text := strings.ReplaceAll(string(c.Body), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")
	var out string
	if !opt.Raw && icm.IsMarkdown(c.Path) {
		r, err := renderMarkdown([]byte(text), opt.Width, opt.Style, opt.Styles)
		if err != nil {
			out = text // fall back to the source
		} else {
			out = r
		}
	} else {
		out = text
	}
	if c.Truncated {
		out += fmt.Sprintf("\n\n(showing the first %s of %s)", HumanSize(int64(len(c.Body))), HumanSize(c.Size))
	}
	return out, nil
}

// RenderMarkdown renders Markdown for the terminal. YAML frontmatter, which
// ICM uses for labels, is shown as a yaml code block instead of being
// mistaken for a heading.
func RenderMarkdown(body []byte, width int, style string) (string, error) {
	return renderMarkdown(body, width, style, nil)
}

func renderMarkdown(body []byte, width int, style string, custom *ansi.StyleConfig) (string, error) {
	if width < 20 {
		width = 20
	}
	if style == "" {
		style = "dark"
	}
	fm, rest := icm.SplitFrontmatter(body)
	src := rest
	if fm != nil {
		var b bytes.Buffer
		b.WriteString("```yaml\n")
		b.Write(fm)
		if len(fm) > 0 && fm[len(fm)-1] != '\n' {
			b.WriteByte('\n')
		}
		b.WriteString("```\n\n")
		b.Write(rest)
		src = b.Bytes()
	}
	look := glamour.WithStandardStyle(style)
	if custom != nil {
		// Custom (theme) colours are exact hex values; keep them exact in code
		// blocks too instead of rounding to the 256-colour palette.
		look = glamour.WithOptions(glamour.WithStyles(*custom), glamour.WithChromaFormatter("terminal16m"))
	}
	r, err := glamour.NewTermRenderer(
		look,
		glamour.WithWordWrap(width),
		glamour.WithPreservedNewLines(),
	)
	if err != nil {
		return "", err
	}
	out, err := r.RenderBytes(src)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\n") + "\n", nil
}

// HumanSize formats a byte count.
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Ago formats how long ago t was, compactly ("now", "45s", "3m", "2h", "5d").
func Ago(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 2*time.Second:
		return "now"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.Format("2006-01")
	}
}

// Ext returns the lower-case extension without the dot.
func Ext(path string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
}
