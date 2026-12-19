// Package ui is the Bubble Tea interface: a folder tree on the left and a live
// view of the selected file on the right.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/rh1gmus/project-ICMMon/internal/icm"
	"github.com/rh1gmus/project-ICMMon/internal/preview"
	"github.com/rh1gmus/project-ICMMon/internal/tree"
	"github.com/rh1gmus/project-ICMMon/internal/watch"
)

// Version is shown in the title bar. Release builds set it with
// -ldflags "-X github.com/rh1gmus/project-ICMMon/internal/ui.Version=v1.2.3".
var Version = "v0.1.0"

// Options configure the interface.
type Options struct {
	Root       string
	Sort       tree.SortMode
	Flat       bool          // start in the flat "recent files" list
	Follow     bool          // jump to the newest written file on every change
	Raw        bool          // start with Markdown source instead of rendered
	ShowHidden bool          // show dot files
	Ignore     []string      // names to skip; nil means tree.DefaultIgnore
	Style      string        // glamour style: dark, light, notty, ...
	Poll       time.Duration // force polling at this interval; 0 = file events
	Hot        time.Duration // how long a written file stays marked [!]
	MaxEntries int           // stop scanning after this many entries
	Theme      *Theme
	// NoWatch disables the watcher (tests drive changes by hand).
	NoWatch bool
	// Now overrides the clock (tests).
	Now func() time.Time
}

type focus int

const (
	focusTree focus = iota
	focusView
)

// Model is the Bubble Tea model.
type Model struct {
	opt   Options
	st    styles
	root  string
	info  icm.Info
	res   *tree.Result
	err   error
	now   time.Time
	width int
	hgt   int

	sortMode tree.SortMode
	flat     bool
	follow   bool
	raw      bool
	hidden   bool

	expanded map[string]bool
	rows     []tree.Row
	cursor   int
	top      int
	sel      string // Rel of the selected node, kept across rescans

	filter    textinput.Model
	filtering bool
	keep      map[string]bool

	popup    bool
	popupIdx int
	help     bool
	focus    focus

	vp        viewport.Model
	content   preview.Content
	shown     string // Rel of the file in the view (may differ for folders)
	renderKey string
	viewErr   string

	watcher *watch.Watcher
	status  string
}

// Messages.
type (
	scanMsg struct {
		res     *tree.Result
		err     error
		changed []string
	}
	watchMsg watch.Event
	tickMsg  time.Time
)

// New scans the root and builds the model. It does not start the watcher;
// Init does.
func New(opt Options) (*Model, error) {
	if opt.Root == "" {
		opt.Root = "."
	}
	abs, err := filepath.Abs(opt.Root)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", abs)
	}
	if opt.Ignore == nil {
		opt.Ignore = tree.DefaultIgnore
	}
	if opt.Hot <= 0 {
		opt.Hot = time.Minute
	}
	if opt.Style == "" {
		opt.Style = "dark"
	}
	if opt.MaxEntries == 0 {
		opt.MaxEntries = 50000
	}
	th := DefaultTheme
	if opt.Theme != nil {
		th = *opt.Theme
	}
	m := &Model{
		opt:      opt,
		st:       newStyles(th),
		root:     abs,
		sortMode: opt.Sort,
		flat:     opt.Flat,
		follow:   opt.Follow,
		raw:      opt.Raw,
		hidden:   opt.ShowHidden,
		expanded: map[string]bool{},
		vp:       viewport.New(40, 10),
		width:    100,
		hgt:      30,
	}
	m.now = m.clock()
	fi := textinput.New()
	fi.Prompt = "/ "
	fi.Placeholder = "filter by name"
	fi.CharLimit = 128
	m.filter = fi
	m.info = icm.Detect(abs)

	res, err := m.scan()
	if err != nil {
		return nil, err
	}
	m.applyScan(res, nil, true)
	return m, nil
}

func (m *Model) clock() time.Time {
	if m.opt.Now != nil {
		return m.opt.Now()
	}
	return time.Now()
}

func (m *Model) scanOpts() tree.Options {
	return tree.Options{Ignore: m.opt.Ignore, ShowHidden: m.hidden, MaxEntries: m.opt.MaxEntries}
}

func (m *Model) scan() (*tree.Result, error) {
	res, err := tree.Scan(m.root, m.scanOpts())
	if err != nil {
		return nil, err
	}
	tree.Sort(res.Root, m.sortMode)
	return res, nil
}

func (m *Model) skipName(name string) bool {
	for _, n := range m.opt.Ignore {
		if n == name {
			return true
		}
	}
	return !m.hidden && strings.HasPrefix(name, ".") && name != "."
}

// Init starts the watcher and the clock.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tick()}
	if !m.opt.NoWatch {
		m.watcher = watch.New(m.root, watch.Options{Skip: m.skipName, Poll: m.opt.Poll})
		cmds = append(cmds, waitWatch(m.watcher))
	}
	return tea.Batch(cmds...)
}

// Close stops the watcher.
func (m *Model) Close() {
	if m.watcher != nil {
		m.watcher.Close()
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func waitWatch(w *watch.Watcher) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-w.C
		if !ok {
			return nil
		}
		return watchMsg(ev)
	}
}

// rescanCmd scans in the background. It copies what it needs from the model
// first, so the scan never reads state that Update is changing.
func (m *Model) rescanCmd(changed []string) tea.Cmd {
	root, opts, mode := m.root, m.scanOpts(), m.sortMode
	opts.Ignore = append([]string(nil), opts.Ignore...)
	return func() tea.Msg {
		res, err := tree.Scan(root, opts)
		if err == nil {
			tree.Sort(res.Root, mode)
		}
		return scanMsg{res: res, err: err, changed: changed}
	}
}

// applyScan installs a new tree, keeping the selection and open folders.
func (m *Model) applyScan(res *tree.Result, changed []string, first bool) {
	m.res = res
	m.info = icm.Detect(m.root)
	m.info.StageDirs = res.Stages
	if first {
		// Open the top-level folders so the stages are visible at a glance.
		for _, c := range res.Root.Children {
			if c.IsDir {
				m.expanded[c.Rel] = true
			}
		}
		if m.sel == "" {
			if n := tree.Find(res.Root, icm.EntryFile); n != nil {
				m.sel = n.Rel
			}
		}
	}
	if m.follow {
		m.jumpToNewest()
	}
	m.rebuildRows()
	if m.sel == "" && len(m.rows) > 0 {
		// Prefer the first file, else the first row.
		for _, r := range m.rows {
			if !r.Node.IsDir {
				m.sel = r.Node.Rel
				break
			}
		}
		if m.sel == "" {
			m.sel = m.rows[0].Node.Rel
		}
		m.syncCursor()
	}
	m.refreshView(changed)
}

func (m *Model) jumpToNewest() {
	n := tree.Newest(m.res.Root)
	if n == nil {
		return
	}
	m.sel = n.Rel
	for _, a := range tree.Ancestors(n.Rel) {
		m.expanded[a] = true
	}
}

// rebuildRows recomputes the visible rows and puts the cursor back on the
// selected node (or the nearest surviving row).
func (m *Model) rebuildRows() {
	if m.res == nil {
		m.rows = nil
		return
	}
	m.keep = tree.Filter(m.res.Root, m.filter.Value())
	switch {
	case m.flat:
		all := tree.Files(m.res.Root)
		if m.keep != nil {
			var rows []tree.Row
			for _, r := range all {
				if m.keep[r.Node.Rel] {
					rows = append(rows, r)
				}
			}
			all = rows
		}
		m.rows = all
	default:
		m.rows = tree.FlattenFiltered(m.res.Root, m.expanded, m.keep)
	}
	m.syncCursor()
}

func (m *Model) syncCursor() {
	for i, r := range m.rows {
		if r.Node.Rel == m.sel {
			m.cursor = i
			m.clampScroll()
			return
		}
	}
	// The selection vanished (deleted or filtered out): stay at the same index.
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if len(m.rows) > 0 {
		m.sel = m.rows[m.cursor].Node.Rel
	}
	m.clampScroll()
}

func (m *Model) selected() *tree.Node {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	return m.rows[m.cursor].Node
}

// Layout.

func (m *Model) leftWidth() int {
	w := m.width * 30 / 100
	if w < 28 {
		w = 28
	}
	if w > 60 {
		w = 60
	}
	if w > m.width-20 {
		w = m.width - 20
	}
	return w
}

func (m *Model) bodyHeight() int { return m.hgt - 2 } // title bar + key bar

// treeRowsHeight is the number of tree rows that fit: the pane minus borders
// and the two-line footer.
func (m *Model) treeRowsHeight() int {
	h := m.bodyHeight() - 2 - 2
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) clampScroll() {
	h := m.treeRowsHeight()
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	if m.top > len(m.rows)-h {
		m.top = len(m.rows) - h
	}
	if m.top < 0 {
		m.top = 0
	}
}

func (m *Model) layoutViewport() {
	rw := m.width - m.leftWidth()
	m.vp.Width = rw - 4 // borders and one space of padding each side
	if m.vp.Width < 10 {
		m.vp.Width = 10
	}
	m.vp.Height = m.bodyHeight() - 2
	if m.vp.Height < 1 {
		m.vp.Height = 1
	}
}

// View pane contents.

// viewTarget is the file the right pane shows for the selection: the file
// itself, or a folder's CONTEXT.md contract (its own description in ICM).
func (m *Model) viewTarget() (*tree.Node, string) {
	n := m.selected()
	if n == nil {
		return nil, ""
	}
	if !n.IsDir {
		return n, n.Rel
	}
	for _, c := range n.Children {
		if !c.IsDir && c.Kind == icm.KindContract {
			return c, c.Rel
		}
	}
	return n, n.Rel
}

// refreshView reloads the view if the shown file changed on disk, the
// selection moved, or the layout changed. changed lists absolute paths that
// the watcher reported.
func (m *Model) refreshView(changed []string) {
	m.layoutViewport()
	n, rel := m.viewTarget()
	if n == nil {
		m.shown, m.renderKey = "", ""
		m.vp.SetContent(m.st.muted.Render("(empty folder)"))
		return
	}
	if n.IsDir {
		m.shown = rel
		m.renderKey = "dir:" + rel
		m.content = preview.Content{Path: n.Path, IsDir: true, ModTime: n.Latest, Size: n.Total}
		m.vp.SetContent(m.folderSummary(n))
		m.vp.GotoTop()
		return
	}
	sameFile := rel == m.shown
	c, err := preview.Load(n.Path, preview.DefaultMaxBytes)
	if err != nil {
		m.viewErr = err.Error()
		m.vp.SetContent(m.st.fail.Render("Can't read this file: " + err.Error()))
		m.shown, m.renderKey = rel, ""
		return
	}
	m.viewErr = ""
	key := fmt.Sprintf("%s|%d|%d|%d|%t|%s", rel, c.ModTime.UnixNano(), c.Size, m.vp.Width, m.raw, m.opt.Style)
	if sameFile && key == m.renderKey {
		return
	}
	out, _ := preview.Render(c, preview.Options{Width: m.vp.Width - 2, Style: m.opt.Style, Raw: m.raw})
	atBottom := m.vp.AtBottom() && m.vp.TotalLineCount() > m.vp.Height
	yoff := m.vp.YOffset
	m.content = c
	m.shown = rel
	m.renderKey = key
	m.vp.SetContent(out)
	switch {
	case !sameFile:
		m.vp.GotoTop()
	case atBottom:
		// Like tail -f: stay at the end of a file that is growing.
		m.vp.GotoBottom()
	default:
		m.vp.SetYOffset(yoff)
	}
}

func (m *Model) folderSummary(n *tree.Node) string {
	var b strings.Builder
	files, dirs := 0, 0
	for _, c := range n.Children {
		if c.IsDir {
			dirs++
		} else {
			files++
		}
	}
	fmt.Fprintf(&b, "%s\n\n", m.st.paneTitle.Render(n.Rel+"/"))
	fmt.Fprintf(&b, "%d folders, %d files, %s in all\n", dirs, files, preview.HumanSize(n.Total))
	fmt.Fprintf(&b, "Last write: %s ago\n", preview.Ago(n.Latest, m.now))
	if n.Kind == icm.KindStage {
		b.WriteString("\n" + m.st.warn.Render("This stage folder has no CONTEXT.md contract.") + "\n")
	}
	if n.Check != icm.CheckNone {
		line := "Check: " + n.Check.String()
		if n.CheckReason != "" {
			line += " (" + n.CheckReason + ")"
		}
		b.WriteString("\n" + m.checkStyle(n.Check).Render(line) + "\n")
	}
	return b.String()
}

// Update handles messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.hgt = msg.Width, msg.Height
		m.clampScroll()
		m.refreshView(nil)
		return m, nil

	case tickMsg:
		m.now = time.Time(msg)
		if m.opt.Now != nil {
			m.now = m.opt.Now()
		}
		return m, tick()

	case watchMsg:
		m.status = ""
		return m, tea.Batch(m.rescanCmd(msg.Paths), waitWatch(m.watcher))

	case scanMsg:
		if msg.err != nil {
			m.status = "Rescan failed: " + msg.err.Error()
			return m, nil
		}
		m.now = m.clock()
		// The sort may have changed while the scan ran.
		tree.Sort(msg.res.Root, m.sortMode)
		m.applyScan(msg.res, msg.changed, false)
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// Rescan reloads the tree now (used by tests and the R key).
func (m *Model) Rescan() {
	res, err := m.scan()
	if err != nil {
		m.status = "Rescan failed: " + err.Error()
		return
	}
	m.now = m.clock()
	m.applyScan(res, nil, false)
}

func (m *Model) handleKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.filtering {
		switch key {
		case "esc":
			m.filtering = false
			m.filter.Blur()
			m.filter.SetValue("")
			m.rebuildRows()
			m.refreshView(nil)
			return m, nil
		case "enter", "up", "down":
			m.filtering = false
			m.filter.Blur()
			if key != "enter" {
				return m.handleKey(k)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.filter, cmd = m.filter.Update(k)
		m.rebuildRows()
		m.refreshView(nil)
		return m, cmd
	}

	if m.help {
		m.help = false // any key closes help
		return m, nil
	}

	if m.popup {
		switch key {
		case "up", "k":
			m.popupIdx = (m.popupIdx + len(tree.SortModes) - 1) % len(tree.SortModes)
		case "down", "j", "s":
			m.popupIdx = (m.popupIdx + 1) % len(tree.SortModes)
		case "enter", " ":
			m.setSort(tree.SortModes[m.popupIdx])
			m.popup = false
		case "esc", "q":
			m.popup = false
		default:
			// Shortcuts: n Name, r Most recent, z siZe, t Type.
			if sm, ok := popupKeys[key]; ok {
				m.setSort(sm)
				m.popup = false
			}
		}
		return m, nil
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "f1", "?":
		m.help = true
		return m, nil
	case "esc":
		if m.filter.Value() != "" {
			m.filter.SetValue("")
			m.rebuildRows()
			m.refreshView(nil)
		} else if m.focus == focusView {
			m.focus = focusTree
		}
		return m, nil
	case "tab", "shift+tab":
		if m.focus == focusTree {
			m.focus = focusView
		} else {
			m.focus = focusTree
		}
		return m, nil
	case "s":
		m.popup = true
		for i, sm := range tree.SortModes {
			if sm == m.sortMode {
				m.popupIdx = i
			}
		}
		return m, nil
	case "r":
		m.raw = !m.raw
		m.renderKey = ""
		m.refreshView(nil)
		return m, nil
	case "f":
		m.follow = !m.follow
		if m.follow {
			m.jumpToNewest()
			m.rebuildRows()
			m.refreshView(nil)
			m.status = "Following the newest written file"
		} else {
			m.status = "Follow off"
		}
		return m, nil
	case "t":
		m.flat = !m.flat
		m.rebuildRows()
		m.refreshView(nil)
		return m, nil
	case "/":
		m.filtering = true
		m.focus = focusTree
		return m, m.filter.Focus()
	case ".":
		m.hidden = !m.hidden
		m.Rescan()
		return m, nil
	case "R", "ctrl+r":
		m.Rescan()
		m.status = "Rescanned"
		return m, nil
	}

	if m.focus == focusView {
		switch key {
		case "left", "h":
			m.focus = focusTree
			return m, nil
		case "home", "g":
			m.vp.GotoTop()
			return m, nil
		case "end", "G":
			m.vp.GotoBottom()
			return m, nil
		}
		var cmd tea.Cmd
		m.vp, cmd = m.vp.Update(k)
		return m, cmd
	}

	n := m.selected()
	switch key {
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "pgup", "ctrl+u":
		m.move(-m.treeRowsHeight())
	case "pgdown", "ctrl+d":
		m.move(m.treeRowsHeight())
	case "home", "g":
		m.move(-len(m.rows))
	case "end", "G":
		m.move(len(m.rows))
	case "left", "h":
		if n == nil {
			break
		}
		if n.IsDir && m.expanded[n.Rel] && !m.flat && m.keep == nil {
			m.expanded[n.Rel] = false
			m.rebuildRows()
		} else if n.Parent != nil && n.Parent.Rel != "." && !m.flat {
			m.sel = n.Parent.Rel
			m.syncCursor()
			m.refreshView(nil)
		}
	case "right", "l":
		if n == nil {
			break
		}
		if n.IsDir && !m.expanded[n.Rel] {
			m.expanded[n.Rel] = true
			m.rebuildRows()
		} else if !n.IsDir {
			m.focus = focusView
		}
	case "enter", " ":
		if n == nil {
			break
		}
		if n.IsDir {
			m.expanded[n.Rel] = !m.expanded[n.Rel]
			m.rebuildRows()
		} else {
			m.focus = focusView
		}
	}
	return m, nil
}

var popupKeys = map[string]tree.SortMode{"n": tree.SortName, "r": tree.SortRecent, "z": tree.SortSize, "t": tree.SortType}

func (m *Model) move(d int) {
	if len(m.rows) == 0 {
		return
	}
	m.cursor += d
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.sel = m.rows[m.cursor].Node.Rel
	m.clampScroll()
	m.refreshView(nil)
}

func (m *Model) setSort(sm tree.SortMode) {
	m.sortMode = sm
	tree.Sort(m.res.Root, sm)
	m.rebuildRows()
}

// Accessors for tests and callers.

// Selected returns the Rel of the selected row.
func (m *Model) Selected() string { return m.sel }

// SortMode returns the current sort.
func (m *Model) SortMode() tree.SortMode { return m.sortMode }

// Rows returns the Rel of every visible row, in order.
func (m *Model) Rows() []string {
	out := make([]string, len(m.rows))
	for i, r := range m.rows {
		out[i] = r.Node.Rel
	}
	return out
}

// Shown returns the Rel of the file in the view pane.
func (m *Model) Shown() string { return m.shown }

// ViewText returns the visible text of the view pane, without colours.
func (m *Model) ViewText() string { return ansi.Strip(m.vp.View()) }

// WatchMode is "events", "poll" or "" before Init.
func (m *Model) WatchMode() string {
	if m.watcher == nil {
		return ""
	}
	return m.watcher.Mode
}
