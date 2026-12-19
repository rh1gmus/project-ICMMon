package ui

import "github.com/charmbracelet/lipgloss"

// Theme holds every colour and style the interface uses, so the look can be
// changed in one place. The default follows docs/mockup.jpg: a dark theme with
// a cyan accent and orange for files written in the last minute.
type Theme struct {
	Accent    lipgloss.Color // cyan: selection, title bar, headers
	Hot       lipgloss.Color // orange: recently written files
	Live      lipgloss.Color // green: the LIVE dot, passing checks
	Fail      lipgloss.Color // red: failing checks
	Warn      lipgloss.Color // yellow: stage folders with no CONTEXT.md
	Text      lipgloss.Color
	Muted     lipgloss.Color // ages, tree lines, meta folders
	Border    lipgloss.Color
	BorderHot lipgloss.Color // border of the focused pane
	BarBg     lipgloss.Color // title bar background
	BarFg     lipgloss.Color
	SelBg     lipgloss.Color // selected row background
	SelFg     lipgloss.Color
	PopupBg   lipgloss.Color
}

// DefaultTheme is the dark, cyan-accented theme from the mockup.
var DefaultTheme = Theme{
	Accent:    lipgloss.Color("#22C3D6"),
	Hot:       lipgloss.Color("#F5A623"),
	Live:      lipgloss.Color("#3DDC84"),
	Fail:      lipgloss.Color("#FF5F56"),
	Warn:      lipgloss.Color("#E5C07B"),
	Text:      lipgloss.Color("#D7DAE0"),
	Muted:     lipgloss.Color("#7A8290"),
	Border:    lipgloss.Color("#4B5263"),
	BorderHot: lipgloss.Color("#22C3D6"),
	BarBg:     lipgloss.Color("#0E5E6F"),
	BarFg:     lipgloss.Color("#E6F7FA"),
	SelBg:     lipgloss.Color("#22C3D6"),
	SelFg:     lipgloss.Color("#0B1015"),
	PopupBg:   lipgloss.Color("#151A21"),
}

type styles struct {
	bar, barSep, barLive, barPoll, barICM lipgloss.Style
	paneTitle, paneTag                    lipgloss.Style
	text, muted, accent, hot, live, fail  lipgloss.Style
	warn, entry, contract, meta, pointer  lipgloss.Style
	sel                                   lipgloss.Style
	keyName, keyDesc                      lipgloss.Style
	popup, popupTitle                     lipgloss.Style
}

func newStyles(t Theme) styles {
	base := lipgloss.NewStyle()
	return styles{
		bar:        base.Background(t.BarBg).Foreground(t.BarFg).Bold(true),
		barSep:     base.Background(t.BarBg).Foreground(t.BarFg),
		barLive:    base.Background(t.BarBg).Foreground(t.Live).Bold(true),
		barPoll:    base.Background(t.BarBg).Foreground(t.Warn).Bold(true),
		barICM:     base.Background(t.BarBg).Foreground(t.BarFg),
		paneTitle:  base.Foreground(t.Text).Bold(true),
		paneTag:    base.Foreground(t.Muted),
		text:       base.Foreground(t.Text),
		muted:      base.Foreground(t.Muted),
		accent:     base.Foreground(t.Accent),
		hot:        base.Foreground(t.Hot),
		live:       base.Foreground(t.Live),
		fail:       base.Foreground(t.Fail),
		warn:       base.Foreground(t.Warn),
		entry:      base.Foreground(t.Accent).Bold(true),
		contract:   base.Foreground(t.Accent),
		meta:       base.Foreground(t.Muted).Italic(true),
		pointer:    base.Foreground(t.Muted),
		sel:        base.Background(t.SelBg).Foreground(t.SelFg),
		keyName:    base.Foreground(t.Text).Bold(true),
		keyDesc:    base.Foreground(t.Muted),
		popup:      base.Border(lipgloss.RoundedBorder()).BorderForeground(t.Text).Background(t.PopupBg).Padding(0, 2),
		popupTitle: base.Foreground(t.Text).Bold(true),
	}
}
