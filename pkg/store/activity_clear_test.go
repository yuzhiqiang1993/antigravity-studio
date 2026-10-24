package store

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 清空日志必须落地为真实磁盘回收：否则前端显示的库体积不会下降，
// 用户会怀疑数据没有被删除。
func TestClearLogsReclaimsDatabaseSize(t *testing.T) {
	paths := NewAppDataPaths(t.TempDir())
	store, err := NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer store.Close()

	payload := make([]byte, 64*1024)
	for i := range payload {
		payload[i] = 'a'
	}
	body := string(payload)
	store.Enqueue(&model.ActivityLog{
		ID:        "log-1",
		Timestamp: time.Now().UnixMilli(),
		Method:    "POST",
		Path:      "/v1/chat/completions",
	}, &model.ActivityPayload{RequestBody: &body})

	// 等待批量写入落地：WAL 出现记录即代表 payload 已入库。
	deadline := time.Now().Add(5 * time.Second)
	var before int64
	for {
		if size, err := store.DatabaseSizeBytes(); err == nil {
			before = size
		}
		if before > int64(len(payload)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("log payload never landed, size=%d", before)
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := store.ClearLogs(); err != nil {
		t.Fatalf("clear logs: %v", err)
	}
	after, err := store.DatabaseSizeBytes()
	if err != nil {
		t.Fatalf("database size after clear: %v", err)
	}
	if after >= before-int64(len(payload)/2) {
		t.Fatalf("database size after clear = %d, before = %d: disk space was not reclaimed", after, before)
	}
}
