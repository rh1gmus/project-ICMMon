// Package watch reports file changes under a folder, using the operating
// system's change notifications where they work and polling where they don't
// (network shares, WSL paths under /mnt/c, some container mounts).
package watch

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Event is a batch of changed paths.
type Event struct {
	Paths []string
}

// Watcher delivers batched change events on C.
type Watcher struct {
	C      chan Event
	Mode   string // "events" or "poll"
	Err    error  // why event mode was not used, if it wasn't
	root   string
	skip   func(name string) bool
	done   chan struct{}
	once   sync.Once
	fsw    *fsnotify.Watcher
	poll   time.Duration
	settle time.Duration
}

// Options configure a watcher.
type Options struct {
	// Skip reports whether a file or folder name should be ignored.
	Skip func(name string) bool
	// Poll forces polling at this interval. Zero means use OS events, falling
	// back to polling every 2s if they cannot be set up.
	Poll time.Duration
	// Settle is how long to wait for more changes before sending a batch.
	Settle time.Duration
}

// New starts watching root.
func New(root string, opt Options) *Watcher {
	if opt.Skip == nil {
		opt.Skip = func(string) bool { return false }
	}
	if opt.Settle <= 0 {
		opt.Settle = 150 * time.Millisecond
	}
	w := &Watcher{
		C:      make(chan Event, 16),
		root:   root,
		skip:   opt.Skip,
		done:   make(chan struct{}),
		poll:   opt.Poll,
		settle: opt.Settle,
	}
	if w.poll > 0 {
		w.Mode = "poll"
		go w.runPoll()
		return w
	}
	fsw, err := fsnotify.NewWatcher()
	if err == nil {
		err = w.addTree(fsw, root)
	}
	if err != nil {
		if fsw != nil {
			fsw.Close()
		}
		w.Err = err
		w.Mode = "poll"
		w.poll = 2 * time.Second
		go w.runPoll()
		return w
	}
	w.fsw = fsw
	w.Mode = "events"
	go w.runEvents()
	return w
}

// Close stops the watcher.
func (w *Watcher) Close() {
	w.once.Do(func() {
		close(w.done)
		if w.fsw != nil {
			w.fsw.Close()
		}
	})
}

// Interval is the polling interval, zero in event mode.
func (w *Watcher) Interval() time.Duration {
	if w.Mode == "poll" {
		return w.poll
	}
	return 0
}

func (w *Watcher) addTree(fsw *fsnotify.Watcher, dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return err
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if p != dir && w.skip(d.Name()) {
			return filepath.SkipDir
		}
		if err := fsw.Add(p); err != nil {
			if p == dir {
				return err
			}
		}
		return nil
	})
}

func (w *Watcher) skipPath(p string) bool {
	rel, err := filepath.Rel(w.root, p)
	if err != nil {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part != "." && part != "" && w.skip(part) {
			return true
		}
	}
	return false
}

func (w *Watcher) runEvents() {
	pending := map[string]bool{}
	var timer <-chan time.Time
	for {
		select {
		case <-w.done:
			return
		case ev, ok := <-w.fsw.Events:
			if !ok {
				return
			}
			if w.skipPath(ev.Name) {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
					_ = w.addTree(w.fsw, ev.Name)
				}
			}
			pending[ev.Name] = true
			if timer == nil {
				timer = time.After(w.settle)
			}
		case _, ok := <-w.fsw.Errors:
			if !ok {
				return
			}
		case <-timer:
			timer = nil
			w.flush(pending)
			pending = map[string]bool{}
		}
	}
}

func (w *Watcher) flush(pending map[string]bool) {
	if len(pending) == 0 {
		return
	}
	ev := Event{}
	for p := range pending {
		ev.Paths = append(ev.Paths, p)
	}
	select {
	case w.C <- ev:
	case <-w.done:
	}
}

type stamp struct {
	mod  time.Time
	size int64
	dir  bool
}

// Snapshot records the write time and size of everything under root.
func (w *Watcher) snapshot() map[string]stamp {
	snap := map[string]stamp{}
	_ = filepath.WalkDir(w.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != w.root && w.skip(d.Name()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		snap[p] = stamp{mod: info.ModTime(), size: info.Size(), dir: d.IsDir()}
		return nil
	})
	return snap
}

func (w *Watcher) runPoll() {
	prev := w.snapshot()
	t := time.NewTicker(w.poll)
	defer t.Stop()
	for {
		select {
		case <-w.done:
			return
		case <-t.C:
			cur := w.snapshot()
			changed := map[string]bool{}
			for p, s := range cur {
				o, ok := prev[p]
				if !ok || (!s.dir && (!o.mod.Equal(s.mod) || o.size != s.size)) {
					changed[p] = true
				}
			}
			for p := range prev {
				if _, ok := cur[p]; !ok {
					changed[p] = true
				}
			}
			prev = cur
			w.flush(changed)
		}
	}
}
