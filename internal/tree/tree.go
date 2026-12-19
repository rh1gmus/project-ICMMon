// Package tree scans a directory into an in-memory tree annotated with ICM
// roles, and orders and flattens it for display.
package tree

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/rh1gmus/project-ICMMon/internal/icm"
)

// Node is one file or folder.
type Node struct {
	Name    string
	Path    string // absolute
	Rel     string // relative to the scan root, "." for the root, always with "/"
	IsDir   bool
	Size    int64
	ModTime time.Time
	// Latest is the newest write time of this node and everything under it.
	// For a file it equals ModTime.
	Latest time.Time
	// Total is the size of this file, or of every file under this folder.
	Total int64

	Kind  icm.Kind
	Stage icm.Stage // set when Kind == icm.KindStage

	// For folders: whether a CONTEXT.md contract sits directly inside, and the
	// verdict of a check.md anywhere directly inside it or in its output/ folder.
	HasContract bool
	Check       icm.CheckState
	CheckReason string

	Parent   *Node
	Children []*Node
}

// Options control a scan.
type Options struct {
	// Ignore lists names (not paths) to skip entirely, such as ".git".
	Ignore []string
	// ShowHidden includes names starting with "." (other than ignored ones).
	ShowHidden bool
	// MaxEntries stops the scan after this many nodes (0 = no limit), so a
	// mistaken run in a huge folder stays responsive.
	MaxEntries int
}

// DefaultIgnore is skipped unless the caller passes its own list.
var DefaultIgnore = []string{".git", "node_modules", "__pycache__", ".venv", "venv", ".DS_Store", "Thumbs.db", ".idea", ".vscode"}

// Result is a scanned tree plus counts gathered on the way.
type Result struct {
	Root      *Node
	Files     int
	Dirs      int
	Stages    int
	Passes    int
	Fails     int
	Truncated bool // MaxEntries was reached
}

// Scan walks root and builds the tree.
func Scan(root string, opt Options) (*Result, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	ignore := map[string]bool{}
	for _, n := range opt.Ignore {
		ignore[n] = true
	}
	res := &Result{}
	top := &Node{
		Name:    filepath.Base(abs),
		Path:    abs,
		Rel:     ".",
		IsDir:   st.IsDir(),
		ModTime: st.ModTime(),
		Latest:  st.ModTime(),
		Total:   st.Size(),
		Kind:    icm.KindPlain,
	}
	res.Root = top
	if !top.IsDir {
		return res, nil
	}
	count := 0
	var walk func(n *Node)
	walk = func(n *Node) {
		entries, err := os.ReadDir(n.Path)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if ignore[name] {
				continue
			}
			if !opt.ShowHidden && strings.HasPrefix(name, ".") {
				continue
			}
			if opt.MaxEntries > 0 && count >= opt.MaxEntries {
				res.Truncated = true
				return
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			// Follow a symlink only to learn whether it is a folder; do not
			// descend into linked folders, to avoid loops.
			isDir := e.IsDir()
			linked := false
			if info.Mode()&fs.ModeSymlink != 0 {
				if t, err := os.Stat(filepath.Join(n.Path, name)); err == nil {
					isDir = t.IsDir()
					info = t
					linked = true
				}
			}
			c := &Node{
				Name:    name,
				Path:    filepath.Join(n.Path, name),
				IsDir:   isDir,
				Size:    info.Size(),
				ModTime: info.ModTime(),
				Latest:  info.ModTime(),
				Parent:  n,
			}
			if !isDir {
				c.Total = info.Size()
			}
			if n.Rel == "." {
				c.Rel = name
			} else {
				c.Rel = n.Rel + "/" + name
			}
			count++
			if isDir {
				res.Dirs++
				c.Kind = icm.ClassifyDir(name)
				if c.Kind == icm.KindStage {
					c.Stage, _ = icm.ParseStage(name)
					res.Stages++
				}
				if !linked {
					walk(c)
				}
			} else {
				res.Files++
				c.Kind = icm.ClassifyFile(name)
				switch c.Kind {
				case icm.KindContract:
					n.HasContract = true
				case icm.KindCheck:
					c.Check, c.CheckReason = icm.ReadCheck(c.Path)
				}
			}
			n.Children = append(n.Children, c)
		}
		// Roll up Latest and the check verdict.
		if n.IsDir {
			n.Total = 0
		}
		for _, c := range n.Children {
			n.Total += c.Total
			if c.Latest.After(n.Latest) {
				n.Latest = c.Latest
			}
			switch {
			case !c.IsDir && c.Kind == icm.KindCheck:
				mergeCheck(n, c.Check, c.CheckReason)
			case c.IsDir && c.Kind == icm.KindOutput && c.Check != icm.CheckNone:
				// A stage's verdict usually sits in its output/ folder.
				mergeCheck(n, c.Check, c.CheckReason)
			}
		}
	}
	top.Total = 0
	walk(top)
	countChecks(top, res)
	return res, nil
}

// mergeCheck keeps the worst verdict: fail > unknown > pass > none.
func mergeCheck(n *Node, s icm.CheckState, reason string) {
	rank := func(s icm.CheckState) int {
		switch s {
		case icm.CheckFail:
			return 3
		case icm.CheckUnknown:
			return 2
		case icm.CheckPass:
			return 1
		}
		return 0
	}
	if rank(s) > rank(n.Check) {
		n.Check, n.CheckReason = s, reason
	}
}

func countChecks(n *Node, res *Result) {
	for _, c := range n.Children {
		if !c.IsDir && c.Kind == icm.KindCheck {
			switch c.Check {
			case icm.CheckPass:
				res.Passes++
			case icm.CheckFail:
				res.Fails++
			}
		}
		if c.IsDir {
			countChecks(c, res)
		}
	}
}

// SortMode is the order of siblings.
type SortMode int

const (
	// SortName is ICM order: underscore folders first, then folders, then
	// files, each in natural order (02 before 10).
	SortName SortMode = iota
	// SortRecent puts the most recently written entry first. A folder counts
	// as written when anything inside it was.
	SortRecent
	// SortSize puts the largest entry first; a folder's size is everything
	// under it.
	SortSize
	// SortType groups files by extension, folders first.
	SortType
)

// SortModes lists every mode in menu order.
var SortModes = []SortMode{SortName, SortRecent, SortSize, SortType}

func (m SortMode) String() string {
	switch m {
	case SortRecent:
		return "recent"
	case SortSize:
		return "size"
	case SortType:
		return "type"
	}
	return "name"
}

// Label is the mode's name for people.
func (m SortMode) Label() string {
	switch m {
	case SortRecent:
		return "Most recent"
	case SortSize:
		return "Size"
	case SortType:
		return "Type"
	}
	return "Name"
}

// ParseSortMode accepts name, recent, size or type.
func ParseSortMode(s string) (SortMode, bool) {
	for _, m := range SortModes {
		if strings.EqualFold(s, m.String()) {
			return m, true
		}
	}
	return SortName, false
}

// Sort orders every node's children in place.
func Sort(n *Node, mode SortMode) {
	if n == nil {
		return
	}
	less := lessName
	switch mode {
	case SortRecent:
		less = lessRecent
	case SortSize:
		less = lessSize
	case SortType:
		less = lessType
	}
	sort.SliceStable(n.Children, func(i, j int) bool { return less(n.Children[i], n.Children[j]) })
	for _, c := range n.Children {
		if c.IsDir {
			Sort(c, mode)
		}
	}
}

func group(n *Node) int {
	switch {
	case n.IsDir && n.Kind == icm.KindMeta:
		return 0
	case !n.IsDir && (n.Kind == icm.KindEntry || n.Kind == icm.KindContract):
		// Routing files are what you read first; keep them on top of files.
		return 2
	case n.IsDir:
		return 1
	default:
		return 3
	}
}

func lessName(a, b *Node) bool {
	ga, gb := group(a), group(b)
	if ga != gb {
		return ga < gb
	}
	if ga == 2 && a.Kind != b.Kind {
		return a.Kind == icm.KindEntry
	}
	return NaturalLess(a.Name, b.Name)
}

func lessRecent(a, b *Node) bool {
	if !a.Latest.Equal(b.Latest) {
		return a.Latest.After(b.Latest)
	}
	return lessName(a, b)
}

func lessSize(a, b *Node) bool {
	if a.Total != b.Total {
		return a.Total > b.Total
	}
	return lessName(a, b)
}

func lessType(a, b *Node) bool {
	if a.IsDir != b.IsDir {
		return a.IsDir
	}
	if !a.IsDir {
		ea := strings.ToLower(filepath.Ext(a.Name))
		eb := strings.ToLower(filepath.Ext(b.Name))
		if ea != eb {
			return ea < eb
		}
	}
	return lessName(a, b)
}

// NaturalLess compares names case-insensitively with digit runs compared as
// numbers, so "2_b" sorts before "10_a".
func NaturalLess(a, b string) bool {
	ar, br := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ar) && j < len(br) {
		if unicode.IsDigit(ar[i]) && unicode.IsDigit(br[j]) {
			si := i
			for i < len(ar) && unicode.IsDigit(ar[i]) {
				i++
			}
			sj := j
			for j < len(br) && unicode.IsDigit(br[j]) {
				j++
			}
			na := strings.TrimLeft(string(ar[si:i]), "0")
			nb := strings.TrimLeft(string(br[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ar[i] != br[j] {
			return ar[i] < br[j]
		}
		i++
		j++
	}
	if len(ar)-i != len(br)-j {
		return len(ar)-i < len(br)-j
	}
	return a < b
}

// Row is one visible line of the tree.
type Row struct {
	Node  *Node
	Depth int
}

// Flatten lists the visible rows under root (root itself excluded), descending
// into folders whose Rel is in expanded.
func Flatten(root *Node, expanded map[string]bool) []Row {
	var rows []Row
	var add func(n *Node, depth int)
	add = func(n *Node, depth int) {
		for _, c := range n.Children {
			rows = append(rows, Row{Node: c, Depth: depth})
			if c.IsDir && expanded[c.Rel] {
				add(c, depth+1)
			}
		}
	}
	if root != nil {
		add(root, 0)
	}
	return rows
}

// Files lists every file under root, newest write first: the flat "what
// changed" view.
func Files(root *Node) []Row {
	var rows []Row
	var add func(n *Node)
	add = func(n *Node) {
		for _, c := range n.Children {
			if c.IsDir {
				add(c)
			} else {
				rows = append(rows, Row{Node: c})
			}
		}
	}
	if root != nil {
		add(root)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].Node, rows[j].Node
		if !a.ModTime.Equal(b.ModTime) {
			return a.ModTime.After(b.ModTime)
		}
		return a.Rel < b.Rel
	})
	return rows
}

// Find returns the node at rel ("a/b/c.md"), or nil.
func Find(root *Node, rel string) *Node {
	if root == nil {
		return nil
	}
	if rel == "." || rel == "" {
		return root
	}
	n := root
	for _, part := range strings.Split(rel, "/") {
		var next *Node
		for _, c := range n.Children {
			if c.Name == part {
				next = c
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// Newest returns the most recently written file under root, or nil.
func Newest(root *Node) *Node {
	var best *Node
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if c.IsDir {
				walk(c)
				continue
			}
			if best == nil || c.ModTime.After(best.ModTime) {
				best = c
			}
		}
	}
	if root != nil {
		walk(root)
	}
	return best
}

// Ancestors returns the Rel of every folder above rel, nearest last
// ("a", "a/b" for "a/b/c.md").
func Ancestors(rel string) []string {
	parts := strings.Split(rel, "/")
	var out []string
	for i := 1; i < len(parts); i++ {
		out = append(out, strings.Join(parts[:i], "/"))
	}
	return out
}

// Filter returns the Rel of every node whose name contains query (ignoring
// case), plus every folder above one, so a filtered tree keeps its shape.
// An empty query returns nil, meaning "no filter".
func Filter(root *Node, query string) map[string]bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || root == nil {
		return nil
	}
	keep := map[string]bool{}
	var walk func(n *Node) bool
	walk = func(n *Node) bool {
		hit := false
		for _, c := range n.Children {
			sub := false
			if c.IsDir {
				sub = walk(c)
			}
			if sub || strings.Contains(strings.ToLower(c.Name), q) {
				keep[c.Rel] = true
				hit = true
			}
		}
		return hit
	}
	walk(root)
	return keep
}

// FlattenFiltered is Flatten limited to the nodes in keep. Folders that hold a
// match are opened whatever expanded says, so every match is visible.
func FlattenFiltered(root *Node, expanded, keep map[string]bool) []Row {
	if keep == nil {
		return Flatten(root, expanded)
	}
	var rows []Row
	var add func(n *Node, depth int)
	add = func(n *Node, depth int) {
		for _, c := range n.Children {
			if !keep[c.Rel] {
				continue
			}
			rows = append(rows, Row{Node: c, Depth: depth})
			if c.IsDir {
				add(c, depth+1)
			}
		}
	}
	if root != nil {
		add(root, 0)
	}
	return rows
}
