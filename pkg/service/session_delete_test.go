package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 删除必须落到会话真实所在的物理根目录，否则 IDE/CLI 会话会“假删除”后复活。
func TestDeleteSessionsCoversEveryRoot(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	base := t.TempDir()
	appDir := filepath.Join(base, "antigravity")
	ideDir := filepath.Join(base, "antigravity-ide")
	cliDir := filepath.Join(base, "antigravity-cli")
	for _, dir := range []string{appDir, ideDir, cliDir} {
		if err := os.MkdirAll(filepath.Join(dir, "conversations"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	svc.sessionRootsOverride = []sessionRoot{
		{sourceType: model.SessionSourceStandaloneApp, rootDir: appDir},
		{sourceType: model.SessionSourceIDE, rootDir: ideDir},
		{sourceType: model.SessionSourceCLI, rootDir: cliDir},
	}

	appID := "11111111-aaaa-bbbb-cccc-111111111111"
	ideID := "22222222-aaaa-bbbb-cccc-222222222222"

	// App 会话：会话库 + 转录 + brain 目录
	writeFileAt(t, filepath.Join(appDir, "conversations", appID+".db"), "")
	writeTranscript(t, appDir, appID, 1, "")
	// IDE 空壳会话：只有会话库与 brain 目录，没有转录
	writeFileAt(t, filepath.Join(ideDir, "conversations", ideID+".db"), "")
	writeFileAt(t, filepath.Join(ideDir, "brain", ideID, "scratch", "note.txt"), "x")

	deleted, err := svc.DeleteSessions([]string{appID, ideID})
	if err != nil {
		t.Fatalf("DeleteSessions error: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}

	for _, path := range []string{
		filepath.Join(appDir, "conversations", appID+".db"),
		filepath.Join(appDir, "brain", appID),
		filepath.Join(ideDir, "conversations", ideID+".db"),
		filepath.Join(ideDir, "brain", ideID),
	} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("path still exists after delete: %s", path)
		}
	}

	for _, rootDir := range []string{appDir, ideDir, cliDir} {
		marker := filepath.Join(rootDir, ".trash", "deleted_sessions.txt")
		raw, err := os.ReadFile(marker)
		if err != nil {
			t.Fatalf("missing tombstone %s: %v", marker, err)
		}
		if !strings.Contains(string(raw), appID) || !strings.Contains(string(raw), ideID) {
			t.Errorf("tombstone %s missing deleted ids: %q", marker, string(raw))
		}
	}

	// 删除后目录构建不应再返回这两个会话
	for _, item := range svc.buildSessionCatalog() {
		if item.ID == appID || item.ID == ideID {
			t.Fatalf("session %s resurrected after delete", item.ID)
		}
	}
}

func TestDeleteSessionsIgnoresInvalidIDs(t *testing.T) {
	svc, _, cleanup := setupTestStudioService(t)
	defer cleanup()

	deleted, err := svc.DeleteSessions([]string{"", "  ", "../escape", "a/b"})
	if err != nil {
		t.Fatalf("DeleteSessions error: %v", err)
	}
	if deleted != 0 {
		t.Fatalf("deleted = %d, want 0", deleted)
	}
}
