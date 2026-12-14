package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/chris/bounty-board/internal/model"
	"github.com/chris/bounty-board/internal/store"
)

func newTestModel(t *testing.T) (Model, *store.Store) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "tui-test.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = s.Close()
	})
	cfg := model.DefaultSettings()
	cfg.TerminalBell = false
	cfg.DesktopNotify = false
	if err := s.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	m, err := NewModel(s)
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	return m, s
}

func sendKey(m Model, k string) (Model, tea.Cmd) {
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	case "ctrl+s":
		msg = tea.KeyMsg{Type: tea.KeyCtrlS}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func TestClaimBountyAndTickTimerPersistence(t *testing.T) {
	m, s := newTestModel(t)

	// Add task directly via form submission.
	m, _ = sendKey(m, "n")
	if m.modal != modalTaskForm {
		t.Fatalf("expected task form modal, got %v", m.modal)
	}
	m.form.titleIn.SetValue("Clean inbox")
	m.form.estIn.SetValue("10")
	m.form.diffIdx = 0 // Easy (0.5x) -> 5m = 300s
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalNone {
		t.Fatalf("expected modal to close after submit, err=%q", m.form.errMsg)
	}
	if len(m.tasks) != 1 {
		t.Fatalf("expected 1 task, got %d", len(m.tasks))
	}

	// Claim the bounty with 'd'.
	m, _ = sendKey(m, "d")
	if m.bank.BankedSeconds != 300 {
		t.Fatalf("BankedSeconds = %d, want 300", m.bank.BankedSeconds)
	}

	// Start timer with spacebar, simulate 7 ticks, then pause.
	m, _ = sendKey(m, " ")
	if !m.timerRunning {
		t.Fatal("expected timerRunning to be true")
	}
	token := m.timerToken
	for i := 0; i < 7; i++ {
		next, _ := m.Update(tickMsg{token: token})
		m = next.(Model)
	}
	// Stale token tick must be ignored.
	next, _ := m.Update(tickMsg{token: token - 1})
	m = next.(Model)

	if m.bank.BankedSeconds != 293 {
		t.Fatalf("BankedSeconds after 7 ticks = %d, want 293", m.bank.BankedSeconds)
	}

	// Pause timer and verify SQLite persisted 293s.
	m, _ = sendKey(m, " ")
	if m.timerRunning {
		t.Fatal("expected timerRunning to be false after pause")
	}
	persisted, err := s.GetBank()
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	if persisted.BankedSeconds != 293 || persisted.TotalSpentSeconds != 7 {
		t.Fatalf("unexpected persisted bank: %+v", persisted)
	}

	// Drain remaining seconds down to 0 and verify timer stops cleanly.
	m.bank.BankedSeconds = 1
	m, _ = sendKey(m, " ")
	next, _ = m.Update(tickMsg{token: m.timerToken})
	m = next.(Model)
	if m.timerRunning {
		t.Fatal("expected timer to stop at 0")
	}
	if m.bank.BankedSeconds != 0 {
		t.Fatalf("expected 0 banked seconds, got %d", m.bank.BankedSeconds)
	}
}

func TestQuickAddVsDetailedAndGhostTitle(t *testing.T) {
	m, s := newTestModel(t)

	// Create first task via quick-add ('n').
	m, _ = sendKey(m, "n")
	if !m.form.quickMode {
		t.Fatal("expected 'n' to open quick-add form")
	}
	// Quick-add should skip Tags/Due/Repeatable/Notes:
	// fieldTitle -> fieldEstMins -> fieldDifficulty -> fieldPriority -> fieldSubmit -> fieldTitle
	m, _ = sendKey(m, "tab")
	if m.form.focus != fieldEstMins {
		t.Fatalf("expected focus fieldEstMins, got %v", m.form.focus)
	}
	m, _ = sendKey(m, "tab")
	m, _ = sendKey(m, "tab")
	m, _ = sendKey(m, "tab")
	if m.form.focus != fieldSubmit {
		t.Fatalf("expected focus fieldSubmit, got %v", m.form.focus)
	}
	m, _ = sendKey(m, "tab")
	if m.form.focus != fieldTitle {
		t.Fatalf("expected focus to wrap to fieldTitle, got %v", m.form.focus)
	}

	m.form.titleIn.SetValue("Future of Remote Work Post")
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalNone {
		t.Fatalf("expected quick-add submit to succeed, err=%q", m.form.errMsg)
	}
	if m.lastTaskTitle != "Future of Remote Work Post" {
		t.Fatalf("lastTaskTitle = %q, want %q", m.lastTaskTitle, "Future of Remote Work Post")
	}
	persistedTitle, err := s.GetLastTaskTitle()
	if err != nil || persistedTitle != "Future of Remote Work Post" {
		t.Fatalf("GetLastTaskTitle = (%q, %v)", persistedTitle, err)
	}

	// Open quick-add again: placeholder is last title, value is blank, and ctrl+s without moving off treats it as blank.
	m, _ = sendKey(m, "n")
	if !m.form.ghostActive || m.form.titleIn.Value() != "" || m.form.titleIn.Placeholder != "Future of Remote Work Post" {
		t.Fatalf("unexpected ghost state: active=%v val=%q placeholder=%q", m.form.ghostActive, m.form.titleIn.Value(), m.form.titleIn.Placeholder)
	}
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalTaskForm || m.form.errMsg == "" {
		t.Fatalf("expected blank title validation error when not moved off, modal=%v err=%q", m.modal, m.form.errMsg)
	}

	// Typing dismisses ghost and types as though blank.
	m, _ = sendKey(m, "A")
	if m.form.ghostActive || m.form.titleIn.Value() != "A" {
		t.Fatalf("expected typing to dismiss ghost and set value 'A', got active=%v val=%q", m.form.ghostActive, m.form.titleIn.Value())
	}
	m, _ = sendKey(m, "esc")

	// Pressing right arrow accepts ghost into Title and stays on Title.
	m, _ = sendKey(m, "n")
	m, _ = sendKey(m, "right")
	if m.form.focus != fieldTitle || m.form.titleIn.Value() != "Future of Remote Work Post" || m.form.ghostActive {
		t.Fatalf("right arrow should fill ghost on fieldTitle, got focus=%v val=%q active=%v", m.form.focus, m.form.titleIn.Value(), m.form.ghostActive)
	}
	m, _ = sendKey(m, "esc")

	// Pressing down/tab on detailed screen ('N') fills ghost and moves off Title, visiting Tags.
	m, _ = sendKey(m, "N")
	if m.form.quickMode {
		t.Fatal("expected 'N' to open detailed creation form")
	}
	if !m.form.ghostActive || m.form.titleIn.Value() != "" {
		t.Fatalf("expected ghostActive on detailed form, got active=%v val=%q", m.form.ghostActive, m.form.titleIn.Value())
	}
	m, _ = sendKey(m, "down")
	if m.form.focus != fieldEstMins || m.form.titleIn.Value() != "Future of Remote Work Post" || m.form.ghostActive {
		t.Fatalf("down arrow should fill ghost and move to EstMins, got focus=%v val=%q active=%v", m.form.focus, m.form.titleIn.Value(), m.form.ghostActive)
	}
	// Verify detailed mode visits fieldTags.
	m, _ = sendKey(m, "tab") // Difficulty
	m, _ = sendKey(m, "tab") // Priority
	m, _ = sendKey(m, "tab") // Tags
	if m.form.focus != fieldTags {
		t.Fatalf("expected detailed form to visit fieldTags, got %v", m.form.focus)
	}
}

func TestTwoPanelNoFoldWrapRightPaneEditFilterAndDelete(t *testing.T) {
	m, s := newTestModel(t)

	// Create two tasks with long titles and tags to stress narrow two-panel rendering.
	_, err := s.CreateTask(model.Task{
		Title:            "Extremely Long Task Title That Should Truncate Cleanly Without Folding",
		Tags:             []string{"alpha", "beta", "gamma"},
		EstimatedMinutes: 45,
		Difficulty:       model.DifficultyHard,
		Priority:         model.PriorityUrgent,
		DueDate:          "2026-12-01",
		Repeatable:       true,
	})
	if err != nil {
		t.Fatalf("CreateTask 1: %v", err)
	}
	_, err = s.CreateTask(model.Task{
		Title:            "Second Bounty Item",
		Tags:             []string{"work"},
		EstimatedMinutes: 15,
		Difficulty:       model.DifficultyEasy,
		Priority:         model.PriorityLow,
	})
	if err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}
	if err := m.reloadTasks(); err != nil {
		t.Fatalf("reloadTasks: %v", err)
	}

	// Verify wrapping top <-> bottom in task list.
	if m.cursor != 0 {
		t.Fatalf("initial cursor = %d, want 0", m.cursor)
	}
	m, _ = sendKey(m, "up")
	if m.cursor != 1 {
		t.Fatalf("up from 0 should wrap to 1, got %d", m.cursor)
	}
	m, _ = sendKey(m, "down")
	if m.cursor != 0 {
		t.Fatalf("down from 1 should wrap to 0, got %d", m.cursor)
	}

	// Verify always two-panel horizontal layout and no folded/overflowing rows across narrow widths.
	for _, w := range []int{60, 75, 85, 100, 130} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		m = next.(Model)
		view := m.View()
		if view == "" {
			t.Fatalf("empty view at width %d", w)
		}
		// RenderBody should always produce two panels side-by-side (left + right height == rowsCap + 2).
		bodyLines := splitLines(m.renderBody(resolveTheme(m.settings.UseTerminalColors, m.settings.Theme)))
		wantBodyH := m.listRowsCapacity() + 2
		if len(bodyLines) != wantBodyH {
			t.Fatalf("width %d: body height = %d, want %d (panel folded or stacked!)", w, len(bodyLines), wantBodyH)
		}
	}

	// Right arrow moves cursor into right pane and edits properties inline.
	m, _ = sendKey(m, "right")
	if !m.focusDetail || m.detailCursor != dfTitle {
		t.Fatalf("expected focusDetail=true on dfTitle, got focus=%v cursor=%v", m.focusDetail, m.detailCursor)
	}
	// Move down twice to dfDifficulty and cycle Hard -> Easy.
	m, _ = sendKey(m, "down") // Est.
	m, _ = sendKey(m, "down") // Diff.
	if m.detailCursor != dfDifficulty {
		t.Fatalf("expected dfDifficulty, got %v", m.detailCursor)
	}
	m, _ = sendKey(m, "enter")
	sel, ok := m.selectedTask()
	if !ok || sel.Difficulty != model.DifficultyEasy {
		t.Fatalf("expected difficulty cycled to easy, got %+v", sel.Difficulty)
	}
	// Move back up to dfTitle, edit inline, and return left.
	m, _ = sendKey(m, "up")
	m, _ = sendKey(m, "up")
	m, _ = sendKey(m, "enter")
	if !m.detailEditing {
		t.Fatal("expected detailEditing=true on dfTitle enter")
	}
	m.detailInput.SetValue("Renamed Bounty")
	m, _ = sendKey(m, "enter")
	if m.detailEditing {
		t.Fatalf("expected detailEditing=false after save, err=%q", m.detailErr)
	}
	sel, _ = m.selectedTask()
	if sel.Title != "Renamed Bounty" {
		t.Fatalf("expected renamed title, got %q", sel.Title)
	}
	m, _ = sendKey(m, "left")
	if m.focusDetail {
		t.Fatal("expected left arrow to return focus to task list")
	}

	// Central filter modal ('/').
	m, _ = sendKey(m, "/")
	if m.modal != modalFilter {
		t.Fatalf("expected modalFilter, got %v", m.modal)
	}
	m, _ = sendKey(m, "S")
	m, _ = sendKey(m, "e")
	m, _ = sendKey(m, "c")
	m, _ = sendKey(m, "enter")
	if m.modal != modalNone {
		t.Fatalf("expected modalFilter to close on enter")
	}
	if got := len(m.visibleTasks()); got != 1 {
		t.Fatalf("expected 1 filtered task, got %d", got)
	}
	m, _ = sendKey(m, "esc")
	if got := len(m.visibleTasks()); got != 2 {
		t.Fatalf("expected 2 tasks after esc clear, got %d", got)
	}

	// 'x' deletes with confirmation.
	m, _ = sendKey(m, "x")
	if m.confirmDeleteID == 0 {
		t.Fatal("expected confirmDeleteID set on 'x'")
	}
	m, _ = sendKey(m, "y")
	if len(m.tasks) != 1 {
		t.Fatalf("expected 1 task remaining after delete, got %d", len(m.tasks))
	}

	// Vim keys (h/j/k/l) + Theme persistence in Settings ('S').
	m, _ = sendKey(m, "l")
	if !m.focusDetail {
		t.Fatal("expected 'l' to focus detail pane")
	}
	m, _ = sendKey(m, "j")
	if m.detailCursor != dfEstMins {
		t.Fatalf("expected 'j' to move down to dfEstMins, got %v", m.detailCursor)
	}
	m, _ = sendKey(m, "k")
	if m.detailCursor != dfTitle {
		t.Fatalf("expected 'k' to move up to dfTitle, got %v", m.detailCursor)
	}
	m, _ = sendKey(m, "h")
	if m.focusDetail {
		t.Fatal("expected 'h' to return to left panel")
	}

	if !m.settings.UseTerminalColors || m.settings.Theme != model.ThemeNord {
		t.Fatalf("expected default UseTerminalColors=true and theme=%q, got (%v, %q)", model.ThemeNord, m.settings.UseTerminalColors, m.settings.Theme)
	}
	m, _ = sendKey(m, "S")
	if m.modal != modalSettings {
		t.Fatalf("expected modalSettings, got %v", m.modal)
	}
	m, _ = sendKey(m, " ") // toggle UseTerminalColors off
	m, _ = sendKey(m, "j") // move to sfTheme
	m, _ = sendKey(m, "l") // cycle Nord -> Gruvbox
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalNone || m.settings.UseTerminalColors || m.settings.Theme != model.ThemeGruvbox {
		t.Fatalf("expected UseTerminalColors=false and theme=%q, got modal=%v useTerm=%v theme=%q", model.ThemeGruvbox, m.modal, m.settings.UseTerminalColors, m.settings.Theme)
	}
	persistedCfg, err := s.GetSettings()
	if err != nil || persistedCfg.UseTerminalColors || persistedCfg.Theme != model.ThemeGruvbox {
		t.Fatalf("expected persisted UseTerminalColors=false and theme=%q, got (%+v, %v)", model.ThemeGruvbox, persistedCfg, err)
	}

	// New tasks copy the estimated minutes of the last entered task.
	m, _ = sendKey(m, "n")
	m.form.titleIn.SetValue("45m Task")
	m.form.estIn.SetValue("45")
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalNone {
		t.Fatalf("expected submit success, err=%q", m.form.errMsg)
	}
	m, _ = sendKey(m, "N")
	if m.form.estIn.Value() != "45" {
		t.Fatalf("expected new task Est. Minutes to copy last task's 45, got %q", m.form.estIn.Value())
	}
}

func TestTodoFeaturesAndBugFixes(t *testing.T) {
	m, s := newTestModel(t)

	// 1. Terminal colors + Theme combinations are independent, not mutually exclusive.
	nordTerm := resolveTheme(true, model.ThemeNord)
	gruvTerm := resolveTheme(true, model.ThemeGruvbox)
	if nordTerm.primary != lipgloss.Color("12") || nordTerm.accent != lipgloss.Color("15") {
		t.Fatalf("expected Nord terminal theme to map to ANSI blue/white, got %+v", nordTerm)
	}
	if gruvTerm.primary == nordTerm.primary && gruvTerm.accent == nordTerm.accent {
		t.Fatalf("expected Gruvbox and Nord terminal themes to have distinct ANSI mappings")
	}

	// Create tasks with varied difficulty, priority, due dates, and durations.
	_, err := s.CreateTask(model.Task{
		Title:            "Easy Quick",
		EstimatedMinutes: 10,
		Difficulty:       model.DifficultyEasy,
		Priority:         model.PriorityLow,
		DueDate:          "2026-12-20",
	})
	if err != nil {
		t.Fatalf("CreateTask 1: %v", err)
	}
	_, err = s.CreateTask(model.Task{
		Title:            "Hard Long",
		EstimatedMinutes: 120,
		Difficulty:       model.DifficultyHard,
		Priority:         model.PriorityUrgent,
		DueDate:          "2026-12-10",
	})
	if err != nil {
		t.Fatalf("CreateTask 2: %v", err)
	}
	if err := m.reloadTasks(); err != nil {
		t.Fatalf("reloadTasks: %v", err)
	}

	// 2. Inverse sorting cycling checks all 10 modes.
	wantSorts := []sortMode{
		sortPriorityAsc,
		sortDueAsc,
		sortDueDesc,
		sortRewardDesc,
		sortRewardAsc,
		sortDifficultyAsc,
		sortDifficultyDesc,
		sortNewest,
		sortOldest,
		sortPriorityDesc,
	}
	for _, want := range wantSorts {
		m, _ = sendKey(m, "s")
		if m.sortBy != want {
			t.Fatalf("sortBy = %v (%s), want %v (%s)", m.sortBy, m.sortBy.label(), want, want.label())
		}
		items := m.visibleTasks()
		switch want {
		case sortDifficultyAsc:
			if items[0].Difficulty != model.DifficultyEasy {
				t.Fatalf("sortDifficultyAsc: first item = %s, want easy", items[0].Difficulty)
			}
		case sortDifficultyDesc:
			if items[0].Difficulty != model.DifficultyHard {
				t.Fatalf("sortDifficultyDesc: first item = %s, want hard", items[0].Difficulty)
			}
		case sortOldest:
			if items[0].Title != "Easy Quick" {
				t.Fatalf("sortOldest: first item = %q, want Easy Quick", items[0].Title)
			}
		case sortNewest:
			if items[0].Title != "Hard Long" {
				t.Fatalf("sortNewest: first item = %q, want Hard Long", items[0].Title)
			}
		}
	}

	// 3. Left-aligned DIFF, EST, REWARD columns + total estimated & reward time.
	th := resolveTheme(m.settings.UseTerminalColors, m.settings.Theme)
	listOut := stripANSI(m.renderTaskList(th, m.visibleTasks(), 76, 12))
	lines := splitLines(listOut)
	hdrIdx := visualIndex(lines[0], "DIFF")
	estHdrIdx := visualIndex(lines[0], "EST")
	rewHdrIdx := visualIndex(lines[0], "REWARD")
	if hdrIdx < 0 || estHdrIdx < 0 || rewHdrIdx < 0 {
		t.Fatalf("missing column headers in %q", lines[0])
	}
	// Row 0 = Hard Long (HARD, 120m, +3h), Row 1 = Easy Quick (EASY, 10m, +5m)
	if idx := visualIndex(lines[2], "HARD"); idx != hdrIdx {
		t.Fatalf("row 2 HARD col=%d, want %d (line=%q)", idx, hdrIdx, lines[2])
	}
	if idx := visualIndex(lines[2], "120m"); idx != estHdrIdx {
		t.Fatalf("row 2 120m col=%d, want %d (line=%q)", idx, estHdrIdx, lines[2])
	}
	if idx := visualIndex(lines[2], "+3h"); idx != rewHdrIdx {
		t.Fatalf("row 2 +3h col=%d, want %d (line=%q)", idx, rewHdrIdx, lines[2])
	}
	if idx := visualIndex(lines[3], "EASY"); idx != hdrIdx {
		t.Fatalf("row 3 EASY col=%d, want %d (line=%q)", idx, hdrIdx, lines[3])
	}
	if idx := visualIndex(lines[3], "10m"); idx != estHdrIdx {
		t.Fatalf("row 3 10m col=%d, want %d (line=%q)", idx, estHdrIdx, lines[3])
	}
	if idx := visualIndex(lines[3], "+5m"); idx != rewHdrIdx {
		t.Fatalf("row 3 +5m col=%d, want %d (line=%q)", idx, rewHdrIdx, lines[3])
	}
	lastLine := lines[len(lines)-1]
	// Total est = 130m = 2h 10m, total reward = 185m = 3h 5m
	if !strings.Contains(lastLine, "2h 10m est") || !strings.Contains(lastLine, "+3h 5m reward") {
		t.Fatalf("expected open totals in %q", lastLine)
	}

	// 4. Changing reward ratio in Settings updates displayed rewards immediately.
	m, _ = sendKey(m, "S")
	m, _ = sendKey(m, "j") // sfTheme
	m, _ = sendKey(m, "j") // sfBaseConstant
	m.settingsModal.baseIn.SetValue("2")
	m, _ = sendKey(m, "ctrl+s")
	if m.modal != modalNone {
		t.Fatalf("expected settings save, err=%q", m.settingsModal.errMsg)
	}
	updatedList := stripANSI(m.renderTaskList(th, m.visibleTasks(), 76, 12))
	if !strings.Contains(updatedList, "+6h") || !strings.Contains(updatedList, "+6h 10m reward") {
		t.Fatalf("expected immediate doubled rewards after settings save, got:\n%s", updatedList)
	}

	// 5. Mouse wheel scrolling: 1 at a time in opposite direction (WheelUp -> down, WheelDown -> up).
	m.cursor = 0
	next, _ := m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp})
	m = next.(Model)
	if m.cursor != 1 {
		t.Fatalf("MouseButtonWheelUp should move 1 down to cursor=1, got %d", m.cursor)
	}
	next, _ = m.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	m = next.(Model)
	if m.cursor != 0 {
		t.Fatalf("MouseButtonWheelDown should move 1 up to cursor=0, got %d", m.cursor)
	}

	// 6. Complete a task, reopen it on Completed tab -> removes from Reward Log & deducts bank.
	m, _ = sendKey(m, "d")
	if m.bank.BankedSeconds == 0 || len(m.completions) != 1 {
		t.Fatalf("expected completion logged and banked, bank=%+v len=%d", m.bank, len(m.completions))
	}
	m, _ = sendKey(m, "2") // Completed tab
	m, _ = sendKey(m, "r") // Reopen
	if m.bank.BankedSeconds != 0 || len(m.completions) != 0 {
		t.Fatalf("expected reopen to undo bank & reward log, bank=%+v len=%d", m.bank, len(m.completions))
	}

	// 7. Complete again, switch to Reward Log ('3'), and delete entry with 'x' -> 'y'.
	m, _ = sendKey(m, "1")
	m, _ = sendKey(m, "d")
	if m.bank.BankedSeconds == 0 || len(m.completions) != 1 {
		t.Fatalf("expected completion before log delete, bank=%+v len=%d", m.bank, len(m.completions))
	}
	m, _ = sendKey(m, "3") // Reward Log
	m, _ = sendKey(m, "x")
	if !m.confirmDeleteIsLog || m.confirmDeleteID == 0 {
		t.Fatalf("expected log delete confirmation prompt")
	}
	m, _ = sendKey(m, "y")
	if m.bank.BankedSeconds != 0 || len(m.completions) != 0 {
		t.Fatalf("expected Reward Log delete to remove entry and deduct bank, bank=%+v len=%d", m.bank, len(m.completions))
	}
}

func visualIndex(s, sub string) int {
	b := strings.Index(s, sub)
	if b < 0 {
		return -1
	}
	return utf8.RuneCountInString(s[:b])
}

func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inEsc := false
	for i := 0; i < len(s); i++ {
		if inEsc {
			if (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z') {
				inEsc = false
			}
			continue
		}
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			inEsc = true
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}
