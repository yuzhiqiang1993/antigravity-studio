package service

import "testing"

func TestUpdateSessionAutoRefresh(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	if err := svc.UpdateSessionAutoRefresh(30); err != nil {
		t.Fatalf("UpdateSessionAutoRefresh(30) failed: %v", err)
	}
	if got := svc.GetConfig().SessionAutoRefreshSeconds; got != 30 {
		t.Fatalf("SessionAutoRefreshSeconds = %d, want 30", got)
	}

	if err := svc.UpdateSessionAutoRefresh(-1); err == nil {
		t.Fatal("UpdateSessionAutoRefresh(-1) should fail")
	}
	if got := svc.GetConfig().SessionAutoRefreshSeconds; got != 30 {
		t.Fatalf("rejected update changed config to %d, want 30", got)
	}
}
