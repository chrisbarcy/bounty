package tui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/chris/bounty-board/internal/model"
	"github.com/chris/bounty-board/internal/notify"
	"github.com/chris/bounty-board/internal/store"
)

type boardTab int

const (
	tabOpen boardTab = iota
	tabCompleted
	tabHistory
)

type sortMode int

const (
	sortPriorityDesc sortMode = iota
	sortPriorityAsc
	sortDueAsc
	sortDueDesc
	sortRewardDesc
	sortRewardAsc
	sortDifficultyAsc
	sortDifficultyDesc
	sortNewest
	sortOldest
	sortModeCount
)

func (s sortMode) label() string {
	switch s {
	case sortPriorityDesc:
		return "Priority (High→Low)"
	case sortPriorityAsc:
		return "Priority (Low→High)"
	case sortDueAsc:
		return "Due Date (Earliest)"
	case sortDueDesc:
		return "Due Date (Latest)"
	case sortRewardDesc:
		return "Reward (High→Low)"
	case sortRewardAsc:
		return "Reward (Low→High)"
	case sortDifficultyAsc:
		return "Difficulty (Lowest First)"
	case sortDifficultyDesc:
		return "Difficulty (Highest First)"
	case sortNewest:
		return "Newest"
	case sortOldest:
		return "Oldest"
	default:
		return "Priority (High→Low)"
	}
}

type activeModal int

const (
	modalNone activeModal = iota
	modalTaskForm
	modalSettings
	modalHelp
	modalFilter
)

type detailField int

const (
	dfTitle detailField = iota
	dfEstMins
	dfDifficulty
	dfPriority
	dfDueDate
	dfRepeatable
	dfTags
	dfNotes
	dfCount
)

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastAlert
)

type tickMsg struct {
	token int
}

// Model is the root Bubble Tea model for the Bounty Board TUI.
type Model struct {
	store           *store.Store
	tasks           []model.Task
	completions     []model.CompletionEntry
	bank            model.Bank
	settings        model.Settings
	lastTaskTitle   string
	lastTaskMinutes int

	width  int
	height int

	tab      boardTab
	sortBy   sortMode
	cursor   int
	scroll   int
	historyC int

	focusDetail   bool
	detailCursor  detailField
	detailEditing bool
	detailInput   textinput.Model
	detailErr     string

	filterInput textinput.Model

	modal         activeModal
	form          taskForm
	settingsModal settingsModal

	confirmDeleteID    int64
	confirmDeleteIsLog bool

	timerRunning   bool
	timerToken     int
	ticksSinceSave int

	toast     string
	toastKind toastKind
}

// NewModel initializes the TUI state from the SQLite store.
func NewModel(s *store.Store) (Model, error) {
	tasks, err := s.ListTasks()
	if err != nil {
		return Model{}, err
	}
	bank, err := s.GetBank()
	if err != nil {
		return Model{}, err
	}
	settings, err := s.GetSettings()
	if err != nil {
		return Model{}, err
	}
	completions, err := s.ListCompletions(100)
	if err != nil {
		return Model{}, err
	}
	lastTitle, lastMins, err := s.GetLastTaskDefaults()
	if err != nil {
		return Model{}, err
	}

	fi := textinput.New()
	fi.Placeholder = "title, #tag, or notes..."
	fi.CharLimit = 64
	fi.Width = 42

	di := textinput.New()
	di.CharLimit = 240
	di.Width = 24

	return Model{
		store:           s,
		tasks:           tasks,
		completions:     completions,
		bank:            bank,
		settings:        settings,
		lastTaskTitle:   lastTitle,
		lastTaskMinutes: lastMins,
		width:           100,
		height:          30,
		filterInput:     fi,
		detailInput:     di,
	}, nil
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return textinput.Blink
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if !m.timerRunning || msg.token != m.timerToken {
			return m, nil
		}
		if m.bank.BankedSeconds > 0 {
			m.bank.BankedSeconds--
			m.bank.TotalSpentSeconds++
			m.ticksSinceSave++
		}
		if m.bank.BankedSeconds <= 0 {
			m.bank.BankedSeconds = 0
			m.timerRunning = false
			m.ticksSinceSave = 0
			_ = m.store.SaveBank(m.bank)
			notify.TimerExpired(m.settings.TerminalBell, m.settings.DesktopNotify)
			m.setToast("TIME'S UP! Banked playtime reached 00:00 — finish a bounty to earn more.", toastAlert)
			return m, nil
		}
		if m.ticksSinceSave >= 5 {
			m.ticksSinceSave = 0
			_ = m.store.SaveBank(m.bank)
		}
		return m, tickCmd(m.timerToken)

	case tea.MouseMsg:
		if m.modal != modalNone || m.confirmDeleteID != 0 || m.detailEditing {
			return m, nil
		}
		if msg.Action == tea.MouseActionPress {
			switch msg.Button {
			case tea.MouseButtonWheelUp:
				m.moveSelection(1)
				return m, nil
			case tea.MouseButtonWheelDown:
				m.moveSelection(-1)
				return m, nil
			}
		}
		return m, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.persistOnExit()
			return m, tea.Quit
		}

		// Handle modal overlays first.
		switch m.modal {
		case modalTaskForm:
			submitted, cancelled, cmd := m.form.update(msg)
			if cancelled {
				m.modal = modalNone
				return m, nil
			}
			if submitted != nil {
				if err := m.saveSubmittedTask(*submitted); err != nil {
					m.form.errMsg = err.Error()
					return m, nil
				}
				m.modal = modalNone
				return m, nil
			}
			return m, cmd

		case modalSettings:
			saved, cancelled, cmd := m.settingsModal.update(msg)
			if cancelled {
				m.modal = modalNone
				return m, nil
			}
			if saved != nil {
				if err := m.store.SaveSettings(*saved); err != nil {
					m.settingsModal.errMsg = err.Error()
					return m, nil
				}
				m.settings = *saved
				m.modal = modalNone
				m.setToast("Formula & notification settings saved.", toastSuccess)
				return m, nil
			}
			return m, cmd

		case modalHelp:
			switch msg.String() {
			case "esc", "?", "q", "enter", " ":
				m.modal = modalNone
			}
			return m, nil

		case modalFilter:
			switch msg.String() {
			case "esc":
				m.filterInput.SetValue("")
				m.filterInput.Blur()
				m.modal = modalNone
				m.focusDetail = false
				m.detailEditing = false
				m.clampCursor()
				m.setToast("Filter cleared.", toastInfo)
				return m, nil
			case "enter":
				m.filterInput.Blur()
				m.modal = modalNone
				m.focusDetail = false
				m.detailEditing = false
				m.clampCursor()
				return m, nil
			default:
				var cmd tea.Cmd
				m.filterInput, cmd = m.filterInput.Update(msg)
				m.cursor = 0
				m.scroll = 0
				return m, cmd
			}
		}

		// Handle delete confirmation prompt.
		if m.confirmDeleteID != 0 {
			switch msg.String() {
			case "y", "x":
				id := m.confirmDeleteID
				isLog := m.confirmDeleteIsLog
				m.confirmDeleteID = 0
				m.confirmDeleteIsLog = false
				if isLog {
					bank, deducted, err := m.store.DeleteCompletion(id)
					if err != nil {
						m.setToast("Failed to remove log entry: "+err.Error(), toastAlert)
					} else {
						m.bank = bank
						_ = m.reloadTasks()
						_ = m.reloadCompletions()
						m.clampHistoryCursor()
						m.setToast(fmt.Sprintf("Removed from Reward Log (-%s from bank).", model.FormatRewardCompact(deducted)), toastInfo)
					}
				} else {
					if err := m.store.DeleteTask(id); err != nil {
						m.setToast("Failed to delete bounty: "+err.Error(), toastAlert)
					} else {
						_ = m.reloadTasks()
						m.clampCursor()
						if _, ok := m.selectedTask(); !ok {
							m.focusDetail = false
							m.detailEditing = false
						}
						m.setToast("Bounty removed from board.", toastInfo)
					}
				}
			default:
				m.confirmDeleteID = 0
				m.confirmDeleteIsLog = false
				m.setToast("Delete cancelled.", toastInfo)
			}
			return m, nil
		}

		// Handle inline property editing inside the right detail pane.
		if m.focusDetail && m.detailEditing {
			return m.handleDetailEditKey(msg)
		}

		if m.focusDetail {
			return m.handleDetailKey(msg)
		}

		return m.handleBoardKey(msg)
	}

	return m, nil
}

func (m Model) handleDetailEditKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.detailEditing = false
		m.detailErr = ""
		m.detailInput.Blur()
		return m, nil
	case "enter":
		if err := m.applyDetailTextEdit(); err != nil {
			m.detailErr = err.Error()
			return m, nil
		}
		m.detailEditing = false
		m.detailErr = ""
		m.detailInput.Blur()
		return m, nil
	}

	if m.detailCursor == dfEstMins && len(msg.Runes) == 1 {
		if msg.Runes[0] < '0' || msg.Runes[0] > '9' {
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.detailInput, cmd = m.detailInput.Update(msg)
	m.detailErr = ""
	return m, cmd
}

func (m Model) handleDetailKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	t, ok := m.selectedTask()
	if !ok {
		m.focusDetail = false
		return m, nil
	}

	switch msg.String() {
	case "left", "h", "esc":
		m.focusDetail = false
		m.detailErr = ""
		return m, nil

	case "up", "k":
		m.detailCursor = detailField((int(m.detailCursor) - 1 + int(dfCount)) % int(dfCount))
		m.detailErr = ""
		return m, nil

	case "down", "j":
		m.detailCursor = detailField((int(m.detailCursor) + 1) % int(dfCount))
		m.detailErr = ""
		return m, nil

	case "enter", " ":
		switch m.detailCursor {
		case dfDifficulty:
			idx := 0
			for i, d := range model.AllDifficulties {
				if d == t.Difficulty {
					idx = (i + 1) % len(model.AllDifficulties)
					break
				}
			}
			t.Difficulty = model.AllDifficulties[idx]
			m.saveDetailTask(t, "Difficulty updated to "+t.Difficulty.Label())
			return m, nil

		case dfPriority:
			idx := 0
			for i, p := range model.AllPriorities {
				if p == t.Priority {
					idx = (i + 1) % len(model.AllPriorities)
					break
				}
			}
			t.Priority = model.AllPriorities[idx]
			m.saveDetailTask(t, "Priority updated to "+t.Priority.Label())
			return m, nil

		case dfRepeatable:
			t.Repeatable = !t.Repeatable
			state := "one-time"
			if t.Repeatable {
				state = "repeatable"
			}
			m.saveDetailTask(t, "Task marked "+state)
			return m, nil

		default:
			m.detailEditing = true
			m.detailErr = ""
			m.detailInput.SetValue(detailFieldRawValue(t, m.detailCursor))
			m.detailInput.Focus()
			m.detailInput.CursorEnd()
			return m, textinput.Blink
		}

	case "p":
		return m.toggleTimer()

	case "d":
		return m.completeSelected()

	case "x":
		m.confirmDeleteID = t.ID
		m.confirmDeleteIsLog = false
		m.setToast(fmt.Sprintf("Delete \"%s\"? Press y/x to confirm, any other key to cancel.", t.Title), toastAlert)
		return m, nil

	case "e":
		m.form = newTaskForm(&t, false, "", 0)
		m.modal = modalTaskForm
		return m, textinput.Blink

	case "?":
		m.modal = modalHelp
		return m, nil

	case "q":
		m.persistOnExit()
		return m, tea.Quit
	}

	return m, nil
}

func detailFieldRawValue(t model.Task, fld detailField) string {
	switch fld {
	case dfTitle:
		return t.Title
	case dfEstMins:
		return strconv.Itoa(t.EstimatedMinutes)
	case dfDueDate:
		return t.DueDate
	case dfTags:
		return strings.Join(t.Tags, ", ")
	case dfNotes:
		return t.Notes
	default:
		return ""
	}
}

func (m *Model) applyDetailTextEdit() error {
	t, ok := m.selectedTask()
	if !ok {
		return fmt.Errorf("no task selected")
	}
	val := strings.TrimSpace(m.detailInput.Value())

	switch m.detailCursor {
	case dfTitle:
		if val == "" {
			return fmt.Errorf("title cannot be empty")
		}
		t.Title = val
	case dfEstMins:
		mins, err := strconv.Atoi(val)
		if err != nil || mins <= 0 {
			return fmt.Errorf("est. minutes must be > 0")
		}
		t.EstimatedMinutes = mins
	case dfDueDate:
		if val != "" {
			if _, err := time.Parse("2006-01-02", val); err != nil {
				return fmt.Errorf("use YYYY-MM-DD or blank")
			}
		}
		t.DueDate = val
	case dfTags:
		t.Tags = model.ParseTags(val)
	case dfNotes:
		t.Notes = val
	}

	updated, err := m.store.UpdateTask(t)
	if err != nil {
		return err
	}
	if err := m.reloadTasks(); err != nil {
		return err
	}
	m.selectTaskByID(updated.ID)
	m.setToast(fmt.Sprintf("Updated \"%s\".", updated.Title), toastSuccess)
	return nil
}

func (m *Model) saveDetailTask(t model.Task, toastMsg string) {
	updated, err := m.store.UpdateTask(t)
	if err != nil {
		m.setToast("Failed to update bounty: "+err.Error(), toastAlert)
		return
	}
	_ = m.reloadTasks()
	m.selectTaskByID(updated.ID)
	m.setToast(toastMsg, toastSuccess)
}

func (m Model) handleBoardKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		m.persistOnExit()
		return m, tea.Quit

	case "?":
		m.modal = modalHelp
		return m, nil

	case " ", "p":
		return m.toggleTimer()

	case "1":
		m.tab = tabOpen
		m.cursor = 0
		m.scroll = 0
		m.focusDetail = false
		return m, nil

	case "2":
		m.tab = tabCompleted
		m.cursor = 0
		m.scroll = 0
		m.focusDetail = false
		return m, nil

	case "3":
		m.tab = tabHistory
		m.historyC = 0
		m.focusDetail = false
		return m, nil

	case "tab":
		m.tab = (m.tab + 1) % 3
		m.cursor = 0
		m.scroll = 0
		m.focusDetail = false
		return m, nil

	case "/":
		m.modal = modalFilter
		m.filterInput.Focus()
		m.filterInput.CursorEnd()
		return m, textinput.Blink

	case "esc":
		if m.filterInput.Value() != "" {
			m.filterInput.SetValue("")
			m.clampCursor()
			m.setToast("Filter cleared.", toastInfo)
		}
		return m, nil

	case "s":
		m.sortBy = (m.sortBy + 1) % sortModeCount
		m.clampCursor()
		m.setToast("Sorted by "+m.sortBy.label()+".", toastInfo)
		return m, nil

	case "S", ",":
		m.settingsModal = newSettingsModal(m.settings)
		m.modal = modalSettings
		return m, textinput.Blink

	case "n", "a":
		m.form = newTaskForm(nil, true, m.lastTaskTitle, m.lastTaskMinutes)
		m.modal = modalTaskForm
		return m, textinput.Blink

	case "N":
		m.form = newTaskForm(nil, false, m.lastTaskTitle, m.lastTaskMinutes)
		m.modal = modalTaskForm
		return m, textinput.Blink

	case "e":
		if m.tab == tabHistory {
			return m, nil
		}
		if t, ok := m.selectedTask(); ok {
			m.form = newTaskForm(&t, false, "", 0)
			m.modal = modalTaskForm
			return m, textinput.Blink
		}
		return m, nil

	case "right", "l":
		if m.tab == tabHistory {
			return m, nil
		}
		if _, ok := m.selectedTask(); ok {
			m.focusDetail = true
			m.detailEditing = false
			m.detailErr = ""
		}
		return m, nil

	case "d", "enter":
		return m.completeSelected()

	case "r":
		if m.tab != tabCompleted {
			return m, nil
		}
		if t, ok := m.selectedTask(); ok {
			bank, deducted, err := m.store.ReopenTask(t.ID)
			if err != nil {
				m.setToast("Could not reopen bounty: "+err.Error(), toastAlert)
				return m, nil
			}
			m.bank = bank
			_ = m.reloadTasks()
			_ = m.reloadCompletions()
			m.clampCursor()
			m.clampHistoryCursor()
			if deducted > 0 {
				m.setToast(fmt.Sprintf("Reopened \"%s\" (-%s removed from Reward Log & bank).", t.Title, model.FormatRewardCompact(deducted)), toastInfo)
			} else {
				m.setToast(fmt.Sprintf("Reopened \"%s\" onto Open Bounties.", t.Title), toastInfo)
			}
		}
		return m, nil

	case "x":
		if m.tab == tabHistory {
			if m.historyC >= 0 && m.historyC < len(m.completions) {
				e := m.completions[m.historyC]
				m.confirmDeleteID = e.ID
				m.confirmDeleteIsLog = true
				m.setToast(fmt.Sprintf("Delete log \"%s\" (-%s from bank)? Press y/x to confirm, any other key to cancel.", e.TaskTitle, model.FormatRewardCompact(e.RewardSeconds)), toastAlert)
			}
			return m, nil
		}
		if t, ok := m.selectedTask(); ok {
			m.confirmDeleteID = t.ID
			m.confirmDeleteIsLog = false
			m.setToast(fmt.Sprintf("Delete \"%s\"? Press y/x to confirm, any other key to cancel.", t.Title), toastAlert)
		}
		return m, nil

	case "up", "k":
		m.moveSelection(-1)
		return m, nil

	case "down", "j":
		m.moveSelection(1)
		return m, nil

	case "g", "home":
		m.cursor = 0
		m.scroll = 0
		m.historyC = 0
		return m, nil

	case "G", "end":
		if m.tab == tabHistory {
			if len(m.completions) > 0 {
				m.historyC = len(m.completions) - 1
			}
			return m, nil
		}
		items := m.visibleTasks()
		if len(items) > 0 {
			m.cursor = len(items) - 1
			m.ensureCursorVisible()
		}
		return m, nil
	}

	return m, nil
}

func (m Model) completeSelected() (Model, tea.Cmd) {
	if m.tab != tabOpen {
		return m, nil
	}
	t, ok := m.selectedTask()
	if !ok {
		return m, nil
	}
	res, err := m.store.CompleteTask(t.ID)
	if err != nil {
		m.setToast("Could not claim bounty: "+err.Error(), toastAlert)
		return m, nil
	}
	m.bank = res.Bank
	_ = m.reloadTasks()
	_ = m.reloadCompletions()
	m.clampCursor()
	if _, stillSelected := m.selectedTask(); !stillSelected {
		m.focusDetail = false
		m.detailEditing = false
	}
	if res.Task.Repeatable {
		m.setToast(fmt.Sprintf("Repeatable bounty done! +%s banked (×%d total)", model.FormatRewardCompact(res.RewardSeconds), res.Task.CompletedCount), toastSuccess)
	} else {
		m.setToast(fmt.Sprintf("Bounty done! +%s banked from \"%s\"", model.FormatRewardCompact(res.RewardSeconds), res.Task.Title), toastSuccess)
	}
	return m, nil
}

func (m Model) toggleTimer() (Model, tea.Cmd) {
	if m.timerRunning {
		m.timerRunning = false
		m.ticksSinceSave = 0
		_ = m.store.SaveBank(m.bank)
		m.setToast(fmt.Sprintf("Timer paused with %s remaining.", model.FormatDuration(m.bank.BankedSeconds)), toastInfo)
		return m, nil
	}
	if m.bank.BankedSeconds <= 0 {
		m.setToast("No banked minutes left! Finish a bounty first.", toastAlert)
		return m, nil
	}
	m.timerRunning = true
	m.timerToken++
	m.setToast(fmt.Sprintf("Playtime timer started — %s on the clock!", model.FormatDuration(m.bank.BankedSeconds)), toastSuccess)
	return m, tickCmd(m.timerToken)
}

func tickCmd(token int) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		return tickMsg{token: token}
	})
}

func (m *Model) persistOnExit() {
	m.timerRunning = false
	_ = m.store.SaveBank(m.bank)
}

func (m *Model) saveSubmittedTask(t model.Task) error {
	if t.ID == 0 {
		created, err := m.store.CreateTask(t)
		if err != nil {
			return err
		}
		if err := m.reloadTasks(); err != nil {
			return err
		}
		m.lastTaskTitle = created.Title
		m.lastTaskMinutes = created.EstimatedMinutes
		m.tab = tabOpen
		m.focusDetail = false
		m.selectTaskByID(created.ID)
		rewardSec := model.RewardSeconds(created.EstimatedMinutes, created.Difficulty, m.settings)
		m.setToast(fmt.Sprintf("Added bounty \"%s\" (worth +%s).", created.Title, model.FormatRewardCompact(rewardSec)), toastSuccess)
		return nil
	}

	updated, err := m.store.UpdateTask(t)
	if err != nil {
		return err
	}
	if err := m.reloadTasks(); err != nil {
		return err
	}
	m.selectTaskByID(updated.ID)
	m.setToast(fmt.Sprintf("Updated bounty \"%s\".", updated.Title), toastSuccess)
	return nil
}

func (m *Model) reloadTasks() error {
	tasks, err := m.store.ListTasks()
	if err != nil {
		return err
	}
	m.tasks = tasks
	return nil
}

func (m *Model) reloadCompletions() error {
	entries, err := m.store.ListCompletions(100)
	if err != nil {
		return err
	}
	m.completions = entries
	return nil
}

func (m *Model) setToast(msg string, kind toastKind) {
	m.toast = msg
	m.toastKind = kind
}

func (m Model) visibleTasks() []model.Task {
	wantCompleted := m.tab == tabCompleted
	query := strings.ToLower(strings.TrimSpace(m.filterInput.Value()))
	queryNoHash := strings.TrimPrefix(query, "#")

	out := make([]model.Task, 0, len(m.tasks))
	for _, t := range m.tasks {
		if t.Completed != wantCompleted {
			continue
		}
		if query != "" && !matchesFilter(t, query, queryNoHash) {
			continue
		}
		out = append(out, t)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch m.sortBy {
		case sortPriorityDesc:
			if a.Priority.Rank() != b.Priority.Rank() {
				return a.Priority.Rank() > b.Priority.Rank()
			}
			if cmp := compareDueDates(a.DueDate, b.DueDate); cmp != 0 {
				return cmp < 0
			}
			return a.ID > b.ID
		case sortPriorityAsc:
			if a.Priority.Rank() != b.Priority.Rank() {
				return a.Priority.Rank() < b.Priority.Rank()
			}
			if cmp := compareDueDates(a.DueDate, b.DueDate); cmp != 0 {
				return cmp < 0
			}
			return a.ID > b.ID
		case sortDueAsc:
			if cmp := compareDueDates(a.DueDate, b.DueDate); cmp != 0 {
				return cmp < 0
			}
			if a.Priority.Rank() != b.Priority.Rank() {
				return a.Priority.Rank() > b.Priority.Rank()
			}
			return a.ID > b.ID
		case sortDueDesc:
			if cmp := compareDueDatesDesc(a.DueDate, b.DueDate); cmp != 0 {
				return cmp < 0
			}
			if a.Priority.Rank() != b.Priority.Rank() {
				return a.Priority.Rank() > b.Priority.Rank()
			}
			return a.ID > b.ID
		case sortRewardDesc:
			ra := model.RewardSeconds(a.EstimatedMinutes, a.Difficulty, m.settings)
			rb := model.RewardSeconds(b.EstimatedMinutes, b.Difficulty, m.settings)
			if ra != rb {
				return ra > rb
			}
			return a.Priority.Rank() > b.Priority.Rank()
		case sortRewardAsc:
			ra := model.RewardSeconds(a.EstimatedMinutes, a.Difficulty, m.settings)
			rb := model.RewardSeconds(b.EstimatedMinutes, b.Difficulty, m.settings)
			if ra != rb {
				return ra < rb
			}
			return a.Priority.Rank() > b.Priority.Rank()
		case sortDifficultyAsc:
			if a.Difficulty.Rank() != b.Difficulty.Rank() {
				return a.Difficulty.Rank() < b.Difficulty.Rank()
			}
			return a.Priority.Rank() > b.Priority.Rank()
		case sortDifficultyDesc:
			if a.Difficulty.Rank() != b.Difficulty.Rank() {
				return a.Difficulty.Rank() > b.Difficulty.Rank()
			}
			return a.Priority.Rank() > b.Priority.Rank()
		case sortOldest:
			return a.ID < b.ID
		default: // sortNewest
			return a.ID > b.ID
		}
	})

	return out
}

func matchesFilter(t model.Task, query, queryNoHash string) bool {
	if strings.Contains(strings.ToLower(t.Title), query) {
		return true
	}
	if strings.Contains(strings.ToLower(t.Notes), query) {
		return true
	}
	for _, tag := range t.Tags {
		if strings.Contains(tag, queryNoHash) {
			return true
		}
	}
	return false
}

func compareDueDates(a, b string) int {
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareDueDatesDesc(a, b string) int {
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	case a > b:
		return -1
	case a < b:
		return 1
	default:
		return 0
	}
}

func (m *Model) moveSelection(delta int) {
	if m.focusDetail {
		m.detailCursor = detailField((int(m.detailCursor) + delta + int(dfCount)) % int(dfCount))
		m.detailErr = ""
		return
	}
	if m.tab == tabHistory {
		if len(m.completions) > 0 {
			m.historyC = (m.historyC + delta + len(m.completions)) % len(m.completions)
		}
		return
	}
	items := m.visibleTasks()
	if len(items) > 0 {
		m.cursor = (m.cursor + delta + len(items)) % len(items)
		m.ensureCursorVisible()
	}
}

func (m *Model) clampHistoryCursor() {
	if len(m.completions) == 0 {
		m.historyC = 0
		return
	}
	if m.historyC >= len(m.completions) {
		m.historyC = len(m.completions) - 1
	}
	if m.historyC < 0 {
		m.historyC = 0
	}
}

func (m Model) selectedTask() (model.Task, bool) {
	items := m.visibleTasks()
	if m.cursor < 0 || m.cursor >= len(items) {
		return model.Task{}, false
	}
	return items[m.cursor], true
}

func (m *Model) selectTaskByID(id int64) {
	items := m.visibleTasks()
	for i, t := range items {
		if t.ID == id {
			m.cursor = i
			m.ensureCursorVisible()
			return
		}
	}
	m.clampCursor()
}

func (m *Model) clampCursor() {
	items := m.visibleTasks()
	if len(items) == 0 {
		m.cursor = 0
		m.scroll = 0
		return
	}
	if m.cursor >= len(items) {
		m.cursor = len(items) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureCursorVisible()
}

func (m *Model) ensureCursorVisible() {
	listH := m.listItemsCapacity()
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+listH {
		m.scroll = m.cursor - listH + 1
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

func (m Model) listRowsCapacity() int {
	// Reserve space for header (1), controls bar (1), panel borders (2), toast (1), footer (1).
	capRows := m.height - 6
	if capRows < 8 {
		return 8
	}
	return capRows
}

func (m Model) listItemsCapacity() int {
	// Left panel reserves 2 lines for header+divider and 2 lines for bottom divider+totals.
	return max(3, m.listRowsCapacity()-4)
}

// View implements tea.Model.
func (m Model) View() string {
	th := resolveTheme(m.settings.UseTerminalColors, m.settings.Theme)
	switch m.modal {
	case modalTaskForm:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.form.view(th, m.settings, m.width))
	case modalSettings:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.settingsModal.view(m.width))
	case modalHelp:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.helpView(th))
	case modalFilter:
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.filterModalView(th))
	}

	header := m.renderHeader(th)
	controls := m.renderControlsBar(th)
	body := m.renderBody(th)
	toastLine := m.renderToast(th)
	footer := m.renderFooter(th)

	return lipgloss.JoinVertical(lipgloss.Left, header, controls, body, toastLine, footer)
}

func (m Model) renderHeader(th uiTheme) string {
	title := th.appTitle().Render("⚔ BOUNTY BOARD")

	var timerBadge string
	dur := model.FormatDuration(m.bank.BankedSeconds)
	switch {
	case m.timerRunning:
		timerBadge = th.timerPlaying().Render("▶ PLAYING  " + dur)
	case m.bank.BankedSeconds > 0:
		timerBadge = th.timerPaused().Render("⏸ BANKED   " + dur)
	default:
		timerBadge = th.timerEmpty().Render("⌛ BANKED   00:00")
	}

	gap := m.width - lipgloss.Width(title) - lipgloss.Width(timerBadge)
	if gap < 2 {
		return title + "  " + timerBadge
	}
	return title + strings.Repeat(" ", gap) + timerBadge
}

func (m Model) renderControlsBar(th uiTheme) string {
	openCount := 0
	doneCount := 0
	for _, t := range m.tasks {
		if t.Completed {
			doneCount++
		} else {
			openCount++
		}
	}

	tabText := func(t boardTab, label string) string {
		return th.tab(m.tab == t).Render(label)
	}

	tabs := strings.Join([]string{
		tabText(tabOpen, fmt.Sprintf("[1] Open (%d)", openCount)),
		tabText(tabCompleted, fmt.Sprintf("[2] Completed (%d)", doneCount)),
		tabText(tabHistory, fmt.Sprintf("[3] Reward Log (%d)", len(m.completions))),
	}, "   ")

	var filterPart string
	if val := strings.TrimSpace(m.filterInput.Value()); val != "" {
		filterPart = th.tagText().Bold(true).Render("Filter: \""+val+"\"") + th.mutedText().Render(" (esc)")
	} else {
		filterPart = th.mutedText().Render("/ search")
	}

	sortPart := th.mutedText().Render("Sort: ") + lipgloss.NewStyle().Foreground(th.accent).Bold(true).Render(m.sortBy.label())
	right := sortPart + th.mutedText().Render("  •  ") + filterPart

	gap := m.width - lipgloss.Width(tabs) - lipgloss.Width(right)
	if gap < 2 {
		return tabs + "   " + right
	}
	return tabs + strings.Repeat(" ", gap) + right
}

func (m Model) renderBody(th uiTheme) string {
	if m.tab == tabHistory {
		return m.renderHistoryView(th)
	}

	items := m.visibleTasks()
	rowsCap := m.listRowsCapacity()

	totalW := max(48, m.width)
	// Right panel is ~25% of width (roughly 2/3 of the original 38% split), clamped safely.
	detailOuterW := clampInt((totalW*25)/100, 24, 42)
	if detailOuterW > totalW/2 {
		detailOuterW = max(18, totalW/3)
	}
	listOuterW := totalW - detailOuterW - 1

	listStyleW := max(10, listOuterW-2)
	listInnerW := max(6, listStyleW-2)
	detailStyleW := max(10, detailOuterW-2)
	detailInnerW := max(6, detailStyleW-2)

	leftStyle := th.panel(!m.focusDetail)
	rightStyle := th.panel(m.focusDetail)

	listPanel := leftStyle.Width(listStyleW).Height(rowsCap).MaxHeight(rowsCap + 2).
		Render(m.renderTaskList(th, items, listInnerW, rowsCap))
	detailPanel := rightStyle.Width(detailStyleW).Height(rowsCap).MaxHeight(rowsCap + 2).
		Render(m.renderDetailPane(th, detailInnerW, rowsCap))

	return lipgloss.JoinHorizontal(lipgloss.Top, listPanel, " ", detailPanel)
}

func (m Model) renderTaskList(th uiTheme, items []model.Task, innerWidth, rowsCap int) string {
	// Compute consistent left-aligned column widths across all visible items.
	diffColW := 6 // "DIFF  ", "EASY  ", "MED   ", "HARD  "
	estColW := 5  // "EST  ", "20m  ", "120m "
	rewColW := 6  // "REWARD", "+20m  ", "+1h 30m"

	totalEstMins := 0
	totalRewSec := 0
	for _, t := range items {
		totalEstMins += t.EstimatedMinutes
		rewSec := model.RewardSeconds(t.EstimatedMinutes, t.Difficulty, m.settings)
		totalRewSec += rewSec

		estW := lipgloss.Width(fmt.Sprintf("%dm", t.EstimatedMinutes)) + 2
		if estW > estColW {
			estColW = estW
		}
		rewW := lipgloss.Width("+" + model.FormatRewardCompact(rewSec))
		if rewW > rewColW {
			rewColW = rewW
		}
	}

	narrowCols := innerWidth < 40
	colLeft := th.mutedText().Render("  BOUNTY")
	var colRight string
	if narrowCols {
		colRight = padRightVisual(th.mutedText().Render("DIFF"), diffColW) +
			padRightVisual(th.mutedText().Render("REWARD"), rewColW)
	} else {
		colRight = padRightVisual(th.mutedText().Render("DIFF"), diffColW) +
			padRightVisual(th.mutedText().Render("EST"), estColW) +
			padRightVisual(th.mutedText().Render("REWARD"), rewColW)
	}
	hdrGap := max(1, innerWidth-lipgloss.Width(colLeft)-lipgloss.Width(colRight))
	colHdr := colLeft + strings.Repeat(" ", hdrGap) + colRight
	divider := th.mutedText().Render(strings.Repeat("─", innerWidth))

	tabNoun := "open"
	if m.tab == tabCompleted {
		tabNoun = "completed"
	}
	totalLine := th.subtleText().Render(fmt.Sprintf(
		"  Total (%d %s): %s est  →  ",
		len(items),
		tabNoun,
		model.FormatRewardCompact(totalEstMins*60),
	)) + th.rewardText().Render("+"+model.FormatRewardCompact(totalRewSec)+" reward")
	if lipgloss.Width(totalLine) > innerWidth {
		totalLine = th.subtleText().Render(fmt.Sprintf(
			"  Total (%d): %s → ",
			len(items),
			model.FormatRewardCompact(totalEstMins*60),
		)) + th.rewardText().Render("+"+model.FormatRewardCompact(totalRewSec))
	}

	if len(items) == 0 {
		var emptyMsg string
		if strings.TrimSpace(m.filterInput.Value()) != "" {
			emptyMsg = th.mutedText().Render("\n  No bounties match your filter. Press esc to clear.")
		} else if m.tab == tabOpen {
			emptyMsg = th.subtleText().Render("\n  The Bounty Board is empty.\n\n  Press [n] to quick-add a bounty (or [N] for detailed options).")
		} else {
			emptyMsg = th.mutedText().Render("\n  No completed one-time bounties yet.")
		}
		return colHdr + "\n" + divider + "\n" + emptyMsg
	}

	itemsCap := max(1, rowsCap-4)
	end := min(len(items), m.scroll+itemsCap)
	now := time.Now()
	lines := make([]string, 0, 4+(end-m.scroll))
	lines = append(lines, colHdr, divider)

	for i := m.scroll; i < end; i++ {
		t := items[i]
		selected := i == m.cursor

		prefix := "  "
		if selected {
			prefix = lipgloss.NewStyle().Foreground(th.primary).Bold(true).Render("▸ ")
		}

		rewardSec := model.RewardSeconds(t.EstimatedMinutes, t.Difficulty, m.settings)
		rewardTxt := th.rewardText().Render("+" + model.FormatRewardCompact(rewardSec))
		estTxt := th.subtleText().Render(fmt.Sprintf("%dm", t.EstimatedMinutes))
		diffTxt := th.difficultyBadge(t.Difficulty)
		prioTxt := th.priorityBadge(t.Priority)

		var rightMeta string
		if narrowCols {
			rightMeta = padRightVisual(diffTxt, diffColW) + padRightVisual(rewardTxt, rewColW)
		} else {
			rightMeta = padRightVisual(diffTxt, diffColW) + padRightVisual(estTxt, estColW) + padRightVisual(rewardTxt, rewColW)
		}

		var candidateExtras []string
		if t.Repeatable {
			if t.CompletedCount > 0 {
				candidateExtras = append(candidateExtras, th.repeatBadge().Render(fmt.Sprintf("↻×%d", t.CompletedCount)))
			} else {
				candidateExtras = append(candidateExtras, th.repeatBadge().Render("↻"))
			}
		}
		if t.DueDate != "" {
			switch {
			case t.IsOverdue(now):
				candidateExtras = append(candidateExtras, th.overdueText().Render("!"+t.DueDate))
			case t.IsDueToday(now):
				candidateExtras = append(candidateExtras, th.dueTodayText().Render("TODAY"))
			default:
				candidateExtras = append(candidateExtras, th.mutedText().Render(t.DueDate))
			}
		}
		for idx, tag := range t.Tags {
			if idx >= 2 {
				candidateExtras = append(candidateExtras, th.mutedText().Render(fmt.Sprintf("+%d", len(t.Tags)-2)))
				break
			}
			candidateExtras = append(candidateExtras, th.tagText().Render("#"+tag))
		}

		baseUsed := lipgloss.Width(prefix) + lipgloss.Width(prioTxt) + 1 + lipgloss.Width(rightMeta) + 1
		avail := innerWidth - baseUsed
		if avail < 1 {
			prioTxt = ""
			rightMeta = rewardTxt
			baseUsed = lipgloss.Width(prefix) + lipgloss.Width(rightMeta) + 1
			avail = max(1, innerWidth-baseUsed)
		}

		// Fit as many extras as possible while keeping at least 10 columns for the title.
		extraStr := ""
		for _, ex := range candidateExtras {
			exW := lipgloss.Width(ex) + 1
			if avail-(lipgloss.Width(extraStr)+exW) >= 10 {
				extraStr += " " + ex
			}
		}

		titleBudget := max(1, avail-lipgloss.Width(extraStr))
		titleStr := truncateText(t.Title, titleBudget)
		if selected {
			titleStr = th.selectedRow().Render(titleStr)
		} else {
			titleStr = th.normalRow().Render(titleStr)
		}

		var rowLeft string
		if prioTxt != "" {
			rowLeft = prefix + prioTxt + " " + titleStr + extraStr
		} else {
			rowLeft = prefix + titleStr + extraStr
		}

		gap := innerWidth - lipgloss.Width(rowLeft) - lipgloss.Width(rightMeta)
		if gap < 1 {
			gap = 1
		}
		line := rowLeft + strings.Repeat(" ", gap) + rightMeta
		lines = append(lines, line)
	}

	// Pad empty rows so the total bar always stays neatly pinned at the bottom of the panel.
	for len(lines) < 2+itemsCap {
		lines = append(lines, "")
	}
	lines = append(lines, divider, totalLine)

	return strings.Join(lines, "\n")
}

func padRightVisual(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func (m Model) renderDetailPane(th uiTheme, innerWidth, rowsCap int) string {
	t, ok := m.selectedTask()
	if !ok {
		return th.mutedText().Render("\nSelect a bounty to inspect or edit.")
	}

	now := time.Now()
	rewardSec := model.RewardSeconds(t.EstimatedMinutes, t.Difficulty, m.settings)
	rewardMins := model.RewardMinutes(t.EstimatedMinutes, t.Difficulty, m.settings)

	renderProp := func(fld detailField, label string, val string) string {
		selected := m.focusDetail && m.detailCursor == fld
		prefix := " "
		lblStyle := th.mutedText()
		if selected {
			prefix = lipgloss.NewStyle().Foreground(th.primary).Bold(true).Render("▸")
			lblStyle = lipgloss.NewStyle().Foreground(th.primary).Bold(true)
		}

		labelPart := lblStyle.Render(fmt.Sprintf("%-6s", label))
		if selected && m.detailEditing && fld != dfDifficulty && fld != dfPriority && fld != dfRepeatable {
			m.detailInput.Width = max(6, innerWidth-9)
			return prefix + labelPart + " " + m.detailInput.View()
		}

		maxValW := max(4, innerWidth-8)
		valStr := truncateText(val, maxValW)
		if selected {
			valStr = th.selectedRow().Render(valStr)
		} else {
			valStr = th.normalRow().Render(valStr)
		}
		return prefix + labelPart + " " + valStr
	}

	dueDisplay := "none"
	if t.DueDate != "" {
		switch {
		case t.IsOverdue(now):
			dueDisplay = t.DueDate + " (!)"
		case t.IsDueToday(now):
			dueDisplay = t.DueDate + " (today)"
		default:
			dueDisplay = t.DueDate
		}
	}

	repDisplay := "One-time"
	if t.Repeatable {
		repDisplay = fmt.Sprintf("Repeat (×%d)", t.CompletedCount)
	}

	tagsDisplay := "none"
	if len(t.Tags) > 0 {
		formatted := make([]string, len(t.Tags))
		for i, tag := range t.Tags {
			formatted[i] = "#" + tag
		}
		tagsDisplay = strings.Join(formatted, " ")
	}

	notesDisplay := t.Notes
	if notesDisplay == "" {
		notesDisplay = "none"
	}

	headerLine := lipgloss.NewStyle().Bold(true).Foreground(th.primary).Render(truncateText("DETAILS", innerWidth))
	if m.focusDetail {
		headerLine = lipgloss.NewStyle().Bold(true).Foreground(th.accent).Render(truncateText("EDIT PROPERTIES", innerWidth))
	}
	divider := th.mutedText().Render(strings.Repeat("─", innerWidth))

	lines := []string{
		headerLine,
		divider,
		renderProp(dfTitle, "Title", t.Title),
		renderProp(dfEstMins, "Est.", fmt.Sprintf("%dm", t.EstimatedMinutes)),
		renderProp(dfDifficulty, "Diff.", t.Difficulty.Label()),
		renderProp(dfPriority, "Prio.", t.Priority.Label()),
		renderProp(dfDueDate, "Due", dueDisplay),
		renderProp(dfRepeatable, "Type", repDisplay),
		renderProp(dfTags, "Tags", tagsDisplay),
		renderProp(dfNotes, "Notes", notesDisplay),
	}

	if m.detailErr != "" {
		lines = append(lines, th.toast(toastAlert).Render(truncateText("! "+m.detailErr, innerWidth)))
	}

	lines = append(lines,
		divider,
		th.rewardText().Render(truncateText("Reward: +"+model.FormatRewardCompact(rewardSec), innerWidth)),
		th.mutedText().Render(truncateText(fmt.Sprintf("%.2g×%.2g×%dm=%.1fm", m.settings.BaseConstant, m.settings.Multiplier(t.Difficulty), t.EstimatedMinutes, rewardMins), innerWidth)),
	)

	if m.focusDetail {
		hint := "←/h back • ↑↓/jk • ⏎ edit"
		if m.detailEditing {
			hint = "⏎ save • esc cancel"
		}
		lines = append(lines, th.mutedText().Render(truncateText(hint, innerWidth)))
	} else {
		lines = append(lines, th.mutedText().Render(truncateText("→/l edit properties", innerWidth)))
	}

	if len(lines) > rowsCap {
		lines = lines[:rowsCap]
	}
	return strings.Join(lines, "\n")
}

func (m Model) filterModalView(th uiTheme) string {
	items := m.visibleTasks()
	matchText := fmt.Sprintf("Matching %d bounties on current tab", len(items))
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(th.primary).Render("SEARCH & FILTER BOUNTIES"),
		th.subtleText().Render(matchText),
		"",
		lipgloss.NewStyle().Foreground(th.accent).Bold(true).Render("Query: ") + m.filterInput.View(),
		"",
		th.mutedText().Render("enter apply filter • esc clear & close"),
	}
	boxWidth := min(62, max(40, m.width-6))
	return th.modalBox().Width(boxWidth).Render(strings.Join(lines, "\n"))
}

func (m Model) renderHistoryView(th uiTheme) string {
	rowsCap := m.listRowsCapacity()
	panelW := max(40, m.width-2)
	innerW := panelW - 4

	summary := th.subtleText().Render(fmt.Sprintf(
		"  Total Earned: %s   •   Total Spent: %s   •   Banked: %s",
		model.FormatRewardCompact(m.bank.TotalEarnedSeconds),
		model.FormatRewardCompact(m.bank.TotalSpentSeconds),
		model.FormatDuration(m.bank.BankedSeconds),
	))
	divider := th.mutedText().Render(strings.Repeat("─", innerW))

	if len(m.completions) == 0 {
		content := summary + "\n" + divider + "\n" + th.mutedText().Render("\n  No bounties finished yet. Finish a task in [1] Open to log rewards here.")
		return th.panel(true).Width(panelW).Height(rowsCap).Render(content)
	}

	itemsCap := max(1, rowsCap-2)
	start := 0
	if m.historyC >= itemsCap {
		start = m.historyC - itemsCap + 1
	}
	end := min(len(m.completions), start+itemsCap)

	lines := make([]string, 0, 2+(end-start))
	lines = append(lines, summary, divider)
	for i := start; i < end; i++ {
		e := m.completions[i]
		ts := th.mutedText().Render(e.CompletedAt.Format("2006-01-02 15:04"))
		diff := th.difficultyBadge(e.Difficulty)
		rew := th.rewardText().Render("+" + model.FormatRewardCompact(e.RewardSeconds))
		right := fmt.Sprintf("[%s] %dm → %s", diff, e.EstimatedMinutes, rew)

		prefix := "  "
		if i == m.historyC {
			prefix = lipgloss.NewStyle().Foreground(th.primary).Bold(true).Render("▸ ")
		}
		budget := max(10, innerW-lipgloss.Width(prefix)-lipgloss.Width(ts)-lipgloss.Width(right)-4)
		titleStr := truncateText(e.TaskTitle, budget)
		if i == m.historyC {
			titleStr = th.selectedRow().Render(titleStr)
		}
		left := prefix + ts + "  " + titleStr
		gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(right))
		lines = append(lines, left+strings.Repeat(" ", gap)+right)
	}
	return th.panel(true).Width(panelW).Height(rowsCap).Render(strings.Join(lines, "\n"))
}

func (m Model) renderToast(th uiTheme) string {
	if m.toast == "" {
		return th.mutedText().Render("Ready. Press [n] quick-add, [N] detailed, [→/l] edit properties, or [space] timer.")
	}
	switch m.toastKind {
	case toastSuccess:
		return th.toast(toastSuccess).Render("✓ " + m.toast)
	case toastAlert:
		return th.toast(toastAlert).Render("! " + m.toast)
	default:
		return th.toast(toastInfo).Render("• " + m.toast)
	}
}

func (m Model) renderFooter(th uiTheme) string {
	pair := func(k, desc string) string {
		return th.helpKey().Render(k) + " " + th.helpDesc().Render(desc)
	}
	if m.focusDetail {
		return strings.Join([]string{
			pair("←/h/esc", "back"),
			pair("↑↓/jk", "field"),
			pair("⏎/space", "edit/cycle"),
			pair("d", "done"),
			pair("x", "del"),
			pair("p", "timer"),
			pair("?", "help"),
			pair("q", "quit"),
		}, "  ")
	}

	items := []string{
		pair("n/N", "quick/new"),
		pair("→/l", "props"),
		pair("d", "done"),
		pair("x", "del"),
		pair("space/p", "timer"),
		pair("/", "search"),
		pair("s", "sort"),
		pair("S", "settings"),
		pair("?", "help"),
		pair("q", "quit"),
	}
	if m.tab == tabCompleted {
		items[2] = pair("r", "reopen")
	} else if m.tab == tabHistory {
		return strings.Join([]string{
			pair("↑↓/jk", "select"),
			pair("x", "del log"),
			pair("1/2/3", "tabs"),
			pair("space/p", "timer"),
			pair("S", "settings"),
			pair("?", "help"),
			pair("q", "quit"),
		}, "  ")
	}
	return strings.Join(items, "  ")
}

func (m Model) helpView(th uiTheme) string {
	row := func(k, desc string) string {
		return th.helpKey().Width(16).Render(k) + th.helpDesc().Render(desc)
	}
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(th.primary).Render("BOUNTY BOARD — KEYBINDINGS"),
		"",
		row("n / a", "Quick-add a bounty (title, est. time, difficulty, priority)"),
		row("N", "Post a detailed bounty (with tags, due date, repeatable, notes)"),
		row("→ / l", "Move into right pane to edit any bounty property inline"),
		row("← / h", "Return from right pane back to the bounty list"),
		row("e", "Open full edit modal for selected bounty"),
		row("d / Enter", "Mark selected bounty done & bank reward minutes"),
		row("r", "Reopen completed bounty (undoes reward log & bank credit)"),
		row("x", "Delete selected bounty or reward log entry (with confirmation)"),
		row("Space / p", "Start or pause the banked playtime timer"),
		row("1 / 2 / 3", "Switch between Open, Completed, and Reward Log"),
		row("/", "Open central search & filter window (esc clears)"),
		row("s", "Cycle sort order (Priority, Due, Reward, Difficulty, Newest)"),
		row("S / ,", "Open Settings (Theme, Formula & Notifications)"),
		row("↑↓ / j k", "Move cursor (wraps top ↔ bottom)"),
		row("q / Ctrl+C", "Save timer state and quit"),
		"",
		th.mutedText().Render("Reward = Base Constant × Difficulty Multiplier × Estimated Minutes"),
		th.mutedText().Render("Press any key (esc/?/enter) to close."),
	}
	return th.modalBox().Width(min(74, max(48, m.width-4))).Render(strings.Join(lines, "\n"))
}

func truncateText(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
