package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/chris/bounty-board/internal/model"
)

type formField int

const (
	fieldTitle formField = iota
	fieldEstMins
	fieldDifficulty
	fieldPriority
	fieldTags
	fieldDueDate
	fieldRepeatable
	fieldNotes
	fieldSubmit
	fieldCount
)

const defaultTitlePlaceholder = "e.g., Refactor auth middleware"

type taskForm struct {
	editingID   int64 // 0 when creating a new task
	quickMode   bool
	ghostTitle  string
	ghostActive bool
	focus       formField
	titleIn     textinput.Model
	estIn       textinput.Model
	tagsIn      textinput.Model
	dueIn       textinput.Model
	notesIn     textinput.Model
	diffIdx     int
	prioIdx     int
	repeatable  bool
	errMsg      string
}

func newTaskForm(existing *model.Task, quickMode bool, lastTitle string, lastEstMins int) taskForm {
	titleIn := textinput.New()
	titleIn.Placeholder = defaultTitlePlaceholder
	titleIn.CharLimit = 120
	titleIn.Width = 44

	estIn := textinput.New()
	estIn.Placeholder = "25"
	estIn.CharLimit = 5
	estIn.Width = 12

	tagsIn := textinput.New()
	tagsIn.Placeholder = "work, coding, chores"
	tagsIn.CharLimit = 120
	tagsIn.Width = 44

	dueIn := textinput.New()
	dueIn.Placeholder = "YYYY-MM-DD (optional, ctrl+t = today)"
	dueIn.CharLimit = 10
	dueIn.Width = 44

	notesIn := textinput.New()
	notesIn.Placeholder = "Optional details or acceptance criteria"
	notesIn.CharLimit = 240
	notesIn.Width = 44

	f := taskForm{
		quickMode: quickMode,
		focus:     fieldTitle,
		titleIn:   titleIn,
		estIn:     estIn,
		tagsIn:    tagsIn,
		dueIn:     dueIn,
		notesIn:   notesIn,
		diffIdx:   1, // Medium
		prioIdx:   1, // Medium
	}

	if existing != nil {
		f.editingID = existing.ID
		f.quickMode = false
		f.titleIn.SetValue(existing.Title)
		f.estIn.SetValue(strconv.Itoa(existing.EstimatedMinutes))
		f.tagsIn.SetValue(strings.Join(existing.Tags, ", "))
		f.dueIn.SetValue(existing.DueDate)
		f.notesIn.SetValue(existing.Notes)
		f.repeatable = existing.Repeatable
		for i, d := range model.AllDifficulties {
			if d == existing.Difficulty {
				f.diffIdx = i
				break
			}
		}
		for i, p := range model.AllPriorities {
			if p == existing.Priority {
				f.prioIdx = i
				break
			}
		}
	} else {
		if lastEstMins <= 0 {
			lastEstMins = 30
		}
		f.estIn.SetValue(strconv.Itoa(lastEstMins))
		if trimmed := strings.TrimSpace(lastTitle); trimmed != "" {
			f.ghostTitle = trimmed
			f.ghostActive = true
			f.titleIn.Placeholder = trimmed
		}
	}

	f.syncFocus()
	return f
}

func (f *taskForm) syncFocus() {
	f.titleIn.Blur()
	f.estIn.Blur()
	f.tagsIn.Blur()
	f.dueIn.Blur()
	f.notesIn.Blur()

	switch f.focus {
	case fieldTitle:
		f.titleIn.Focus()
	case fieldEstMins:
		f.estIn.Focus()
	case fieldTags:
		f.tagsIn.Focus()
	case fieldDueDate:
		f.dueIn.Focus()
	case fieldNotes:
		f.notesIn.Focus()
	}
}

func (f *taskForm) isFieldVisible(fld formField) bool {
	if !f.quickMode {
		return true
	}
	switch fld {
	case fieldTags, fieldDueDate, fieldRepeatable, fieldNotes:
		return false
	default:
		return true
	}
}

func (f *taskForm) moveFocus(delta int) {
	if f.focus == fieldTitle {
		f.acceptGhostIfActive()
	}
	cur := int(f.focus)
	for i := 0; i < int(fieldCount); i++ {
		cur = (cur + delta + int(fieldCount)) % int(fieldCount)
		if f.isFieldVisible(formField(cur)) {
			break
		}
	}
	f.focus = formField(cur)
	f.syncFocus()
}

func (f *taskForm) acceptGhostIfActive() {
	if f.ghostActive && f.titleIn.Value() == "" && f.ghostTitle != "" {
		f.titleIn.SetValue(f.ghostTitle)
		f.titleIn.CursorEnd()
		f.ghostActive = false
		f.titleIn.Placeholder = defaultTitlePlaceholder
	}
}

func (f *taskForm) dismissGhost() {
	if f.ghostActive {
		f.ghostActive = false
		f.titleIn.Placeholder = defaultTitlePlaceholder
	}
}

// update handles keyboard input and returns (submittedTask, cancelled, cmd).
func (f *taskForm) update(msg tea.KeyMsg) (*model.Task, bool, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return nil, true, nil
	case "ctrl+s":
		t, err := f.buildTask()
		if err != nil {
			f.errMsg = err.Error()
			return nil, false, nil
		}
		return &t, false, nil
	case "tab", "down":
		f.moveFocus(1)
		return nil, false, nil
	case "shift+tab", "up":
		f.moveFocus(-1)
		return nil, false, nil
	case "ctrl+t":
		if f.focus == fieldDueDate && !f.quickMode {
			f.dueIn.SetValue(time.Now().Format("2006-01-02"))
			f.dueIn.CursorEnd()
			return nil, false, nil
		}
	case "right":
		if f.focus == fieldTitle && f.ghostActive && f.titleIn.Value() == "" {
			f.acceptGhostIfActive()
			return nil, false, nil
		}
	}

	switch f.focus {
	case fieldDifficulty:
		switch msg.String() {
		case "j":
			f.moveFocus(1)
			return nil, false, nil
		case "k":
			f.moveFocus(-1)
			return nil, false, nil
		case "left", "h":
			f.diffIdx = (f.diffIdx - 1 + len(model.AllDifficulties)) % len(model.AllDifficulties)
			return nil, false, nil
		case "right", "l":
			f.diffIdx = (f.diffIdx + 1) % len(model.AllDifficulties)
			return nil, false, nil
		case "1":
			f.diffIdx = 0
			return nil, false, nil
		case "2":
			f.diffIdx = 1
			return nil, false, nil
		case "3":
			f.diffIdx = 2
			return nil, false, nil
		case "enter":
			f.moveFocus(1)
			return nil, false, nil
		}
	case fieldPriority:
		switch msg.String() {
		case "j":
			f.moveFocus(1)
			return nil, false, nil
		case "k":
			f.moveFocus(-1)
			return nil, false, nil
		case "left", "h":
			f.prioIdx = (f.prioIdx - 1 + len(model.AllPriorities)) % len(model.AllPriorities)
			return nil, false, nil
		case "right", "l":
			f.prioIdx = (f.prioIdx + 1) % len(model.AllPriorities)
			return nil, false, nil
		case "1":
			f.prioIdx = 0
			return nil, false, nil
		case "2":
			f.prioIdx = 1
			return nil, false, nil
		case "3":
			f.prioIdx = 2
			return nil, false, nil
		case "4":
			f.prioIdx = 3
			return nil, false, nil
		case "enter":
			f.moveFocus(1)
			return nil, false, nil
		}
	case fieldRepeatable:
		switch msg.String() {
		case "j":
			f.moveFocus(1)
			return nil, false, nil
		case "k":
			f.moveFocus(-1)
			return nil, false, nil
		case " ", "left", "right", "h", "l":
			f.repeatable = !f.repeatable
			return nil, false, nil
		case "enter":
			f.moveFocus(1)
			return nil, false, nil
		}
	case fieldSubmit:
		switch msg.String() {
		case "j":
			f.moveFocus(1)
			return nil, false, nil
		case "k":
			f.moveFocus(-1)
			return nil, false, nil
		case "enter", " ":
			t, err := f.buildTask()
			if err != nil {
				f.errMsg = err.Error()
				return nil, false, nil
			}
			return &t, false, nil
		}
		return nil, false, nil
	default:
		if msg.String() == "enter" {
			f.moveFocus(1)
			return nil, false, nil
		}
	}

	var cmd tea.Cmd
	switch f.focus {
	case fieldTitle:
		if f.ghostActive && (len(msg.Runes) > 0 || msg.Type == tea.KeyBackspace || msg.Type == tea.KeyDelete || msg.Paste) {
			f.dismissGhost()
		}
		f.titleIn, cmd = f.titleIn.Update(msg)
	case fieldEstMins:
		// Allow only digits and navigation keys in estimated minutes.
		if len(msg.Runes) == 1 && (msg.Runes[0] < '0' || msg.Runes[0] > '9') {
			return nil, false, nil
		}
		f.estIn, cmd = f.estIn.Update(msg)
	case fieldTags:
		f.tagsIn, cmd = f.tagsIn.Update(msg)
	case fieldDueDate:
		f.dueIn, cmd = f.dueIn.Update(msg)
	case fieldNotes:
		f.notesIn, cmd = f.notesIn.Update(msg)
	}
	f.errMsg = ""
	return nil, false, cmd
}

func (f *taskForm) buildTask() (model.Task, error) {
	title := strings.TrimSpace(f.titleIn.Value())
	if title == "" {
		return model.Task{}, fmt.Errorf("title is required")
	}
	mins, err := strconv.Atoi(strings.TrimSpace(f.estIn.Value()))
	if err != nil || mins <= 0 {
		return model.Task{}, fmt.Errorf("estimated minutes must be a positive whole number")
	}
	due := strings.TrimSpace(f.dueIn.Value())
	if due != "" {
		if _, err := time.Parse("2006-01-02", due); err != nil {
			return model.Task{}, fmt.Errorf("due date must be YYYY-MM-DD (or leave blank)")
		}
	}

	return model.Task{
		ID:               f.editingID,
		Title:            title,
		Notes:            strings.TrimSpace(f.notesIn.Value()),
		Tags:             model.ParseTags(f.tagsIn.Value()),
		EstimatedMinutes: mins,
		Difficulty:       model.AllDifficulties[f.diffIdx],
		Priority:         model.AllPriorities[f.prioIdx],
		DueDate:          due,
		Repeatable:       f.repeatable,
	}, nil
}

func (f *taskForm) view(th uiTheme, settings model.Settings, maxWidth int) string {
	heading := "NEW BOUNTY (DETAILED)"
	if f.quickMode {
		heading = "QUICK ADD BOUNTY"
	}
	if f.editingID != 0 {
		heading = fmt.Sprintf("EDIT BOUNTY #%d", f.editingID)
	}

	label := func(fld formField, text string) string {
		st := th.subtleText().Width(16)
		if f.focus == fld {
			st = lipgloss.NewStyle().Foreground(th.primary).Bold(true).Width(16)
		}
		return st.Render(text)
	}

	diffPills := renderSelector(
		th,
		f.focus == fieldDifficulty,
		[]string{
			fmt.Sprintf("Easy (%.2gx)", settings.EasyMultiplier),
			fmt.Sprintf("Medium (%.2gx)", settings.MediumMultiplier),
			fmt.Sprintf("Hard (%.2gx)", settings.HardMultiplier),
		},
		f.diffIdx,
	)

	prioPills := renderSelector(
		th,
		f.focus == fieldPriority,
		[]string{"Low", "Medium", "High", "Urgent"},
		f.prioIdx,
	)

	repText := "[ ] One-time bounty"
	if f.repeatable {
		repText = "[✓] Repeatable / Daily bounty (resets on completion)"
	}
	if f.focus == fieldRepeatable {
		repText = lipgloss.NewStyle().Foreground(th.repeat).Bold(true).Render(repText + "  (space to toggle)")
	}

	estMins, _ := strconv.Atoi(strings.TrimSpace(f.estIn.Value()))
	diff := model.AllDifficulties[f.diffIdx]
	rewardSec := model.RewardSeconds(estMins, diff, settings)
	previewLine := th.rewardText().Render(fmt.Sprintf(
		"Reward Preview: +%s  (%.2g × %.2g × %dm)",
		model.FormatRewardCompact(rewardSec),
		settings.BaseConstant,
		settings.Multiplier(diff),
		estMins,
	))

	submitBtn := lipgloss.NewStyle().
		Padding(0, 2).
		Foreground(th.subtle).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(th.muted).
		Render("Save Bounty (ctrl+s)")
	if f.focus == fieldSubmit {
		submitBtn = lipgloss.NewStyle().
			Padding(0, 2).
			Bold(true).
			Background(th.primary).
			Foreground(th.badgeFg).
			Render("▶ Save Bounty")
	}

	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(th.primary).Render(heading),
		"",
		label(fieldTitle, "Title:") + f.titleIn.View(),
		label(fieldEstMins, "Est. Minutes:") + f.estIn.View(),
		label(fieldDifficulty, "Difficulty:") + diffPills,
		label(fieldPriority, "Priority:") + prioPills,
	}
	if !f.quickMode {
		lines = append(lines,
			label(fieldTags, "Tags:")+f.tagsIn.View(),
			label(fieldDueDate, "Due Date:")+f.dueIn.View(),
			label(fieldRepeatable, "Repeatable:")+repText,
			label(fieldNotes, "Notes:")+f.notesIn.View(),
		)
	}
	lines = append(lines, "", previewLine)
	if f.errMsg != "" {
		lines = append(lines, th.toast(toastAlert).Render("Error: "+f.errMsg))
	}
	hint := "tab/↑↓ move • ←→ select • esc cancel"
	if f.ghostActive && f.focus == fieldTitle && f.titleIn.Value() == "" {
		hint = "→/tab accept last • start typing to replace • esc cancel"
	}
	lines = append(lines, "", submitBtn+"   "+th.mutedText().Render(hint))

	boxWidth := 70
	if maxWidth > 0 && maxWidth-4 < boxWidth {
		boxWidth = max(48, maxWidth-4)
	}
	return th.modalBox().Width(boxWidth).Render(strings.Join(lines, "\n"))
}

func renderSelector(th uiTheme, focused bool, options []string, activeIdx int) string {
	parts := make([]string, 0, len(options))
	for i, opt := range options {
		if i == activeIdx {
			st := lipgloss.NewStyle().Bold(true).Foreground(th.accent).Padding(0, 1)
			if focused {
				st = lipgloss.NewStyle().Bold(true).Foreground(th.badgeFg).Background(th.primary).Padding(0, 1)
			}
			parts = append(parts, st.Render(opt))
		} else {
			parts = append(parts, lipgloss.NewStyle().Foreground(th.muted).Padding(0, 1).Render(opt))
		}
	}
	return strings.Join(parts, " ")
}
