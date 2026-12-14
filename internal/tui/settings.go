package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/chris/bounty-board/internal/model"
)

type settingsField int

const (
	sfUseTermColors settingsField = iota
	sfTheme
	sfBaseConstant
	sfEasyMult
	sfMediumMult
	sfHardMult
	sfTerminalBell
	sfDesktopNotify
	sfSave
	sfCount
)

type settingsModal struct {
	focus         settingsField
	useTermColors bool
	themeIdx      int
	baseIn        textinput.Model
	easyIn        textinput.Model
	medIn         textinput.Model
	hardIn        textinput.Model
	terminalBell  bool
	desktopNotify bool
	errMsg        string
}

func newSettingsModal(cfg model.Settings) settingsModal {
	mk := func(val float64) textinput.Model {
		ti := textinput.New()
		ti.CharLimit = 8
		ti.Width = 10
		ti.SetValue(strconv.FormatFloat(val, 'f', -1, 64))
		return ti
	}
	themeIdx := 0
	norm := model.NormalizeTheme(cfg.Theme)
	for i, th := range model.AllThemes {
		if th == norm {
			themeIdx = i
			break
		}
	}
	m := settingsModal{
		focus:         sfUseTermColors,
		useTermColors: cfg.UseTerminalColors,
		themeIdx:      themeIdx,
		baseIn:        mk(cfg.BaseConstant),
		easyIn:        mk(cfg.EasyMultiplier),
		medIn:         mk(cfg.MediumMultiplier),
		hardIn:        mk(cfg.HardMultiplier),
		terminalBell:  cfg.TerminalBell,
		desktopNotify: cfg.DesktopNotify,
	}
	m.syncFocus()
	return m
}

func (m *settingsModal) syncFocus() {
	m.baseIn.Blur()
	m.easyIn.Blur()
	m.medIn.Blur()
	m.hardIn.Blur()
	switch m.focus {
	case sfBaseConstant:
		m.baseIn.Focus()
	case sfEasyMult:
		m.easyIn.Focus()
	case sfMediumMult:
		m.medIn.Focus()
	case sfHardMult:
		m.hardIn.Focus()
	}
}

func (m *settingsModal) moveFocus(delta int) {
	next := (int(m.focus) + delta + int(sfCount)) % int(sfCount)
	m.focus = settingsField(next)
	m.syncFocus()
}

func (m *settingsModal) selectedTheme() string {
	return model.AllThemes[m.themeIdx]
}

func (m *settingsModal) update(msg tea.KeyMsg) (*model.Settings, bool, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return nil, true, nil
	case "ctrl+s":
		cfg, err := m.build()
		if err != nil {
			m.errMsg = err.Error()
			return nil, false, nil
		}
		return &cfg, false, nil
	case "R":
		def := model.DefaultSettings()
		m.useTermColors = def.UseTerminalColors
		m.themeIdx = 0
		m.baseIn.SetValue(strconv.FormatFloat(def.BaseConstant, 'f', -1, 64))
		m.easyIn.SetValue(strconv.FormatFloat(def.EasyMultiplier, 'f', -1, 64))
		m.medIn.SetValue(strconv.FormatFloat(def.MediumMultiplier, 'f', -1, 64))
		m.hardIn.SetValue(strconv.FormatFloat(def.HardMultiplier, 'f', -1, 64))
		m.terminalBell = def.TerminalBell
		m.desktopNotify = def.DesktopNotify
		m.errMsg = ""
		return nil, false, nil
	case "tab", "down":
		m.moveFocus(1)
		return nil, false, nil
	case "shift+tab", "up":
		m.moveFocus(-1)
		return nil, false, nil
	}

	switch m.focus {
	case sfUseTermColors:
		switch msg.String() {
		case "j":
			m.moveFocus(1)
			return nil, false, nil
		case "k":
			m.moveFocus(-1)
			return nil, false, nil
		case " ", "left", "right", "h", "l":
			m.useTermColors = !m.useTermColors
			return nil, false, nil
		case "enter":
			m.moveFocus(1)
			return nil, false, nil
		}
		return nil, false, nil
	case sfTheme:
		switch msg.String() {
		case "j":
			m.moveFocus(1)
			return nil, false, nil
		case "k":
			m.moveFocus(-1)
			return nil, false, nil
		case "left", "h":
			m.themeIdx = (m.themeIdx - 1 + len(model.AllThemes)) % len(model.AllThemes)
			return nil, false, nil
		case "right", "l", " ":
			m.themeIdx = (m.themeIdx + 1) % len(model.AllThemes)
			return nil, false, nil
		case "enter":
			m.moveFocus(1)
			return nil, false, nil
		}
		return nil, false, nil
	case sfTerminalBell:
		switch msg.String() {
		case "j":
			m.moveFocus(1)
			return nil, false, nil
		case "k":
			m.moveFocus(-1)
			return nil, false, nil
		case " ", "left", "right", "h", "l":
			m.terminalBell = !m.terminalBell
			return nil, false, nil
		case "enter":
			m.moveFocus(1)
			return nil, false, nil
		}
		return nil, false, nil
	case sfDesktopNotify:
		switch msg.String() {
		case "j":
			m.moveFocus(1)
			return nil, false, nil
		case "k":
			m.moveFocus(-1)
			return nil, false, nil
		case " ", "left", "right", "h", "l":
			m.desktopNotify = !m.desktopNotify
			return nil, false, nil
		case "enter":
			m.moveFocus(1)
			return nil, false, nil
		}
		return nil, false, nil
	case sfSave:
		switch msg.String() {
		case "j":
			m.moveFocus(1)
			return nil, false, nil
		case "k":
			m.moveFocus(-1)
			return nil, false, nil
		case "enter", " ":
			cfg, err := m.build()
			if err != nil {
				m.errMsg = err.Error()
				return nil, false, nil
			}
			return &cfg, false, nil
		}
		return nil, false, nil
	default:
		if msg.String() == "enter" {
			m.moveFocus(1)
			return nil, false, nil
		}
	}

	if len(msg.Runes) == 1 {
		r := msg.Runes[0]
		if (r < '0' || r > '9') && r != '.' {
			return nil, false, nil
		}
	}

	var cmd tea.Cmd
	switch m.focus {
	case sfBaseConstant:
		m.baseIn, cmd = m.baseIn.Update(msg)
	case sfEasyMult:
		m.easyIn, cmd = m.easyIn.Update(msg)
	case sfMediumMult:
		m.medIn, cmd = m.medIn.Update(msg)
	case sfHardMult:
		m.hardIn, cmd = m.hardIn.Update(msg)
	}
	m.errMsg = ""
	return nil, false, cmd
}

func (m *settingsModal) build() (model.Settings, error) {
	parsePos := func(name, val string) (float64, error) {
		f, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || f <= 0 {
			return 0, fmt.Errorf("%s must be a positive number", name)
		}
		return f, nil
	}
	base, err := parsePos("base constant", m.baseIn.Value())
	if err != nil {
		return model.Settings{}, err
	}
	easy, err := parsePos("easy multiplier", m.easyIn.Value())
	if err != nil {
		return model.Settings{}, err
	}
	med, err := parsePos("medium multiplier", m.medIn.Value())
	if err != nil {
		return model.Settings{}, err
	}
	hard, err := parsePos("hard multiplier", m.hardIn.Value())
	if err != nil {
		return model.Settings{}, err
	}
	return model.Settings{
		BaseConstant:      base,
		EasyMultiplier:    easy,
		MediumMultiplier:  med,
		HardMultiplier:    hard,
		TerminalBell:      m.terminalBell,
		DesktopNotify:     m.desktopNotify,
		UseTerminalColors: m.useTermColors,
		Theme:             m.selectedTheme(),
	}, nil
}

func (m *settingsModal) view(maxWidth int) string {
	th := resolveTheme(m.useTermColors, m.selectedTheme())

	label := func(fld settingsField, text string) string {
		st := th.subtleText().Width(24)
		if m.focus == fld {
			st = lipgloss.NewStyle().Foreground(th.primary).Bold(true).Width(24)
		}
		return st.Render(text)
	}

	themeName := model.ThemeLabel(m.selectedTheme())
	themeBadge := lipgloss.NewStyle().Bold(true).Foreground(th.accent).Render(fmt.Sprintf("◀ %s ▶", themeName))
	if m.focus == sfTheme {
		themeBadge = lipgloss.NewStyle().Bold(true).Foreground(th.badgeFg).Background(th.primary).Padding(0, 1).Render(fmt.Sprintf("◀ %s ▶", themeName))
	}
	modeTag := "Hex"
	if m.useTermColors {
		modeTag = "ANSI"
	}
	themeVal := fmt.Sprintf("%s  %s  %s",
		themeBadge,
		th.swatches(),
		th.mutedText().Render(fmt.Sprintf("(%d/%d • %s)", m.themeIdx+1, len(model.AllThemes), modeTag)),
	)

	toggle := func(focused, on bool) string {
		txt := "[ ] Off"
		if on {
			txt = "[✓] On"
		}
		if focused {
			return lipgloss.NewStyle().Foreground(th.success).Bold(true).Render(txt + "  (space to toggle)")
		}
		return txt
	}

	saveBtn := lipgloss.NewStyle().
		Padding(0, 2).
		Foreground(th.subtle).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.muted).
		Render("Save Settings (ctrl+s)")
	if m.focus == sfSave {
		saveBtn = lipgloss.NewStyle().
			Padding(0, 2).
			Bold(true).
			Background(th.primary).
			Foreground(th.badgeFg).
			Render("▶ Save Settings")
	}

	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(th.primary).Render("SETTINGS — COLORS, FORMULA & ALERTS"),
		th.mutedText().Render("Reward = Base Constant × Difficulty Multiplier × Estimated Minutes"),
		"",
		label(sfUseTermColors, "Use Terminal Colors:") + toggle(m.focus == sfUseTermColors, m.useTermColors),
		label(sfTheme, "Coding Theme:") + themeVal,
		"",
		label(sfBaseConstant, "Base Constant:") + m.baseIn.View(),
		label(sfEasyMult, "Easy Multiplier:") + m.easyIn.View(),
		label(sfMediumMult, "Medium Multiplier:") + m.medIn.View(),
		label(sfHardMult, "Hard Multiplier:") + m.hardIn.View(),
		"",
		label(sfTerminalBell, "Terminal Bell (\\a):") + toggle(m.focus == sfTerminalBell, m.terminalBell),
		label(sfDesktopNotify, "Desktop Notify:") + toggle(m.focus == sfDesktopNotify, m.desktopNotify),
	}
	if m.errMsg != "" {
		lines = append(lines, "", th.toast(toastAlert).Render("Error: "+m.errMsg))
	}
	lines = append(lines, "", saveBtn+"   "+th.mutedText().Render("←→ cycle • R reset • esc cancel"))

	boxWidth := 78
	if maxWidth > 0 && maxWidth-4 < boxWidth {
		boxWidth = max(50, maxWidth-4)
	}
	return th.modalBox().Width(boxWidth).Render(strings.Join(lines, "\n"))
}
