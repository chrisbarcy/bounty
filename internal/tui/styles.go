package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/chris/bounty-board/internal/model"
)

type uiTheme struct {
	name string

	primary lipgloss.TerminalColor // Main accent (borders, headings, cursor)
	accent  lipgloss.TerminalColor // Secondary accent (selected text, medium diff, sort label)
	danger  lipgloss.TerminalColor // High/urgent/hard/delete
	success lipgloss.TerminalColor // Easy/reward/playing
	info    lipgloss.TerminalColor // Tags/filter
	repeat  lipgloss.TerminalColor // Repeatable badge
	text    lipgloss.TerminalColor // Primary text
	subtle  lipgloss.TerminalColor // Secondary text
	muted   lipgloss.TerminalColor // Inactive borders / dim hints
	badgeFg lipgloss.TerminalColor // Contrasting text on solid pills
}

func resolveTheme(useTerminalColors bool, name string) uiTheme {
	if useTerminalColors {
		return getTerminalMappedTheme(name)
	}
	return getNamedTheme(name)
}

// getTerminalMappedTheme preserves each coding theme's color personality/roles
// while strictly mapping onto the user's native ANSI 0-15 terminal palette.
func getTerminalMappedTheme(name string) uiTheme {
	switch model.NormalizeTheme(name) {
	case model.ThemeGruvbox:
		return uiTheme{
			name:    model.ThemeGruvbox,
			primary: lipgloss.Color("3"),  // Warm Yellow
			accent:  lipgloss.Color("11"), // Bright Yellow
			danger:  lipgloss.Color("9"),  // Bright Red
			success: lipgloss.Color("2"),  // Green
			info:    lipgloss.Color("6"),  // Aqua
			repeat:  lipgloss.Color("5"),  // Purple
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeTokyoNight:
		return uiTheme{
			name:    model.ThemeTokyoNight,
			primary: lipgloss.Color("4"),  // Blue
			accent:  lipgloss.Color("13"), // Bright Magenta
			danger:  lipgloss.Color("1"),  // Red
			success: lipgloss.Color("2"),  // Green
			info:    lipgloss.Color("6"),  // Cyan
			repeat:  lipgloss.Color("5"),  // Magenta
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeAyuDark:
		return uiTheme{
			name:    model.ThemeAyuDark,
			primary: lipgloss.Color("6"),  // Cyan
			accent:  lipgloss.Color("11"), // Bright Amber/Yellow
			danger:  lipgloss.Color("9"),  // Bright Red
			success: lipgloss.Color("10"), // Bright Green
			info:    lipgloss.Color("12"), // Bright Blue
			repeat:  lipgloss.Color("5"),  // Purple
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeRosePine:
		return uiTheme{
			name:    model.ThemeRosePine,
			primary: lipgloss.Color("9"),  // Rose / Bright Red
			accent:  lipgloss.Color("3"),  // Gold / Yellow
			danger:  lipgloss.Color("1"),  // Love / Red
			success: lipgloss.Color("6"),  // Pine / Cyan
			info:    lipgloss.Color("13"), // Iris / Bright Magenta
			repeat:  lipgloss.Color("5"),  // Magenta
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeEverforest:
		return uiTheme{
			name:    model.ThemeEverforest,
			primary: lipgloss.Color("2"),  // Forest Green
			accent:  lipgloss.Color("3"),  // Warm Yellow
			danger:  lipgloss.Color("1"),  // Red
			success: lipgloss.Color("10"), // Bright Green
			info:    lipgloss.Color("6"),  // Aqua
			repeat:  lipgloss.Color("5"),  // Magenta
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeCatppuccin:
		return uiTheme{
			name:    model.ThemeCatppuccin,
			primary: lipgloss.Color("12"), // Bright Blue
			accent:  lipgloss.Color("13"), // Mauve / Pink
			danger:  lipgloss.Color("9"),  // Bright Red
			success: lipgloss.Color("10"), // Bright Green
			info:    lipgloss.Color("14"), // Teal
			repeat:  lipgloss.Color("11"), // Yellow
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	case model.ThemeDracula:
		return uiTheme{
			name:    model.ThemeDracula,
			primary: lipgloss.Color("13"), // Pink / Magenta
			accent:  lipgloss.Color("11"), // Yellow
			danger:  lipgloss.Color("9"),  // Red
			success: lipgloss.Color("10"), // Bright Green
			info:    lipgloss.Color("14"), // Bright Cyan
			repeat:  lipgloss.Color("5"),  // Purple
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),
			muted:   lipgloss.Color("8"),
			badgeFg: lipgloss.Color("0"),
		}
	default: // Nord: blues, cyans, and whites
		return uiTheme{
			name:    model.ThemeNord,
			primary: lipgloss.Color("12"), // Frost Blue
			accent:  lipgloss.Color("15"), // Snow White
			danger:  lipgloss.Color("1"),  // Aurora Red
			success: lipgloss.Color("6"),  // Frost Cyan
			info:    lipgloss.Color("14"), // Bright Ice Cyan
			repeat:  lipgloss.Color("4"),  // Deep Blue
			text:    lipgloss.NoColor{},
			subtle:  lipgloss.Color("7"),  // White
			muted:   lipgloss.Color("8"),  // Polar Gray
			badgeFg: lipgloss.Color("0"),
		}
	}
}

func getNamedTheme(name string) uiTheme {
	switch model.NormalizeTheme(name) {
	case model.ThemeGruvbox:
		return uiTheme{
			name:    model.ThemeGruvbox,
			primary: lipgloss.Color("#83A598"), // Blue/Aqua
			accent:  lipgloss.Color("#FABD2F"), // Yellow
			danger:  lipgloss.Color("#FB4934"), // Red
			success: lipgloss.Color("#B8BB26"), // Green
			info:    lipgloss.Color("#8EC07C"), // Aqua
			repeat:  lipgloss.Color("#D3869B"), // Purple
			text:    lipgloss.Color("#EBDBB2"), // Fg
			subtle:  lipgloss.Color("#BDAE93"), // Fg3
			muted:   lipgloss.Color("#928374"), // Gray
			badgeFg: lipgloss.Color("#282828"), // Bg0
		}
	case model.ThemeTokyoNight:
		return uiTheme{
			name:    model.ThemeTokyoNight,
			primary: lipgloss.Color("#7AA2F7"), // Blue
			accent:  lipgloss.Color("#E0AF68"), // Yellow
			danger:  lipgloss.Color("#F7768E"), // Red
			success: lipgloss.Color("#9ECE6A"), // Green
			info:    lipgloss.Color("#7DCFFF"), // Cyan
			repeat:  lipgloss.Color("#BB9AF7"), // Purple
			text:    lipgloss.Color("#C0CAF5"), // Fg
			subtle:  lipgloss.Color("#9AA5CE"), // FgDark
			muted:   lipgloss.Color("#565F89"), // Comment
			badgeFg: lipgloss.Color("#1A1B26"), // Bg
		}
	case model.ThemeAyuDark:
		return uiTheme{
			name:    model.ThemeAyuDark,
			primary: lipgloss.Color("#59C2FF"), // Blue
			accent:  lipgloss.Color("#FFB454"), // Orange/Yellow
			danger:  lipgloss.Color("#F07178"), // Red
			success: lipgloss.Color("#AAD94C"), // Green
			info:    lipgloss.Color("#95E6CB"), // Cyan
			repeat:  lipgloss.Color("#D2A6FF"), // Purple
			text:    lipgloss.Color("#BFBDB6"), // Fg
			subtle:  lipgloss.Color("#8A9199"), // Subtext
			muted:   lipgloss.Color("#565B66"), // Comment
			badgeFg: lipgloss.Color("#0B0E14"), // Bg
		}
	case model.ThemeRosePine:
		return uiTheme{
			name:    model.ThemeRosePine,
			primary: lipgloss.Color("#9CCFD8"), // Foam
			accent:  lipgloss.Color("#F6C177"), // Gold
			danger:  lipgloss.Color("#EB6F92"), // Love
			success: lipgloss.Color("#31748F"), // Pine
			info:    lipgloss.Color("#9CCFD8"), // Foam
			repeat:  lipgloss.Color("#C4A7E7"), // Iris
			text:    lipgloss.Color("#E0DEF4"), // Text
			subtle:  lipgloss.Color("#908CAA"), // Subtle
			muted:   lipgloss.Color("#6E6A86"), // Muted
			badgeFg: lipgloss.Color("#191724"), // Base
		}
	case model.ThemeEverforest:
		return uiTheme{
			name:    model.ThemeEverforest,
			primary: lipgloss.Color("#7FBBB3"), // Blue
			accent:  lipgloss.Color("#DBBC7F"), // Yellow
			danger:  lipgloss.Color("#E67E80"), // Red
			success: lipgloss.Color("#A7C080"), // Green
			info:    lipgloss.Color("#83C092"), // Aqua
			repeat:  lipgloss.Color("#D699B6"), // Purple
			text:    lipgloss.Color("#D3C6AA"), // Fg
			subtle:  lipgloss.Color("#9DA9A0"), // Grey2
			muted:   lipgloss.Color("#7A8478"), // Grey0
			badgeFg: lipgloss.Color("#2D353B"), // Bg0
		}
	case model.ThemeCatppuccin:
		return uiTheme{
			name:    model.ThemeCatppuccin,
			primary: lipgloss.Color("#89B4FA"), // Blue
			accent:  lipgloss.Color("#F9E2AF"), // Yellow
			danger:  lipgloss.Color("#F38BA8"), // Red
			success: lipgloss.Color("#A6E3A1"), // Green
			info:    lipgloss.Color("#94E2D5"), // Teal
			repeat:  lipgloss.Color("#CBA6F7"), // Mauve
			text:    lipgloss.Color("#CDD6F4"), // Text
			subtle:  lipgloss.Color("#A6ADC8"), // Subtext0
			muted:   lipgloss.Color("#6C7086"), // Overlay0
			badgeFg: lipgloss.Color("#1E1E2E"), // Base
		}
	case model.ThemeDracula:
		return uiTheme{
			name:    model.ThemeDracula,
			primary: lipgloss.Color("#8BE9FD"), // Cyan
			accent:  lipgloss.Color("#F1FA8C"), // Yellow
			danger:  lipgloss.Color("#FF5555"), // Red
			success: lipgloss.Color("#50FA7B"), // Green
			info:    lipgloss.Color("#BD93F9"), // Purple
			repeat:  lipgloss.Color("#FF79C6"), // Pink
			text:    lipgloss.Color("#F8F8F2"), // Fg
			subtle:  lipgloss.Color("#BFBFBF"), // Subtle
			muted:   lipgloss.Color("#6272A4"), // Comment
			badgeFg: lipgloss.Color("#282A36"), // Bg
		}
	default: // Nord
		return uiTheme{
			name:    model.ThemeNord,
			primary: lipgloss.Color("#88C0D0"), // Nord8 Frost Blue
			accent:  lipgloss.Color("#ECEFF4"), // Nord6 Snow White
			danger:  lipgloss.Color("#BF616A"), // Nord11 Aurora Red
			success: lipgloss.Color("#8FBCBB"), // Nord7 Frost Teal
			info:    lipgloss.Color("#81A1C1"), // Nord9 Frost Blue
			repeat:  lipgloss.Color("#5E81AC"), // Nord10 Deep Blue
			text:    lipgloss.Color("#ECEFF4"), // Nord6 Snow Storm
			subtle:  lipgloss.Color("#D8DEE9"), // Nord4 Snow Storm
			muted:   lipgloss.Color("#616E88"), // Nord3 Polar Night
			badgeFg: lipgloss.Color("#2E3440"), // Nord0 Polar Night
		}
	}
}

func (th uiTheme) appTitle() lipgloss.Style {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(th.badgeFg).
		Background(th.primary).
		Padding(0, 1)
}

func (th uiTheme) timerPlaying() lipgloss.Style {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(th.badgeFg).
		Background(th.success).
		Padding(0, 1)
}

func (th uiTheme) timerPaused() lipgloss.Style {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(th.badgeFg).
		Background(th.accent).
		Padding(0, 1)
}

func (th uiTheme) timerEmpty() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(th.muted).
		Padding(0, 1)
}

func (th uiTheme) panel(active bool) lipgloss.Style {
	borderColor := th.muted
	if active {
		borderColor = th.primary
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1)
}

func (th uiTheme) modalBox() lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.primary).
		Padding(1, 2)
}

func (th uiTheme) tab(active bool) lipgloss.Style {
	if active {
		return lipgloss.NewStyle().Bold(true).Foreground(th.primary).Underline(true)
	}
	return lipgloss.NewStyle().Foreground(th.muted)
}

func (th uiTheme) selectedRow() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(th.accent)
}

func (th uiTheme) normalRow() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.text)
}

func (th uiTheme) subtleText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.subtle)
}

func (th uiTheme) mutedText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.muted)
}

func (th uiTheme) tagText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.info)
}

func (th uiTheme) repeatBadge() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.repeat).Bold(true)
}

func (th uiTheme) rewardText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.success).Bold(true)
}

func (th uiTheme) overdueText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.danger).Bold(true)
}

func (th uiTheme) dueTodayText() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.accent).Bold(true)
}

func (th uiTheme) toast(kind toastKind) lipgloss.Style {
	switch kind {
	case toastSuccess:
		return lipgloss.NewStyle().Foreground(th.success).Bold(true)
	case toastAlert:
		return lipgloss.NewStyle().Foreground(th.danger).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(th.primary).Bold(true)
	}
}

func (th uiTheme) helpKey() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.primary).Bold(true)
}

func (th uiTheme) helpDesc() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.muted)
}

func (th uiTheme) difficultyBadge(d model.Difficulty) string {
	switch d {
	case model.DifficultyEasy:
		return lipgloss.NewStyle().Foreground(th.success).Bold(true).Render("EASY")
	case model.DifficultyMedium:
		return lipgloss.NewStyle().Foreground(th.accent).Bold(true).Render("MED")
	case model.DifficultyHard:
		return lipgloss.NewStyle().Foreground(th.danger).Bold(true).Render("HARD")
	default:
		return string(d)
	}
}

func (th uiTheme) priorityBadge(p model.Priority) string {
	switch p {
	case model.PriorityUrgent:
		return lipgloss.NewStyle().Foreground(th.danger).Bold(true).Render("!!!")
	case model.PriorityHigh:
		return lipgloss.NewStyle().Foreground(th.accent).Bold(true).Render("!! ")
	case model.PriorityMedium:
		return lipgloss.NewStyle().Foreground(th.primary).Render("!  ")
	case model.PriorityLow:
		return lipgloss.NewStyle().Foreground(th.muted).Render("·  ")
	default:
		return "   "
	}
}

func (th uiTheme) swatches() string {
	dot := func(c lipgloss.TerminalColor) string {
		return lipgloss.NewStyle().Foreground(c).Render("●")
	}
	return dot(th.primary) + " " + dot(th.accent) + " " + dot(th.success) + " " + dot(th.danger) + " " + dot(th.repeat)
}
