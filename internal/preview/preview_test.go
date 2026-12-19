package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func writeFile(t *testing.T, name string, body []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadTruncates(t *testing.T) {
	p := writeFile(t, "big.txt", []byte(strings.Repeat("a", 100)))
	c, err := Load(p, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Truncated || len(c.Body) != 10 || c.Size != 100 {
		t.Fatalf("Load = truncated %v len %d size %d", c.Truncated, len(c.Body), c.Size)
	}
	out, _ := Render(c, Options{Width: 80})
	if !strings.Contains(out, "showing the first 10 B of 100 B") {
		t.Fatalf("no truncation note: %q", out)
	}
}

func TestBinary(t *testing.T) {
	if !IsBinary([]byte{'a', 0, 'b'}) {
		t.Fatal("NUL byte not seen as binary")
	}
	if IsBinary([]byte("plain text ✓ ünïcode")) {
		t.Fatal("UTF-8 text seen as binary")
	}
	p := writeFile(t, "x.bin", []byte{0x89, 'P', 'N', 'G', 0, 0, 1})
	c, _ := Load(p, 0)
	out, _ := Render(c, Options{Width: 80})
	if !strings.Contains(out, "binary file") {
		t.Fatalf("binary render = %q", out)
	}
}

func TestRenderMarkdown(t *testing.T) {
	md := "---\ntype: reference\n---\n# Plan\n\n- [x] done\n- [ ] todo\n\n| A | B |\n|---|---|\n| 1 | 2 |\n"
	p := writeFile(t, "plan.md", []byte(md))
	c, _ := Load(p, 0)

	out, err := Render(c, Options{Width: 60, Style: "notty"})
	if err != nil {
		t.Fatal(err)
	}
	plain := ansi.Strip(out)
	for _, want := range []string{"Plan", "done", "todo", "type: reference"} {
		if !strings.Contains(plain, want) {
			t.Errorf("rendered output lacks %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "| A | B |") {
		t.Errorf("table was not rendered:\n%s", plain)
	}
	if strings.Contains(plain, "- [x]") {
		t.Errorf("task list was not rendered:\n%s", plain)
	}

	raw, _ := Render(c, Options{Width: 60, Raw: true})
	if !strings.HasPrefix(raw, "---\ntype: reference") || !strings.Contains(raw, "# Plan") {
		t.Errorf("raw mode changed the text: %q", raw)
	}
}

func TestRenderWrapsToWidth(t *testing.T) {
	long := strings.Repeat("word ", 60)
	out, err := RenderMarkdown([]byte(long), 40, "dark")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(out, "\n") {
		if w := ansi.StringWidth(line); w > 40 {
			t.Fatalf("line wider than 40 cells (%d): %q", w, ansi.Strip(line))
		}
	}
}

func TestRenderPlainAndEmpty(t *testing.T) {
	p := writeFile(t, "a.py", []byte("def f():\r\n\treturn 1\r\n"))
	c, _ := Load(p, 0)
	out, _ := Render(c, Options{Width: 80})
	if out != "def f():\n    return 1\n" {
		t.Fatalf("plain render = %q", out)
	}
	e := writeFile(t, "e.md", nil)
	c, _ = Load(e, 0)
	if out, _ := Render(c, Options{}); out != "(empty file)" {
		t.Fatalf("empty render = %q", out)
	}
}

func TestHumanSizeAndAgo(t *testing.T) {
	if HumanSize(512) != "512 B" || HumanSize(3482) != "3.4 KiB" || HumanSize(5<<20) != "5.0 MiB" {
		t.Fatalf("HumanSize: %s %s %s", HumanSize(512), HumanSize(3482), HumanSize(5<<20))
	}
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	cases := map[time.Duration]string{
		0: "now", 12 * time.Second: "12s", 5 * time.Minute: "5m", 3 * time.Hour: "3h", 72 * time.Hour: "3d",
	}
	for d, want := range cases {
		if got := Ago(now.Add(-d), now); got != want {
			t.Errorf("Ago(%v) = %q, want %q", d, got, want)
		}
	}
	if got := Ago(now.AddDate(-2, 0, 0), now); got != "2024-12" {
		t.Errorf("Ago(2 years) = %q", got)
	}
}
