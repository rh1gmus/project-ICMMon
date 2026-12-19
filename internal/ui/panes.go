package ui

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/rh1gmus/project-ICMMon/internal/diff"
	"github.com/rh1gmus/project-ICMMon/internal/icm"
	"github.com/rh1gmus/project-ICMMon/internal/preview"
	"github.com/rh1gmus/project-ICMMon/internal/session"
	"github.com/rh1gmus/project-ICMMon/internal/tree"
)

// diffContext is how many unchanged lines show around each change.
const diffContext = 3

// diffView shows what changed in one file since the session started.
func (m *Model) diffView(rel, path string) string {
	if m.sess == nil {
		if m.sessPending {
			return m.st.muted.Render("Taking a snapshot of the workspace. The diff shows once it is done.")
		}
		return m.st.muted.Render("No edit session yet. Press c to start one; diffs count from then.")
	}
	since := m.sess.Start.Format("15:04:05")
	base, ok := m.sess.Baseline(rel)
	if !ok {
		return m.st.muted.Render("There is no snapshot of this file from " + since + ".")
	}
	if base.TooBig {
		return m.st.warn.Render(fmt.Sprintf("This file was over %s when the session started, so its text wasn't kept and there is no diff.", preview.HumanSize(sessionLimit(m.opt.Limits))))
	}
	cur, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return m.st.fail.Render("Can't read this file: " + err.Error())
	}
	if int64(len(cur)) > sessionLimit(m.opt.Limits) {
		return m.st.warn.Render("This file is too large to diff.")
	}
	if bytes.IndexByte(cur, 0) >= 0 || bytes.IndexByte(base.Data, 0) >= 0 {
		if bytes.Equal(cur, base.Data) {
			return m.st.muted.Render("Binary file, unchanged since " + since + ".")
		}
		return m.st.warn.Render("Binary file, changed since " + since + ".")
	}
	r := diff.Compare(string(base.Data), string(cur), diffContext)

	var b strings.Builder
	head := "Changes since " + since
	switch {
	case !base.Existed && exists:
		head = "New file since " + since
	case base.Existed && !exists:
		head = "Deleted since " + since
	case !base.Existed && !exists:
		return m.st.muted.Render("This file was created and deleted again since " + since + ".")
	}
	if !r.Changed() {
		return m.st.muted.Render("No changes since " + since + ".")
	}
	b.WriteString(m.st.paneTitle.Render(head) + "  " + m.st.live.Render(fmt.Sprintf("+%d", r.Added)) + " " + m.st.fail.Render(fmt.Sprintf("−%d", r.Removed)))
	if t, ok := m.sess.Touch(rel); ok && t.Writes > 1 {
		b.WriteString(m.st.muted.Render(fmt.Sprintf("  ·  %d writes", t.Writes)))
	}
	b.WriteString("\n")
	if r.Approx {
		b.WriteString(m.st.muted.Render("Too many changes to match line by line: showing old text removed and new text added.") + "\n")
	}
	w := m.vp.Width - 1
	if w < 10 {
		w = 10
	}
	for _, h := range r.Hunks {
		b.WriteString("\n" + m.st.accent.Render(fmt.Sprintf("@@ -%d,%d +%d,%d @@", h.OldStart, h.OldLines, h.NewStart, h.NewLines)) + "\n")
		for _, l := range h.Lines {
			text := strings.ReplaceAll(l.Text, "\t", "    ")
			switch l.Kind {
			case diff.Insert:
				b.WriteString(m.st.live.Render(ansi.Truncate("+ "+text, w, "…")))
			case diff.Delete:
				b.WriteString(m.st.fail.Render(ansi.Truncate("- "+text, w, "…")))
			default:
				b.WriteString(m.st.text.Render(ansi.Truncate("  "+text, w, "…")))
			}
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func sessionLimit(l session.Limits) int64 {
	if l.PerFile > 0 {
		return l.PerFile
	}
	return session.DefaultLimits.PerFile
}

// stageRow is one ICM stage in the summary.
type stageRow struct {
	node   *tree.Node
	edited int
}

// stages lists every numbered stage folder, in workspace order.
func (m *Model) stages() []stageRow {
	if m.res == nil {
		return nil
	}
	var out []stageRow
	var walk func(n *tree.Node)
	walk = func(n *tree.Node) {
		for _, c := range n.Children {
			if !c.IsDir {
				continue
			}
			if c.Kind == icm.KindStage {
				out = append(out, stageRow{node: c})
			}
			walk(c)
		}
	}
	walk(m.res.Root)
	sort.SliceStable(out, func(i, j int) bool { return tree.NaturalLess(out[i].node.Rel, out[j].node.Rel) })
	if m.sess != nil {
		for _, t := range m.sess.Touched() {
			for i := range out {
				if strings.HasPrefix(t.Rel, out[i].node.Rel+"/") {
					out[i].edited++
				}
			}
		}
	}
	return out
}

// nextStage is the first stage whose check doesn't pass, or nil when every
// stage passes.
func nextStage(rows []stageRow) *stageRow {
	for i := range rows {
		if rows[i].node.Check != icm.CheckPass {
			return &rows[i]
		}
	}
	return nil
}

// stageSummary draws one line per stage with its contract, check and recent
// activity, and names the stage to work on next.
func (m *Model) stageSummary() string {
	rows := m.stages()
	var b strings.Builder
	b.WriteString(m.st.paneTitle.Render("ICM stages") + "\n\n")
	if len(rows) == 0 {
		b.WriteString(m.st.muted.Render("No numbered stage folders (NN_name) here, so there is no stage summary.\nPress o to go back to the file."))
		return b.String()
	}
	nameW := len("Stage")
	for _, r := range rows {
		if w := ansi.StringWidth(r.node.Rel); w > nameW {
			nameW = w
		}
	}
	if max := m.vp.Width - 40; nameW > max && max > 8 {
		nameW = max
	}
	cell := func(s string, w int) string { return fit(s, w) }
	b.WriteString(m.st.muted.Render(cell("Stage", nameW)+"  "+cell("Contract", 10)+cell("Check", 9)+cell("Last write", 12)+"Edited") + "\n")
	for _, r := range rows {
		n := r.node
		contract := m.st.contract.Render(cell("◆ yes", 10))
		if !n.HasContract {
			contract = m.st.warn.Render(cell("◇ missing", 10))
		}
		check := m.st.muted.Render(cell("—", 9))
		if n.Check != icm.CheckNone {
			mark := map[icm.CheckState]string{icm.CheckPass: "✓ pass", icm.CheckFail: "✗ fail", icm.CheckUnknown: "? unclear"}[n.Check]
			check = m.checkStyle(n.Check).Render(cell(mark, 9))
		}
		name := ansi.Truncate(n.Rel, nameW, "…")
		nameS := m.st.text.Render(cell(name, nameW))
		if lvl := m.heatLevel(n.Latest); lvl > 0 {
			nameS = m.st.heat[lvl].Render(cell(name, nameW))
		}
		edited := m.st.muted.Render("—")
		if r.edited > 0 {
			edited = m.st.hot.Render(fmt.Sprintf("%d files", r.edited))
			if r.edited == 1 {
				edited = m.st.hot.Render("1 file")
			}
		}
		b.WriteString(nameS + "  " + contract + check + m.st.muted.Render(cell(preview.Ago(n.Latest, m.now), 12)) + edited + "\n")
	}
	b.WriteString("\n")
	if next := nextStage(rows); next != nil {
		why := "no check.md yet"
		switch next.node.Check {
		case icm.CheckFail:
			why = "its check says fail"
			if next.node.CheckReason != "" {
				why += ": " + next.node.CheckReason
			}
		case icm.CheckUnknown:
			why = "its check.md doesn't start with pass or fail"
		}
		b.WriteString(m.st.accent.Render("Next stage: "+next.node.Rel) + m.st.muted.Render(" ("+why+")") + "\n")
	} else {
		b.WriteString(m.st.live.Render("Every stage's check passes.") + "\n")
	}
	if m.res.Root.HasContract {
		b.WriteString(m.st.muted.Render("Workspace CONTEXT.md: present") + "\n")
	}
	b.WriteString("\n" + m.st.muted.Render("Press o to go back to the file."))
	return b.String()
}
