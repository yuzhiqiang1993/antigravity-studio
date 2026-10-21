package host

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestParentSessionResolver_SubagentsMetadata(t *testing.T) {
	tempDir := t.TempDir()
	resolver := NewParentSessionResolver(tempDir)

	parentID := "parent-sess-001"
	childID := "child-sess-sub-002"

	// 构造 .system_generated/subagents/childID.json
	subagentsDir := filepath.Join(tempDir, ".gemini/antigravity/brain", parentID, ".system_generated", "subagents")
	if err := os.MkdirAll(subagentsDir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	subagentJson := filepath.Join(subagentsDir, childID+".json")
	if err := os.WriteFile(subagentJson, []byte(`{"conversationId":"`+childID+`"}`), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	gotParent := resolver.ResolveParentSessionID(childID)
	if gotParent != parentID {
		t.Errorf("channel 1 期望解析出父会话 %s, got: %s", parentID, gotParent)
	}

	// 验证内存缓存命中
	cachedParent := resolver.ResolveParentSessionID(childID)
	if cachedParent != parentID {
		t.Errorf("缓存命中失败, got: %s", cachedParent)
	}
}

func TestParentSessionResolver_MessageMarker(t *testing.T) {
	tempDir := t.TempDir()
	resolver := NewParentSessionResolver(tempDir)

	parentID := "parent-sess-marker-001"
	childID := "child-sess-marker-002"

	// 构造 .system_generated/messages/001.json
	msgDir := filepath.Join(tempDir, ".gemini/antigravity-ide/brain", childID, ".system_generated", "messages")
	if err := os.MkdirAll(msgDir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	msgFile := filepath.Join(msgDir, "001.json")
	msgContent := fmt.Sprintf(`{"messageTitle":"%s","sender":"%s"}`, parentAgentMarker, parentID)
	if err := os.WriteFile(msgFile, []byte(msgContent), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	gotParent := resolver.ResolveParentSessionID(childID)
	if gotParent != parentID {
		t.Errorf("channel 2 期望从消息解析出父会话 %s, got: %s", parentID, gotParent)
	}
}

func TestParentSessionResolver_DatabaseChannel(t *testing.T) {
	tempDir := t.TempDir()
	resolver := NewParentSessionResolver(tempDir)

	parentID := "parent-db-001"
	childID := "child-db-002"

	dbDir := filepath.Join(tempDir, ".gemini", "antigravity")
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	dbPath := filepath.Join(dbDir, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("db open failed: %v", err)
	}
	defer db.Close()

	_, err = db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, parent_conversation_id TEXT);
INSERT INTO conversation_summaries VALUES (?, ?);`, childID, parentID)
	if err != nil {
		t.Fatalf("db init failed: %v", err)
	}

	gotParent := resolver.ResolveParentSessionID(childID)
	if gotParent != parentID {
		t.Errorf("channel 3 期望从数据库解析出父会话 %s, got: %s", parentID, gotParent)
	}
}

func TestParentSessionResolver_NegativeCacheTTL(t *testing.T) {
	tempDir := t.TempDir()
	resolver := NewParentSessionResolver(tempDir)

	childID := "independent-sess-999"

	// 首次查询不存在，写入负缓存
	first := resolver.ResolveParentSessionID(childID)
	if first != "" {
		t.Errorf("期望空, got: %s", first)
	}

	// 人工模拟超期
	resolver.mu.Lock()
	resolver.negativeCacheStamps[childID] = time.Now().UnixMilli() - 15000
	resolver.mu.Unlock()

	// 之后异步写入 subagents 文件
	parentID := "delayed-parent-123"
	subagentsDir := filepath.Join(tempDir, ".gemini/antigravity/brain", parentID, ".system_generated", "subagents")
	_ = os.MkdirAll(subagentsDir, 0755)
	_ = os.WriteFile(filepath.Join(subagentsDir, childID+".json"), []byte(`{}`), 0644)

	// 超期后重新查盘，成功恢复
	recovered := resolver.ResolveParentSessionID(childID)
	if recovered != parentID {
		t.Errorf("负缓存过期后重新查盘失败, 期望 %s, got: %s", parentID, recovered)
	}
}
