package store_test

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestActivityStoreAddsSessionIndexesWithInvalidMetadata(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	first, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.DB().Exec(`
		DROP INDEX index_activity_logs_parent_session;
		DROP INDEX index_activity_logs_subagent_session;
		INSERT INTO activity_logs (id, timestamp, method, path, status_code, duration_ms, extra_metadata_json)
		VALUES ('legacy-invalid-metadata', 1, 'POST', '/v1/messages', 200, 1000, 'not-json');
	`); err != nil {
		_ = first.Close()
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("adding session indexes rejected legacy metadata: %v", err)
	}
	defer reopened.Close()
	logs, err := reopened.ListRecent(1)
	if err != nil || len(logs) != 1 || logs[0].ID != "legacy-invalid-metadata" || logs[0].ExtraMetadataJSON == nil || *logs[0].ExtraMetadataJSON != "not-json" {
		t.Fatalf("legacy record changed: logs=%+v err=%v", logs, err)
	}
}

func TestActivityStoreRequiredColumnsOnlyDefaultOnMigration(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	fresh, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()

	var withoutDefault int
	if err := fresh.DB().QueryRow(`SELECT count(*) FROM pragma_table_info('activity_logs')
		WHERE name IN ('timestamp', 'method', 'path', 'status_code', 'duration_ms') AND dflt_value IS NULL`).Scan(&withoutDefault); err != nil || withoutDefault != 5 {
		t.Fatalf("fresh activity table must not default required fields: count=%d err=%v", withoutDefault, err)
	}
	if _, err := fresh.DB().Exec(`
		DROP TABLE activity_payloads;
		DROP TABLE activity_logs;
		CREATE TABLE activity_logs (id TEXT NOT NULL PRIMARY KEY);
		INSERT INTO activity_logs(id) VALUES ('legacy');
	`); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Close(); err != nil {
		t.Fatal(err)
	}

	migrated, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	logs, err := migrated.ListRecent(1)
	if err != nil || len(logs) != 1 || logs[0].ID != "legacy" || logs[0].Timestamp != 0 ||
		logs[0].Method != "" || logs[0].Path != "" || logs[0].StatusCode != 0 || logs[0].DurationMs != 0 {
		t.Fatalf("migration must preserve the existing row and backfill required fields: logs=%+v err=%v", logs, err)
	}
}

// 历史库（CMP Room v8）没有 first_text_ms：打开时必须幂等补列，且不丢失已有行。
func TestActivityStoreMigratesFirstTextColumn(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())

	first, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	// 模拟缺失 first_text_ms 和 is_subagent 的旧版数据库。
	if _, err := first.DB().Exec(`DROP INDEX index_activity_logs_subagent_session`); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"first_text_ms", "is_subagent"} {
		if _, err := first.DB().Exec(`ALTER TABLE activity_logs DROP COLUMN ` + col); err != nil {
			t.Fatalf("simulate legacy schema drop %s: %v", col, err)
		}
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close legacy store: %v", err)
	}

	reopened, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}

	firstToken, firstText := int64(120), int64(480)
	state := "title_generation"
	reopened.Enqueue(&model.ActivityLog{
		ID:               "compressed-title",
		Timestamp:        time.Now().Add(-time.Minute).UnixMilli(),
		Method:           "POST",
		Path:             "/v1internal:streamGenerateContent",
		StatusCode:       200,
		DurationMs:       1200,
		FirstTokenMs:     &firstToken,
		FirstTextMs:      &firstText,
		CompressionState: &state,
		RetryCount:       2,
		IsSubagent:       true,
	}, nil)
	if err := reopened.Close(); err != nil {
		t.Fatalf("flush store: %v", err)
	}

	reader, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatalf("reopen store for read: %v", err)
	}
	defer reader.Close()

	page, err := reader.QueryLogsMulti(1, 20, "", "", 0, nil)
	if err != nil {
		t.Fatalf("query logs: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("rows = %d, want 1", len(page.Items))
	}
	item := page.Items[0]
	if item.FirstTextMs == nil || *item.FirstTextMs != firstText {
		t.Fatalf("first_text_ms = %v, want %d", item.FirstTextMs, firstText)
	}
	if item.CompressionState == nil || *item.CompressionState != state {
		t.Fatalf("compression_state = %v, want %s", item.CompressionState, state)
	}
	if item.RetryCount != 2 {
		t.Fatalf("retry_count = %d, want 2", item.RetryCount)
	}
	if !item.IsSubagent {
		t.Fatalf("is_subagent = %v, want true", item.IsSubagent)
	}
}
