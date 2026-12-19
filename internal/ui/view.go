package ui

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/rh1gmus/project-ICMMon/internal/icm"
	"github.com/rh1gmus/project-ICMMon/internal/preview"
	"github.com/rh1gmus/project-ICMMon/internal/tree"
)

// View draws the screen: title bar, tree pane, view pane, key bar, and any
// popup on top.
func (m *Model) View() string {
	if m.width < 50 || m.hgt < 10 {
		return fmt.Sprintf("ICMMon needs a window of at least 50x10 (this one is %dx%d).", m.width, m.hgt)
	}
	return m.paint.paint(m.frame(), m.width)
}

// frame draws everything before the theme background is painted in.
func (m *Model) frame() string {
	lw := m.leftWidth()
	rw := m.width - lw
	bh := m.bodyHeight()

	left := m.drawBox(m.treeTitle(lw), lw, bh, m.treeLines(lw-2, bh-2), m.focus == focusTree)
	right := m.drawBox(m.viewTitle(rw), rw, bh, m.viewLines(rw-2, bh-2), m.focus == focusView)
	body := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	switch {
	case m.help:
		body = overlay(body, m.helpBox(), m.width, bh)
	case m.popup:
		body = overlay(body, m.popupBox(), m.width, bh)
	}
	return strings.Join([]string{m.titleBar(), body, m.keyBar()}, "\n")
}

func (m *Model) titleBar() string {
	sep := m.st.barSep.Render(" │ ")
	arrow := "↑"
	if m.sortMode == tree.SortRecent || m.sortMode == tree.SortSize {
		arrow = "↓"
	}
	live := m.st.barLive.Render("● LIVE")
	if m.watcher != nil && m.watcher.Mode == "poll" {
		live = m.st.barPoll.Render(fmt.Sprintf("● POLL %s", m.watcher.Interval()))
	} else if m.watcher == nil {
		live = m.st.barPoll.Render("● PAUSED")
	}
	var right []string
	if m.info.IsWorkspace {
		icmTag := fmt.Sprintf("ICM %d stages", m.res.Stages)
		if m.res.Passes+m.res.Fails > 0 {
			icmTag += fmt.Sprintf(" · checks %d✓ %d✗", m.res.Passes, m.res.Fails)
		}
		right = append(right, m.st.barICM.Render(icmTag))
	}
	if m.sess != nil && m.sess.Count() > 0 {
		right = append(right, m.st.barICM.Render(fmt.Sprintf("%d edited", m.sess.Count())))
	}
	fixed := m.st.bar.Render(" ICMMon "+Version) + sep + m.st.barSep.Render("Path: ")
	tail := sep + m.st.barSep.Render("Sort: "+m.sortMode.Label()+" ["+arrow+"]") + sep + live
	withSize := append(append([]string{}, right...), m.st.barSep.Render(fmt.Sprintf("%dx%d", m.width, m.hgt)), m.st.barSep.Render("F1 Help"))
	right = append(right, m.st.barSep.Render("F1 Help"))
	join := func(parts []string) string {
		return m.st.barSep.Render(" ") + strings.Join(parts, sep) + m.st.barSep.Render(" ")
	}
	rightS := join(withSize)
	need := lipgloss.Width(fixed) + lipgloss.Width(tail) + ansi.StringWidth(m.root) + lipgloss.Width(rightS)
	if need > m.width {
		// The window size is the first thing to go when space is short.
		rightS = join(right)
	}
	room := m.width - lipgloss.Width(fixed) - lipgloss.Width(tail) - lipgloss.Width(rightS)
	p := m.root
	if room < 8 {
		room = 8
	}
	if ansi.StringWidth(p) > room {
		p = "…" + ansi.TruncateLeft(p, ansi.StringWidth(p)-room+1, "")
	}
	leftS := fixed + m.st.bar.Render(p) + tail
	gap := m.width - lipgloss.Width(leftS) - lipgloss.Width(rightS)
	if gap < 0 {
		// Too narrow for the right side; drop it.
		return ansi.Truncate(leftS+m.st.barSep.Render(strings.Repeat(" ", m.width)), m.width, "")
	}
	return leftS + m.st.barSep.Render(strings.Repeat(" ", gap)) + rightS
}

func (m *Model) keyBar() string {
	if m.filtering {
		return ansi.Truncate(" "+m.filter.View()+m.st.keyDesc.Render("   Enter keep · Esc clear"), m.width, "")
	}
	keys := [][2]string{
		{"↑↓", "move"}, {"Enter", "open"}, {"f", "follow"}, {"d", "diff"}, {"e", "edits"},
		{"[ ]", "step edits"}, {"o", "stages"}, {"s", "sort"}, {"r", "raw"}, {"/", "filter"},
		{"T", "theme"}, {"?", "help"}, {"q", "quit"},
	}
	var parts []string
	for _, k := range keys {
		parts = append(parts, m.st.keyName.Render(k[0])+" "+m.st.keyDesc.Render(k[1]))
	}
	line := " " + strings.Join(parts, "  ")
	if m.status != "" {
		// The status is news, so it wins: the key hints give up room for it.
		s := "  " + m.st.accent.Render(m.status)
		room := m.width - lipgloss.Width(s)
		if room < 10 {
			return fit(ansi.Truncate(" "+m.st.accent.Render(m.status), m.width, "…"), m.width)
		}
		if lipgloss.Width(line) > room {
			line = ansi.Truncate(line, room-1, "…")
		}
		line += s
	}
	return fit(ansi.Truncate(line, m.width, "…"), m.width)
}

// drawBox draws a square-cornered box with a title set into its top border.
func (m *Model) drawBox(title string, w, h int, lines []string, focused bool) string {
	bc := m.st.border
	if focused {
		bc = m.st.borderHot
	}
	inner := w - 2
	t := ansi.Truncate(title, inner-2, "…")
	topFill := inner - 1 - lipgloss.Width(t)
	if topFill < 0 {
		topFill = 0
	}
	var b strings.Builder
	b.WriteString(bc.Render("┌─") + t + bc.Render(strings.Repeat("─", topFill)+"┐"))
	for i := 0; i < h-2; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		b.WriteString("\n" + bc.Render("│") + fit(line, inner) + bc.Render("│"))
	}
	b.WriteString("\n" + bc.Render("└"+strings.Repeat("─", inner)+"┘"))
	return b.String()
}

// fit truncates or pads s to exactly w cells.
func fit(s string, w int) string {
	s = ansi.Truncate(s, w, "")
	if pad := w - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

func (m *Model) treeTitle(w int) string {
	name := "PROJECT TREE"
	if m.flat {
		name = "RECENT FILES"
	}
	if m.edits {
		name = "EDITED THIS SESSION"
	}
	tag := map[tree.SortMode]string{
		tree.SortName: "[Name]", tree.SortRecent: "[Recent Write]", tree.SortSize: "[Size]", tree.SortType: "[Type]",
	}[m.sortMode]
	if m.flat {
		tag = "[Newest first]"
	}
	if m.edits {
		tag = "[Snapshot pending]"
		if m.sess != nil {
			tag = "[Since " + m.sess.Start.Format("15:04:05") + "]"
		}
	}
	s := " " + m.st.paneTitle.Render(name) + " " + m.st.paneTag.Render(tag)
	if q := m.filter.Value(); q != "" {
		s += m.st.accent.Render(" [/" + q + "]")
	}
	return s + " "
}

func (m *Model) viewTitle(w int) string {
	if m.pane == paneStages {
		return " " + m.st.paneTitle.Render("VIEW: ICM stages") + " " + m.st.paneTag.Render("──[Summary]") + " "
	}
	if m.shown == "" {
		return " " + m.st.paneTitle.Render("VIEW") + " "
	}
	name := m.shown
	if m.content.IsDir {
		name += "/"
	}
	tags := []string{"[Updated " + m.agoLong() + "]"}
	if m.pane == paneDiff && !m.content.IsDir {
		tags = append(tags, "[Diff]")
	} else if !m.content.IsDir && !m.content.Binary {
		if m.raw || !icm.IsMarkdown(m.shown) {
			tags = append(tags, "[Raw]")
		} else {
			tags = append(tags, "[Rendered]")
		}
	}
	if m.follow {
		tags = append(tags, "[Follow]")
	}
	if pct := m.vp.ScrollPercent(); m.vp.TotalLineCount() > m.vp.Height {
		tags = append(tags, fmt.Sprintf("[%d%%]", int(pct*100)))
	}
	tagS := "──" + strings.Join(tags, "──")
	size := " (" + preview.HumanSize(m.content.Size) + ")"
	// Keep the tags whole and shorten the path from the left when space is short.
	room := w - 8 - len("VIEW: ") - ansi.StringWidth(size) - ansi.StringWidth(tagS)
	if room < 8 {
		room = 8
	}
	if ansi.StringWidth(name) > room {
		name = "…" + ansi.TruncateLeft(name, ansi.StringWidth(name)-room+1, "")
	}
	s := " " + m.st.paneTitle.Render("VIEW: "+name+size) + " "
	return s + m.st.paneTag.Render(tagS) + " "
}

func (m *Model) agoLong() string {
	tt := m.content.ModTime
	if tt.IsZero() {
		return "—"
	}
	a := preview.Ago(tt, m.now)
	if a == "now" {
		return "just now"
	}
	if strings.ContainsAny(a, "-") {
		return a
	}
	return a + " ago"
}

func (m *Model) viewLines(w, h int) []string {
	lines := strings.Split(m.vp.View(), "\n")
	out := make([]string, 0, h)
	for i := 0; i < h && i < len(lines); i++ {
		out = append(out, " "+lines[i])
	}
	return out
}

func (m *Model) isHot(n *tree.Node) bool {
	return !n.IsDir && m.heatLevel(n.ModTime) > 0
}

// heatLevel says how recently t was: heatLevels just now, fading to 1 as it
// nears the --hot window, and 0 after it. Times far in the future (clock
// skew on a share) don't count.
func (m *Model) heatLevel(t time.Time) int {
	if t.IsZero() || t.After(m.now.Add(m.opt.Hot)) {
		return 0
	}
	age := m.now.Sub(t)
	if age < 0 {
		age = 0
	}
	if age >= m.opt.Hot {
		return 0
	}
	l := heatLevels - int(age*heatLevels/m.opt.Hot)
	if l < 1 {
		l = 1
	}
	return l
}

func (m *Model) checkStyle(c icm.CheckState) lipgloss.Style {
	switch c {
	case icm.CheckPass:
		return m.st.live
	case icm.CheckFail:
		return m.st.fail
	}
	return m.st.warn
}

func (m *Model) treeLines(w, h int) []string {
	rowsH := h - 2
	if rowsH < 1 {
		rowsH = 1
	}
	var lines []string
	if len(m.rows) == 0 {
		msg := "(nothing here)"
		if m.filter.Value() != "" {
			msg = "(no names match the filter)"
		}
		lines = append(lines, " "+m.st.muted.Render(msg))
	}
	end := m.top + rowsH
	if end > len(m.rows) {
		end = len(m.rows)
	}
	last := lastFlags(m.rows)
	for i := m.top; i < end; i++ {
		lines = append(lines, m.rowLine(m.rows[i], last[i], i == m.cursor, w))
	}
	for len(lines) < rowsH {
		lines = append(lines, "")
	}
	lines = append(lines, m.st.muted.Render(strings.Repeat("─", w)))
	lines = append(lines, " "+m.st.muted.Render(m.footer()))
	return lines
}

func (m *Model) footer() string {
	if m.res == nil {
		return ""
	}
	plural := func(n int, one string) string {
		if n == 1 {
			return fmt.Sprintf("%d %s", n, one)
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	s := plural(m.res.Dirs, "folder") + ", " + plural(m.res.Files, "file")
	if m.keep != nil {
		s = plural(len(m.rows), "match") + " · " + s
		s = strings.Replace(s, "matchs", "matches", 1)
	}
	if m.res.Truncated {
		s += " (scan stopped early)"
	}
	return s
}

// lastFlags reports, for each row, whether it is the last of its siblings
// among the visible rows.
func lastFlags(rows []tree.Row) []bool {
	out := make([]bool, len(rows))
	for i, r := range rows {
		out[i] = true
		for j := i + 1; j < len(rows); j++ {
			if rows[j].Depth < r.Depth {
				break
			}
			if rows[j].Depth == r.Depth {
				out[i] = false
				break
			}
		}
	}
	return out
}

// rowLine draws one tree row. Plain text is built alongside the styled text so
// the selected row can be drawn in one solid colour.
func (m *Model) rowLine(r tree.Row, isLast, selected bool, w int) string {
	n := r.Node
	type seg struct {
		text  string
		style lipgloss.Style
	}
	var segs []seg
	add := func(t string, st lipgloss.Style) { segs = append(segs, seg{t, st}) }

	indent := strings.Repeat("  ", r.Depth)
	hot := m.isHot(n)
	heat := m.heatLevel(n.Latest)

	if m.listView() {
		add(" ", m.st.text)
		dir, file := path.Split(n.Rel)
		if hot {
			add("[!] ", m.st.hot)
		}
		add(dir, m.st.muted)
		add(file, m.nameStyle(n, hot))
		if m.edits && m.sess != nil {
			if t, ok := m.sess.Touch(n.Rel); ok {
				switch {
				case t.Deleted && t.Created:
					add(" (created, deleted)", m.st.muted)
				case t.Deleted:
					add(" (deleted)", m.st.fail)
				case t.Created:
					add(" (new)", m.st.live)
				}
				if t.NoDiff {
					add(" ~", m.st.muted)
				} else if t.Added+t.Removed > 0 {
					add(fmt.Sprintf(" +%d", t.Added), m.st.live)
					add(fmt.Sprintf(" −%d", t.Removed), m.st.fail)
				}
				if t.Writes > 1 {
					add(fmt.Sprintf(" ×%d", t.Writes), m.st.muted)
				}
			}
		}
	} else if n.IsDir {
		arrow := "▶ "
		if m.expanded[n.Rel] || m.keep != nil {
			arrow = "▼ "
		}
		add(" "+indent, m.st.muted)
		add(arrow, m.st.muted)
		if heat > 0 {
			add(n.Name+"/", m.st.heat[heat])
		} else {
			add(n.Name+"/", m.nameStyle(n, false))
		}
		switch {
		case n.HasContract:
			add(" ◆", m.st.contract)
		case n.Kind == icm.KindStage:
			add(" ◇", m.st.warn)
		}
		if n.Check != icm.CheckNone {
			mark := map[icm.CheckState]string{icm.CheckPass: " ✓", icm.CheckFail: " ✗", icm.CheckUnknown: " ?"}[n.Check]
			add(mark, m.checkStyle(n.Check))
		}
		switch {
		case m.sortMode == tree.SortSize:
			add(" ["+preview.HumanSize(n.Total)+"]", m.st.muted)
		case heat > 0:
			add(" ["+preview.Ago(n.Latest, m.now)+"]", m.st.heat[heat])
		default:
			add(" ["+preview.Ago(n.Latest, m.now)+"]", m.st.muted)
		}
	} else {
		conn := "├── "
		if isLast {
			conn = "└── "
		}
		add(" "+indent, m.st.muted)
		add(conn, m.st.muted)
		if hot {
			add("[!] ", m.st.hot)
		}
		add(n.Name, m.nameStyle(n, hot))
		if n.Kind == icm.KindPointer {
			add(" → "+icm.EntryFile, m.st.pointer)
		}
	}

	// Right-hand column: age (or size in size order) for files.
	right := ""
	rightStyle := m.st.muted
	if !n.IsDir {
		if m.sortMode == tree.SortSize {
			right = preview.HumanSize(n.Size)
		} else {
			right = preview.Ago(n.ModTime, m.now)
		}
		if hot {
			rightStyle = m.st.heat[heat]
		}
	}

	var plain, styled strings.Builder
	for _, s := range segs {
		plain.WriteString(s.text)
		styled.WriteString(s.style.Render(s.text))
	}
	avail := w - 1 // keep one cell of margin on the right
	if right != "" {
		avail -= ansi.StringWidth(right) + 1
	}
	leftPlain := ansi.Truncate(plain.String(), avail, "…")
	leftStyled := ansi.Truncate(styled.String(), avail, "…")
	pad := avail - ansi.StringWidth(leftPlain)
	if pad < 0 {
		pad = 0
	}
	if selected {
		line := leftPlain + strings.Repeat(" ", pad)
		if right != "" {
			line += " " + right
		}
		return m.st.sel.Render(fit(line, w))
	}
	line := leftStyled + strings.Repeat(" ", pad)
	if right != "" {
		line += " " + rightStyle.Render(right)
	}
	return line
}

func (m *Model) nameStyle(n *tree.Node, hot bool) lipgloss.Style {
	if hot {
		if l := m.heatLevel(n.ModTime); l > 0 {
			return m.st.heat[l]
		}
		return m.st.hot
	}
	switch n.Kind {
	case icm.KindEntry:
		return m.st.entry
	case icm.KindContract:
		return m.st.contract
	case icm.KindMeta, icm.KindPointer, icm.KindIndex:
		return m.st.meta
	case icm.KindCheck:
		return m.checkStyle(n.Check)
	}
	return m.st.text
}

func (m *Model) popupBox() string {
	var lines []string
	for i, sm := range tree.SortModes {
		mark := "  "
		if sm == m.sortMode {
			mark = "● "
		}
		label := mark + sm.Label()
		if i == m.popupIdx {
			lines = append(lines, m.st.sel.Render(fit(" "+label, 18)))
		} else {
			lines = append(lines, m.st.text.Render(fit(" "+label, 18)))
		}
	}
	lines = append(lines, "", m.st.muted.Render(fit(" ↑↓ Enter · Esc", 18)))
	return m.smallBox(" Sort Mode ", lines, 20)
}

func (m *Model) helpBox() string {
	k := func(key, desc string) string {
		return " " + m.st.keyName.Render(fmt.Sprintf("%-10s", key)) + m.st.keyDesc.Render(desc)
	}
	lines := []string{
		k("↑ ↓ j k", "move"),
		k("← →", "collapse / expand, or go to parent"),
		k("Enter", "open folder, or read the file"),
		k("Tab", "switch between tree and view"),
		k("PgUp PgDn", "page (scroll the view when it has focus)"),
		k("s", "sort: name, most recent, size, type"),
		k("t", "tree or flat list of newest files"),
		k("r", "raw Markdown or rendered"),
		k("/", "filter by name (Esc clears)"),
		k("f", "follow the newest written file"),
		k("d", "diff: changes since the session started"),
		k("e", "list of files written this session"),
		k("[ ]", "step to the older / newer edited file"),
		k("c", "start a new session (new diff baseline)"),
		k("o", "ICM stage summary and next stage"),
		k(".", "show or hide dot files"),
		k("T", "next colour theme (--theme picks one at start)"),
		k("R", "rescan now"),
		k("q", "quit"),
		"",
		" " + m.st.hot.Render("[!]") + m.st.keyDesc.Render(fmt.Sprintf("  written in the last %s; colour fades", m.opt.Hot)),
		" " + m.st.live.Render("+3") + " " + m.st.fail.Render("−1") + m.st.keyDesc.Render(" lines added / removed this session"),
		" " + m.st.contract.Render("◆") + m.st.keyDesc.Render("    folder has a CONTEXT.md contract"),
		" " + m.st.warn.Render("◇") + m.st.keyDesc.Render("    stage folder with no CONTEXT.md"),
		" " + m.st.live.Render("✓") + " " + m.st.fail.Render("✗") + m.st.keyDesc.Render("  check.md says pass / fail"),
		" " + m.st.keyDesc.Render("[2m]  newest write inside a folder"),
		"",
		" " + m.st.muted.Render("Press any key to close"),
	}
	return m.smallBox(" Help ", lines, 56)
}

func (m *Model) smallBox(title string, lines []string, w int) string {
	bc := m.st.text
	inner := w - 2
	t := m.st.popupTitle.Render(title)
	fill := inner - 1 - lipgloss.Width(t)
	if fill < 0 {
		fill = 0
	}
	var b strings.Builder
	b.WriteString(bc.Render("┌─") + t + bc.Render(strings.Repeat("─", fill)+"┐"))
	for _, l := range lines {
		b.WriteString("\n" + bc.Render("│") + fit(l, inner) + bc.Render("│"))
	}
	b.WriteString("\n" + bc.Render("└"+strings.Repeat("─", inner)+"┘"))
	return b.String()
}

// overlay draws box over the centre of base.
func overlay(base, box string, w, h int) string {
	bl := strings.Split(base, "\n")
	ol := strings.Split(box, "\n")
	bw := 0
	for _, l := range ol {
		if x := ansi.StringWidth(l); x > bw {
			bw = x
		}
	}
	x := (w - bw) / 2
	y := (h - len(ol)) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	for i, l := range ol {
		row := y + i
		if row >= len(bl) {
			break
		}
		line := bl[row]
		lw := ansi.StringWidth(line)
		leftPart := ansi.Truncate(line, x, "")
		if pad := x - ansi.StringWidth(leftPart); pad > 0 {
			leftPart += strings.Repeat(" ", pad)
		}
		rightPart := ""
		if lw > x+bw {
			rightPart = ansi.TruncateLeft(line, x+bw, "")
		}
		bl[row] = leftPart + l + rightPart
	}
	return strings.Join(bl, "\n")
}
