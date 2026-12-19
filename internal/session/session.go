// Package session remembers what a workspace looked like when watching
// started, so ICMMon can show what changed since then and list every file
// that was written, even ones that flashed past too fast to read.
package session

import (
	"bytes"
	"os"
	"sort"
	"time"

	"github.com/rh1gmus/project-ICMMon/internal/diff"
)

// File is what the session needs to know about one file on disk.
type File struct {
	Rel     string
	Path    string
	ModTime time.Time
	Size    int64
}

// Limits bound how much text a snapshot keeps in memory.
type Limits struct {
	PerFile int64 // files larger than this are listed but not kept
	Total   int64 // stop keeping text once this much is held
}

// DefaultLimits keep up to 2 MiB per file and 64 MiB in all, which covers
// any ordinary ICM workspace.
var DefaultLimits = Limits{PerFile: 2 << 20, Total: 64 << 20}

// Baseline is a file's text when the session started.
type Baseline struct {
	Data    []byte
	Existed bool // false for files created after the start
	TooBig  bool // existed, but was over the limit, so no text is kept
}

// Touch records writes to one file during the session.
type Touch struct {
	Rel     string
	Path    string
	First   time.Time // first write seen
	Last    time.Time // latest write seen
	Writes  int       // distinct writes seen (fast writes between scans count once)
	Added   int       // lines added compared with the baseline
	Removed int       // lines removed compared with the baseline
	Created bool      // the file did not exist when the session started
	Deleted bool      // the file is gone now
	NoDiff  bool      // no baseline text to compare with (too big or binary)
}

type seenFile struct {
	mod  time.Time
	path string
}

// Session is one watching session.
type Session struct {
	Start  time.Time
	limits Limits
	held   int64
	base   map[string]*Baseline
	seen   map[string]seenFile // last state seen per file
	touch  map[string]*Touch
}

// New snapshots files: it records their write times and keeps their text,
// within the limits.
func New(start time.Time, files []File, lim Limits) *Session {
	if lim.PerFile <= 0 {
		lim.PerFile = DefaultLimits.PerFile
	}
	if lim.Total <= 0 {
		lim.Total = DefaultLimits.Total
	}
	s := &Session{
		Start:  start,
		limits: lim,
		base:   map[string]*Baseline{},
		seen:   map[string]seenFile{},
		touch:  map[string]*Touch{},
	}
	for _, f := range files {
		s.seen[f.Rel] = seenFile{f.ModTime, f.Path}
		s.base[f.Rel] = s.read(f)
	}
	return s
}

func (s *Session) read(f File) *Baseline {
	b := &Baseline{Existed: true}
	if f.Size > s.limits.PerFile || s.held+f.Size > s.limits.Total {
		b.TooBig = true
		return b
	}
	data, err := os.ReadFile(f.Path)
	if err != nil || int64(len(data)) > s.limits.PerFile {
		b.TooBig = true
		return b
	}
	b.Data = data
	s.held += int64(len(data))
	return b
}

// Baseline returns the text a file had when the session started.
func (s *Session) Baseline(rel string) (Baseline, bool) {
	b, ok := s.base[rel]
	if !ok {
		return Baseline{}, false
	}
	return *b, true
}

// Observe compares the files on disk now with what the session has seen and
// records writes, new files and deletions. It returns the Rel of every file
// that changed in this call. exists is used to confirm that a file missing
// from files is really gone rather than hidden by a display setting; nil means
// "check the disk".
func (s *Session) Observe(files []File, now time.Time, exists func(path string) bool) []string {
	if exists == nil {
		exists = func(p string) bool { _, err := os.Lstat(p); return err == nil }
	}
	var changed []string
	present := make(map[string]bool, len(files))
	for _, f := range files {
		present[f.Rel] = true
		prev, known := s.seen[f.Rel]
		switch {
		case !known && !f.ModTime.After(s.Start):
			// Older than the session but not seen before, for example a dot
			// file that was just made visible. It is its own baseline.
			s.seen[f.Rel] = seenFile{f.ModTime, f.Path}
			if _, ok := s.base[f.Rel]; !ok {
				s.base[f.Rel] = s.read(f)
			}
			if t := s.touch[f.Rel]; t != nil && t.Deleted {
				// Put back with its old write time.
				t.Deleted = false
				t.Last = now
				s.stats(t)
				changed = append(changed, f.Rel)
			}
			continue
		case known && f.ModTime.Equal(prev.mod):
			continue
		}
		s.seen[f.Rel] = seenFile{f.ModTime, f.Path}
		if _, ok := s.base[f.Rel]; !ok {
			s.base[f.Rel] = &Baseline{}
		}
		t := s.touch[f.Rel]
		if t == nil {
			t = &Touch{Rel: f.Rel, Path: f.Path, First: f.ModTime}
			s.touch[f.Rel] = t
		}
		t.Last = f.ModTime
		t.Writes++
		t.Deleted = false
		t.Created = !s.base[f.Rel].Existed
		s.stats(t)
		changed = append(changed, f.Rel)
	}
	for rel, prev := range s.seen {
		if present[rel] || exists(prev.path) {
			// Present, or only hidden by a display setting.
			continue
		}
		delete(s.seen, rel)
		t := s.touch[rel]
		if t == nil {
			t = &Touch{Rel: rel, Path: prev.path, First: now}
			s.touch[rel] = t
		}
		t.Last = now
		t.Writes++
		t.Deleted = true
		b := s.base[rel]
		switch {
		case b == nil || !b.Existed:
			// Created and deleted within the session: nothing is left to
			// compare, only the record that it happened.
			t.Created = true
			t.Added, t.Removed, t.NoDiff = 0, 0, false
		case b.TooBig:
			t.NoDiff = true
		default:
			t.Added, t.Removed = diff.Count(string(b.Data), "")
			t.NoDiff = false
		}
		changed = append(changed, rel)
	}
	sort.Strings(changed)
	return changed
}

func (s *Session) stats(t *Touch) {
	b := s.base[t.Rel]
	if b != nil && b.TooBig {
		t.NoDiff = true
		return
	}
	data, err := os.ReadFile(t.Path)
	if err != nil || int64(len(data)) > s.limits.PerFile || isBinary(data) || (b != nil && isBinary(b.Data)) {
		t.NoDiff = true
		return
	}
	t.NoDiff = false
	old := ""
	if b != nil {
		old = string(b.Data)
	}
	t.Added, t.Removed = diff.Count(old, string(data))
}

// Touched lists every file written during the session, newest write first.
func (s *Session) Touched() []Touch {
	out := make([]Touch, 0, len(s.touch))
	for _, t := range s.touch {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Last.Equal(out[j].Last) {
			return out[i].Last.After(out[j].Last)
		}
		return out[i].Rel < out[j].Rel
	})
	return out
}

// Touch returns the record for one file.
func (s *Session) Touch(rel string) (Touch, bool) {
	t, ok := s.touch[rel]
	if !ok {
		return Touch{}, false
	}
	return *t, true
}

// Count is the number of files written during the session.
func (s *Session) Count() int { return len(s.touch) }

func isBinary(b []byte) bool {
	n := len(b)
	if n > 8000 {
		n = 8000
	}
	return bytes.IndexByte(b[:n], 0) >= 0
}
