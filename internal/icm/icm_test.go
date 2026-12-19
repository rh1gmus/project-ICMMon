package icm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStage(t *testing.T) {
	cases := []struct {
		in   string
		ok   bool
		num  int
		name string
	}{
		{"01_research", true, 1, "research"},
		{"10_final-review", true, 10, "final-review"},
		{"001_x", true, 1, "x"},
		{"1_research", false, 0, ""}, // one digit is not the ICM pattern
		{"research", false, 0, ""},
		{"01-research", false, 0, ""},
		{"01_", false, 0, ""},
	}
	for _, c := range cases {
		s, ok := ParseStage(c.in)
		if ok != c.ok || s.Num != c.num || s.Name != c.name {
			t.Errorf("ParseStage(%q) = %+v, %v; want %d %q %v", c.in, s, ok, c.num, c.name, c.ok)
		}
	}
}

func TestClassify(t *testing.T) {
	dirs := map[string]Kind{
		"_shared": KindMeta, "_tools": KindMeta, "_archive": KindMeta,
		"02_script": KindStage, "output": KindOutput, "references": KindReferences, "notes": KindPlain,
	}
	for n, want := range dirs {
		if got := ClassifyDir(n); got != want {
			t.Errorf("ClassifyDir(%q) = %v, want %v", n, got, want)
		}
	}
	files := map[string]Kind{
		"AGENTS.md": KindEntry, "CONTEXT.md": KindContract, "check.md": KindCheck, "CHECK.md": KindCheck,
		"_index.md": KindIndex, "CLAUDE.md": KindPointer, "GEMINI.md": KindPointer, "notes.md": KindPlain,
		"context.md": KindPlain, // ICM names the contract in capitals
	}
	for n, want := range files {
		if got := ClassifyFile(n); got != want {
			t.Errorf("ClassifyFile(%q) = %v, want %v", n, got, want)
		}
	}
}

func TestParseCheck(t *testing.T) {
	cases := []struct {
		in     string
		state  CheckState
		reason string
	}{
		{"pass\n", CheckPass, ""},
		{"PASS", CheckPass, ""},
		{"\n\n  pass  \nmore lines", CheckPass, ""},
		{"fail: missing source links\n", CheckFail, "missing source links"},
		{"FAIL:too long", CheckFail, "too long"},
		{"fail", CheckFail, ""},
		{"# Check\npass", CheckUnknown, ""},
		{"", CheckUnknown, ""},
		{"passed with notes", CheckUnknown, ""},
	}
	for _, c := range cases {
		s, r := ParseCheck([]byte(c.in))
		if s != c.state || r != c.reason {
			t.Errorf("ParseCheck(%q) = %v %q, want %v %q", c.in, s, r, c.state, c.reason)
		}
	}
}

func TestReadCheckMissing(t *testing.T) {
	if s, _ := ReadCheck(filepath.Join(t.TempDir(), "check.md")); s != CheckNone {
		t.Fatalf("missing check.md = %v, want none", s)
	}
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetect(t *testing.T) {
	// AGENTS.md alone makes a workspace.
	a := t.TempDir()
	write(t, filepath.Join(a, "AGENTS.md"), "# x")
	write(t, filepath.Join(a, "CLAUDE.md"), "@AGENTS.md")
	info := Detect(a)
	if !info.IsWorkspace || !info.HasEntry || len(info.Pointers) != 1 || info.Pointers[0] != "CLAUDE.md" {
		t.Fatalf("Detect with AGENTS.md = %+v", info)
	}

	// CONTEXT.md plus a stage folder also counts.
	b := t.TempDir()
	write(t, filepath.Join(b, "CONTEXT.md"), "# x")
	write(t, filepath.Join(b, "01_research", "CONTEXT.md"), "# y")
	if info := Detect(b); !info.IsWorkspace || info.HasEntry || !info.HasContext {
		t.Fatalf("Detect with CONTEXT.md + stage = %+v", info)
	}

	// A plain folder does not.
	c := t.TempDir()
	write(t, filepath.Join(c, "README.md"), "# x")
	if Detect(c).IsWorkspace {
		t.Fatal("plain folder detected as a workspace")
	}

	// The sample workspace shipped in the repo is one.
	if !Detect(filepath.Join("..", "..", "examples", "sample-workspace")).IsWorkspace {
		t.Fatal("examples/sample-workspace not detected")
	}
}

func TestFrontmatterAndTitle(t *testing.T) {
	body := []byte("---\ntype: reference\ntags: [a, b]\n---\n# Voice - how drafts sound\n\ntext\n")
	fm, rest := SplitFrontmatter(body)
	if string(fm) != "type: reference\ntags: [a, b]\n" {
		t.Fatalf("frontmatter = %q", fm)
	}
	if string(rest) != "# Voice - how drafts sound\n\ntext\n" {
		t.Fatalf("rest = %q", rest)
	}
	if got := Title(body); got != "Voice - how drafts sound" {
		t.Fatalf("Title = %q", got)
	}

	crlf := []byte("---\r\na: 1\r\n---\r\n# T\r\n")
	if fm, _ := SplitFrontmatter(crlf); fm == nil {
		t.Fatal("CRLF frontmatter not found")
	}
	// An unclosed block is not frontmatter.
	open := []byte("---\na: 1\n# T\n")
	if fm, rest := SplitFrontmatter(open); fm != nil || string(rest) != string(open) {
		t.Fatal("unclosed frontmatter was split")
	}
	if Title([]byte("no heading here\n## second level\n")) != "" {
		t.Fatal("Title found a heading where there is no # heading")
	}
}

func TestIsMarkdown(t *testing.T) {
	for _, n := range []string{"a.md", "B.MD", "c.markdown"} {
		if !IsMarkdown(n) {
			t.Errorf("%s should be Markdown", n)
		}
	}
	for _, n := range []string{"a.txt", "md", "a.mdx.json"} {
		if IsMarkdown(n) {
			t.Errorf("%s should not be Markdown", n)
		}
	}
}
