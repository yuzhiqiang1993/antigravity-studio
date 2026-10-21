package service

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestStudioService_SaveConfigPrunesWithCurrentRetention(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	cfg := svc.GetConfig()
	cfg.ActivityRetentionDays = 30
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig initial retention: %v", err)
	}

	oldLog := &model.ActivityLog{
		ID:         "retention-old",
		Timestamp:  time.Now().Add(-10 * 24 * time.Hour).UnixMilli(),
		Method:     "POST",
		Path:       "/retention-old",
		StatusCode: 200,
	}
	recentLog := &model.ActivityLog{
		ID:         "retention-recent",
		Timestamp:  time.Now().UnixMilli(),
		Method:     "POST",
		Path:       "/retention-recent",
		StatusCode: 200,
	}
	svc.activityStore.Enqueue(oldLog, nil)
	svc.activityStore.Enqueue(recentLog, nil)
	time.Sleep(700 * time.Millisecond)

	cfg.ActivityRetentionDays = 7
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig updated retention: %v", err)
	}
	if got := svc.activityRetentionDays(); got != 7 {
		t.Fatalf("activityRetentionDays = %d, want 7", got)
	}

	recent, err := svc.activityStore.ListRecent(10)
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(recent) != 1 || recent[0].ID != recentLog.ID {
		t.Fatalf("pruned logs = %+v, want only %s", recent, recentLog.ID)
	}
}

func TestStudioService_SaveConfigUpdatesInMemoryConfig(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	cfg := svc.GetConfig()
	cfg.AITitleModel = "gemini-retention-test"
	if err := svc.SaveConfig(cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if got := svc.GetConfig().AITitleModel; got != cfg.AITitleModel {
		t.Fatalf("AITitleModel = %q, want %q", got, cfg.AITitleModel)
	}
}
