package session

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestLatestUsageAndCumulativeStatsShareOnlyCompleteResults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		PRAGMA journal_mode=WAL;
		CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);
		INSERT INTO gen_metadata VALUES (1, ?), (2, ?), (3, ?)`,
		encodeTestGenMetadataBlob("first", 100, 50),
		encodeTestGenMetadataBlob("second", 200, 20),
		encodeTestGenMetadataBlob("third", 0, 0)); err != nil {
		t.Fatal(err)
	}
	r := NewReader()
	check := func(context, total int64, model string) {
		t.Helper()
		if tokens, id := r.ReadSessionDBLatestUsage(path, true, true); tokens != context || id != model {
			t.Fatalf("latest = %d, %q, want %d, %q", tokens, id, context, model)
		}
		want := SessionDBTokenStats{TotalTokens: total, ContextTokens: context, LastModelID: model}
		if got := r.ReadSessionDBTokenStats(path); got != want {
			t.Fatalf("stats = %+v, want %+v", got, want)
		}
	}
	check(220, 370, "third")
	if _, err := db.Exec("UPDATE gen_metadata SET data=? WHERE idx=3", encodeTestGenMetadataBlob("updated", 32, 1)); err != nil {
		t.Fatal(err)
	}
	check(33, 403, "updated")
	if _, err := db.Exec("DELETE FROM gen_metadata WHERE idx > 1"); err != nil {
		t.Fatal(err)
	}
	check(150, 150, "first")
}

func TestLiveStepSkipsFinishedToolPayloadButKeepsTurnTime(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "steps.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// 模拟一条已结束的工具记录，读取其大字段会产生 SQL 错误。
	if _, err := db.Exec(`
		CREATE TABLE records (idx INTEGER PRIMARY KEY, step_type INTEGER, status INTEGER, data BLOB);
		CREATE VIEW steps AS SELECT idx, step_type, status,
			CASE WHEN idx = 3 THEN abs(-9223372036854775808) ELSE data END AS metadata
			FROM records`); err != nil {
		t.Fatal(err)
	}
	const start = 1700000000000
	boundary := encodeTestProtoBytes(nil, 1, encodeTestProtoTimestamp(start))
	if _, err := db.Exec("INSERT INTO records VALUES (1, 15, 3, ?), (2, 132, 2, NULL), (3, 132, 3, NULL)", boundary); err != nil {
		t.Fatal(err)
	}
	got := querySessionDBLiveStep(db, start+1000)
	if got == nil || got.StepIndex != 2 || got.TurnStartedAtMs != start {
		t.Fatalf("lost active tool or turn time: %+v", got)
	}
}
