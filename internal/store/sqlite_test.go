package store

import (
	"path/filepath"
	"testing"

	"github.com/chris/bounty-board/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "bounty.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open(%q): %v", dbPath, err)
	}
	t.Cleanup(func() {
		_ = s.Close()
	})
	return s
}

func TestStoreCRUDAndComplete(t *testing.T) {
	s := openTestStore(t)

	created, err := s.CreateTask(model.Task{
		Title:            "Write tests",
		Notes:            "Cover sqlite store",
		Tags:             []string{"go", "testing"},
		EstimatedMinutes: 40,
		Difficulty:       model.DifficultyHard,
		Priority:         model.PriorityHigh,
		DueDate:          "2026-12-10",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected non-zero ID")
	}

	created.EstimatedMinutes = 20
	updated, err := s.UpdateTask(created)
	if err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	if updated.EstimatedMinutes != 20 {
		t.Fatalf("expected 20 estimated minutes, got %d", updated.EstimatedMinutes)
	}

	res, err := s.CompleteTask(created.ID)
	if err != nil {
		t.Fatalf("CompleteTask: %v", err)
	}
	// Hard (1.5) * 20m = 30m = 1800s
	if res.RewardSeconds != 1800 {
		t.Fatalf("RewardSeconds = %d, want 1800", res.RewardSeconds)
	}
	if res.Bank.BankedSeconds != 1800 || res.Bank.TotalEarnedSeconds != 1800 {
		t.Fatalf("unexpected bank after completion: %+v", res.Bank)
	}
	if !res.Task.Completed || res.Task.CompletedCount != 1 {
		t.Fatalf("unexpected task state after completion: %+v", res.Task)
	}

	bank, deducted, err := s.ReopenTask(created.ID)
	if err != nil {
		t.Fatalf("ReopenTask: %v", err)
	}
	if deducted != 1800 || bank.BankedSeconds != 0 || bank.TotalEarnedSeconds != 0 {
		t.Fatalf("ReopenTask should deduct 1800s from bank, got deducted=%d bank=%+v", deducted, bank)
	}
	logAfterReopen, err := s.ListCompletions(10)
	if err != nil {
		t.Fatalf("ListCompletions after reopen: %v", err)
	}
	if len(logAfterReopen) != 0 {
		t.Fatalf("expected completion entry removed on reopen, got %d entries", len(logAfterReopen))
	}
	tasks, err := s.ListTasks()
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if len(tasks) != 1 || tasks[0].Completed || tasks[0].CompletedCount != 0 {
		t.Fatalf("expected reopened task with CompletedCount=0, got %+v", tasks)
	}

	if err := s.DeleteTask(created.ID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	tasks, err = s.ListTasks()
	if err != nil {
		t.Fatalf("ListTasks after delete: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("expected 0 tasks, got %d", len(tasks))
	}
}

func TestRepeatableTaskAndCustomSettings(t *testing.T) {
	s := openTestStore(t)

	cfg := model.DefaultSettings()
	cfg.BaseConstant = 2.0
	cfg.EasyMultiplier = 0.5
	if err := s.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	daily, err := s.CreateTask(model.Task{
		Title:            "20m workout",
		EstimatedMinutes: 20,
		Difficulty:       model.DifficultyEasy,
		Priority:         model.PriorityMedium,
		Repeatable:       true,
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Claim twice: 2.0 * 0.5 * 20m = 20m (1200s) each time, stays open!
	for i := 1; i <= 2; i++ {
		res, err := s.CompleteTask(daily.ID)
		if err != nil {
			t.Fatalf("CompleteTask #%d: %v", i, err)
		}
		if res.Task.Completed {
			t.Fatalf("repeatable task should stay open")
		}
		if res.Task.CompletedCount != i {
			t.Fatalf("CompletedCount = %d, want %d", res.Task.CompletedCount, i)
		}
	}

	bank, err := s.GetBank()
	if err != nil {
		t.Fatalf("GetBank: %v", err)
	}
	if bank.BankedSeconds != 2400 {
		t.Fatalf("BankedSeconds = %d, want 2400", bank.BankedSeconds)
	}

	log, err := s.ListCompletions(10)
	if err != nil {
		t.Fatalf("ListCompletions: %v", err)
	}
	if len(log) != 2 {
		t.Fatalf("expected 2 completion entries, got %d", len(log))
	}

	// Delete one completion entry from the reward log and verify bank + count adjust.
	updatedBank, removedSec, err := s.DeleteCompletion(log[0].ID)
	if err != nil {
		t.Fatalf("DeleteCompletion: %v", err)
	}
	if removedSec != 1200 || updatedBank.BankedSeconds != 1200 || updatedBank.TotalEarnedSeconds != 1200 {
		t.Fatalf("unexpected bank after DeleteCompletion: removed=%d bank=%+v", removedSec, updatedBank)
	}
	log, err = s.ListCompletions(10)
	if err != nil || len(log) != 1 {
		t.Fatalf("expected 1 completion entry left, got len=%d err=%v", len(log), err)
	}
}
