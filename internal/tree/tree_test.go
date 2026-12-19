package tree

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rh1gmus/project-ICMMon/internal/icm"
)

var base = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// mk writes a file and sets its write time to base+minutes.
func mk(t *testing.T, root, rel, body string, minutes int) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := base.Add(time.Duration(minutes) * time.Minute)
	if err := os.Chtimes(p, ts, ts); err != nil {
		t.Fatal(err)
	}
}

// workspace builds a small ICM tree. Folder times are set old so only file
// times count.
func workspace(t *testing.T) string {
	t.Helper()
	r := t.TempDir()
	mk(t, r, "AGENTS.md", "# entry", 1)
	mk(t, r, "CLAUDE.md", "@AGENTS.md", 1)
	mk(t, r, "CONTEXT.md", "# pipeline", 2)
	mk(t, r, "zeta.txt", strings.Repeat("z", 500), 3)
	mk(t, r, "_shared/voice.md", "# voice", 4)
	mk(t, r, "01_research/CONTEXT.md", "# c", 5)
	mk(t, r, "01_research/output/research.md", "# r", 30)
	mk(t, r, "01_research/output/check.md", "pass\n", 31)
	mk(t, r, "02_draft/CONTEXT.md", "# c", 6)
	mk(t, r, "02_draft/output/draft.md", strings.Repeat("d", 2000), 10)
	mk(t, r, "02_draft/check.md", "fail: too long\n", 11)
	mk(t, r, "10_publish/notes.json", "{}", 7)
	mk(t, r, ".git/HEAD", "ref", 99)
	mk(t, r, ".hidden/x.md", "x", 98)
	old := base.Add(-time.Hour)
	_ = filepath.Walk(r, func(p string, info os.FileInfo, err error) error {
		if err == nil && info.IsDir() {
			_ = os.Chtimes(p, old, old)
		}
		return nil
	})
	return r
}

func names(ns []*Node) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Name)
	}
	return out
}

func TestScanAnnotates(t *testing.T) {
	r := workspace(t)
	res, err := Scan(r, Options{Ignore: DefaultIgnore})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 12 || res.Dirs != 6 {
		t.Fatalf("files=%d dirs=%d, want 12 and 6", res.Files, res.Dirs)
	}
	if res.Stages != 3 || res.Passes != 1 || res.Fails != 1 {
		t.Fatalf("stages=%d passes=%d fails=%d", res.Stages, res.Passes, res.Fails)
	}
	if Find(res.Root, ".git") != nil || Find(res.Root, ".hidden") != nil {
		t.Fatal(".git or dot folder was scanned")
	}

	research := Find(res.Root, "01_research")
	if research.Kind != icm.KindStage || research.Stage.Num != 1 || !research.HasContract {
		t.Fatalf("01_research = %+v", research)
	}
	if research.Check != icm.CheckPass {
		t.Fatalf("01_research check = %v, want pass rolled up from output/", research.Check)
	}
	draft := Find(res.Root, "02_draft")
	if draft.Check != icm.CheckFail || draft.CheckReason != "too long" {
		t.Fatalf("02_draft check = %v %q", draft.Check, draft.CheckReason)
	}
	if pub := Find(res.Root, "10_publish"); pub.HasContract {
		t.Fatal("10_publish has no CONTEXT.md")
	}
	if !research.Latest.Equal(base.Add(31 * time.Minute)) {
		t.Fatalf("01_research Latest = %v", research.Latest)
	}
	if !res.Root.Latest.Equal(base.Add(31 * time.Minute)) {
		t.Fatalf("root Latest = %v", res.Root.Latest)
	}
	if draft.Total != 2000+int64(len("# c")+len("fail: too long\n")) {
		t.Fatalf("02_draft Total = %d", draft.Total)
	}
	if n := Find(res.Root, "CLAUDE.md"); n.Kind != icm.KindPointer {
		t.Fatalf("CLAUDE.md kind = %v", n.Kind)
	}
	if n := Find(res.Root, "01_research/output/research.md"); n == nil || n.Rel != "01_research/output/research.md" {
		t.Fatal("Find by nested Rel failed")
	}
}

func TestScanHiddenAndLimit(t *testing.T) {
	r := workspace(t)
	res, _ := Scan(r, Options{Ignore: DefaultIgnore, ShowHidden: true})
	if Find(res.Root, ".hidden/x.md") == nil {
		t.Fatal("ShowHidden did not include .hidden")
	}
	if Find(res.Root, ".git") != nil {
		t.Fatal(".git should stay ignored even with ShowHidden")
	}
	res, _ = Scan(r, Options{Ignore: DefaultIgnore, MaxEntries: 3})
	if !res.Truncated {
		t.Fatal("MaxEntries did not truncate")
	}
}

func TestSortName(t *testing.T) {
	res, _ := Scan(workspace(t), Options{Ignore: DefaultIgnore})
	Sort(res.Root, SortName)
	got := names(res.Root.Children)
	want := []string{"_shared", "01_research", "02_draft", "10_publish", "AGENTS.md", "CONTEXT.md", "CLAUDE.md", "zeta.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("name order = %v\nwant %v", got, want)
	}
}

func TestSortRecent(t *testing.T) {
	res, _ := Scan(workspace(t), Options{Ignore: DefaultIgnore})
	Sort(res.Root, SortRecent)
	got := names(res.Root.Children)
	want := []string{"01_research", "02_draft", "10_publish", "_shared", "zeta.txt", "CONTEXT.md", "AGENTS.md", "CLAUDE.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recent order = %v\nwant %v", got, want)
	}
	out := names(Find(res.Root, "01_research/output").Children)
	if !reflect.DeepEqual(out, []string{"check.md", "research.md"}) {
		t.Fatalf("nested recent order = %v", out)
	}
}

func TestSortSizeAndType(t *testing.T) {
	res, _ := Scan(workspace(t), Options{Ignore: DefaultIgnore})
	Sort(res.Root, SortSize)
	if got := names(res.Root.Children)[:2]; !reflect.DeepEqual(got, []string{"02_draft", "zeta.txt"}) {
		t.Fatalf("size order starts %v", got)
	}
	Sort(res.Root, SortType)
	got := names(res.Root.Children)
	// Folders first, then .md files, then .txt.
	if got[0] != "_shared" || got[len(got)-1] != "zeta.txt" {
		t.Fatalf("type order = %v", got)
	}
}

func TestParseSortMode(t *testing.T) {
	for _, m := range SortModes {
		if got, ok := ParseSortMode(strings.ToUpper(m.String())); !ok || got != m {
			t.Fatalf("ParseSortMode(%s) = %v %v", m, got, ok)
		}
	}
	if _, ok := ParseSortMode("bogus"); ok {
		t.Fatal("bogus sort accepted")
	}
}

func TestFlattenAndFiles(t *testing.T) {
	res, _ := Scan(workspace(t), Options{Ignore: DefaultIgnore})
	Sort(res.Root, SortName)
	rows := Flatten(res.Root, map[string]bool{"01_research": true})
	var rels []string
	for _, r := range rows {
		rels = append(rels, r.Node.Rel)
	}
	want := []string{"_shared", "01_research", "01_research/output", "01_research/CONTEXT.md", "02_draft", "10_publish",
		"AGENTS.md", "CONTEXT.md", "CLAUDE.md", "zeta.txt"}
	if !reflect.DeepEqual(rels, want) {
		t.Fatalf("Flatten = %v\nwant %v", rels, want)
	}
	if rows[2].Depth != 1 {
		t.Fatalf("depth of nested row = %d", rows[2].Depth)
	}

	files := Files(res.Root)
	if len(files) != 12 || files[0].Node.Rel != "01_research/output/check.md" || files[1].Node.Rel != "01_research/output/research.md" {
		t.Fatalf("Files newest first = %v, %v", files[0].Node.Rel, files[1].Node.Rel)
	}
	if n := Newest(res.Root); n.Rel != "01_research/output/check.md" {
		t.Fatalf("Newest = %s", n.Rel)
	}
}

func TestFilter(t *testing.T) {
	res, _ := Scan(workspace(t), Options{Ignore: DefaultIgnore})
	Sort(res.Root, SortName)
	if Filter(res.Root, "  ") != nil {
		t.Fatal("blank filter should be nil")
	}
	keep := Filter(res.Root, "DRAFT")
	rows := FlattenFiltered(res.Root, nil, keep)
	var rels []string
	for _, r := range rows {
		rels = append(rels, r.Node.Rel)
	}
	want := []string{"02_draft", "02_draft/output", "02_draft/output/draft.md"}
	if !reflect.DeepEqual(rels, want) {
		t.Fatalf("filtered rows = %v\nwant %v", rels, want)
	}
}

func TestNaturalLess(t *testing.T) {
	cases := [][2]string{
		{"2_b", "10_a"}, {"01_a", "02_a"}, {"a", "B"}, {"file2", "file10"}, {"x", "x1"},
	}
	for _, c := range cases {
		if !NaturalLess(c[0], c[1]) || NaturalLess(c[1], c[0]) {
			t.Errorf("NaturalLess(%q, %q) wrong", c[0], c[1])
		}
	}
}

func TestAncestors(t *testing.T) {
	if got := Ancestors("a/b/c.md"); !reflect.DeepEqual(got, []string{"a", "a/b"}) {
		t.Fatalf("Ancestors = %v", got)
	}
	if got := Ancestors("top.md"); len(got) != 0 {
		t.Fatalf("Ancestors(top) = %v", got)
	}
}
