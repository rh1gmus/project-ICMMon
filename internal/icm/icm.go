// Package icm knows the naming conventions of an ICM (Interpretable Context
// Methodology) workspace, as described by the icm-architect skill
// (https://github.com/RinDig/icm-architect) and the ICM paper (arXiv:2603.16021).
//
// The conventions it recognises:
//
//   - AGENTS.md at the root is the entry file. CLAUDE.md, GEMINI.md and similar
//     files are one-line pointers to it.
//   - Stage folders are numbered: NN_kebab-name (01_research, 02_script).
//   - Every working folder has a CONTEXT.md contract.
//   - Underscore folders (_shared, _templates, _tools, _meta, _archive) are about
//     the workspace, not part of the work, and sort to the top.
//   - output/ holds a stage's run artifacts; references/ holds stable material.
//   - A check that isn't a person writes check.md beside the output; its first
//     line is "pass" or "fail: <why>".
//   - Generated indexes are named _index.md.
//
// Nothing here requires a directory to be an ICM workspace: every function
// degrades to "plain" for names it does not recognise.
package icm

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Kind is the ICM role a file or folder plays, judged from its name.
type Kind int

const (
	KindPlain      Kind = iota
	KindStage           // NN_name folder
	KindMeta            // _underscore folder (factory, tools, templates, archive)
	KindOutput          // output/ folder
	KindReferences      // references/ folder
	KindEntry           // AGENTS.md
	KindPointer         // CLAUDE.md, GEMINI.md and other pointers to AGENTS.md
	KindContract        // CONTEXT.md
	KindCheck           // check.md
	KindIndex           // _index.md (generated)
)

func (k Kind) String() string {
	switch k {
	case KindStage:
		return "stage"
	case KindMeta:
		return "meta"
	case KindOutput:
		return "output"
	case KindReferences:
		return "references"
	case KindEntry:
		return "entry"
	case KindPointer:
		return "pointer"
	case KindContract:
		return "contract"
	case KindCheck:
		return "check"
	case KindIndex:
		return "index"
	default:
		return "plain"
	}
}

// Entry, contract and check file names.
const (
	EntryFile    = "AGENTS.md"
	ContractFile = "CONTEXT.md"
	CheckFile    = "check.md"
	IndexFile    = "_index.md"
)

// pointerFiles are the names other agents read in place of AGENTS.md.
var pointerFiles = map[string]bool{
	"CLAUDE.md":    true,
	"GEMINI.md":    true,
	".cursorrules": true,
	"COPILOT.md":   true,
}

var stageRe = regexp.MustCompile(`^(\d{2,})_(.+)$`)

// Stage is a parsed stage folder name.
type Stage struct {
	Num  int
	Name string
}

// ParseStage reports whether name is a stage folder name (NN_name) and, if so,
// its number and the rest of the name.
func ParseStage(name string) (Stage, bool) {
	m := stageRe.FindStringSubmatch(name)
	if m == nil {
		return Stage{}, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return Stage{}, false
	}
	return Stage{Num: n, Name: m[2]}, true
}

// ClassifyDir returns the ICM kind of a folder from its name.
func ClassifyDir(name string) Kind {
	switch {
	case strings.HasPrefix(name, "_"):
		return KindMeta
	case name == "output":
		return KindOutput
	case name == "references":
		return KindReferences
	}
	if _, ok := ParseStage(name); ok {
		return KindStage
	}
	return KindPlain
}

// ClassifyFile returns the ICM kind of a file from its name.
func ClassifyFile(name string) Kind {
	switch {
	case name == EntryFile:
		return KindEntry
	case name == ContractFile:
		return KindContract
	case strings.EqualFold(name, CheckFile):
		return KindCheck
	case name == IndexFile:
		return KindIndex
	case pointerFiles[name]:
		return KindPointer
	}
	return KindPlain
}

// CheckState is the verdict a check.md file records.
type CheckState int

const (
	CheckNone    CheckState = iota // no check.md
	CheckPass                      // first line "pass"
	CheckFail                      // first line "fail: <why>"
	CheckUnknown                   // check.md exists but its first line is neither
)

func (c CheckState) String() string {
	switch c {
	case CheckPass:
		return "pass"
	case CheckFail:
		return "fail"
	case CheckUnknown:
		return "unknown"
	default:
		return "none"
	}
}

// ParseCheck reads a check.md body and returns its verdict and, for a fail,
// the reason after "fail:". Leading blank lines are skipped.
func ParseCheck(body []byte) (CheckState, string) {
	sc := bufio.NewScanner(bytes.NewReader(body))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case lower == "pass" || strings.HasPrefix(lower, "pass:") || strings.HasPrefix(lower, "pass "):
			return CheckPass, ""
		case lower == "fail" || strings.HasPrefix(lower, "fail:") || strings.HasPrefix(lower, "fail "):
			reason := strings.TrimSpace(line[4:])
			reason = strings.TrimSpace(strings.TrimPrefix(reason, ":"))
			return CheckFail, reason
		default:
			return CheckUnknown, ""
		}
	}
	return CheckUnknown, ""
}

// ReadCheck parses the check.md at path. A missing file is CheckNone.
func ReadCheck(path string) (CheckState, string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return CheckNone, ""
	}
	if len(b) > 4096 {
		b = b[:4096]
	}
	return ParseCheck(b)
}

// Info describes what was found at the root of a directory.
type Info struct {
	Root        string
	IsWorkspace bool     // looks like an ICM workspace
	HasEntry    bool     // AGENTS.md at the root
	HasContext  bool     // CONTEXT.md at the root
	Pointers    []string // pointer files at the root (CLAUDE.md, ...)
	StageDirs   int      // numbered stage folders anywhere in the scanned tree (filled by callers)
}

// Detect looks at the top level of root and decides whether it is an ICM
// workspace: it is if it has AGENTS.md, or a CONTEXT.md next to at least one
// numbered stage folder (or a stages/ folder).
func Detect(root string) Info {
	info := Info{Root: root}
	entries, err := os.ReadDir(root)
	if err != nil {
		return info
	}
	stageLike := false
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			if ClassifyDir(name) == KindStage || name == "stages" {
				stageLike = true
			}
			continue
		}
		switch ClassifyFile(name) {
		case KindEntry:
			info.HasEntry = true
		case KindContract:
			info.HasContext = true
		case KindPointer:
			info.Pointers = append(info.Pointers, name)
		}
	}
	info.IsWorkspace = info.HasEntry || (info.HasContext && stageLike)
	return info
}

// Title returns the first Markdown "# " heading in body, which ICM uses to name
// a file and its job. It skips YAML frontmatter. Empty if there is none.
func Title(body []byte) string {
	_, rest := SplitFrontmatter(body)
	sc := bufio.NewScanner(bytes.NewReader(rest))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
	}
	return ""
}

// SplitFrontmatter separates a leading YAML frontmatter block ("---" ... "---")
// from the rest of a Markdown body. If there is none, fm is nil.
func SplitFrontmatter(body []byte) (fm, rest []byte) {
	b := bytes.TrimPrefix(body, []byte("\ufeff"))
	if !bytes.HasPrefix(b, []byte("---\n")) && !bytes.HasPrefix(b, []byte("---\r\n")) {
		return nil, body
	}
	nl := bytes.IndexByte(b, '\n')
	after := b[nl+1:]
	// Find a closing line that is exactly --- or ...
	off := 0
	for off <= len(after) {
		end := bytes.IndexByte(after[off:], '\n')
		var line []byte
		if end < 0 {
			line = after[off:]
		} else {
			line = after[off : off+end]
		}
		t := strings.TrimRight(string(line), "\r")
		if t == "---" || t == "..." {
			fm = after[:off]
			if end < 0 {
				return fm, nil
			}
			return fm, after[off+end+1:]
		}
		if end < 0 {
			break
		}
		off += end + 1
	}
	return nil, body
}

// IsMarkdown reports whether a file name looks like Markdown.
func IsMarkdown(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdown", ".mkd":
		return true
	}
	return false
}
