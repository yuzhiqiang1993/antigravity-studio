package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// 列顺序同时对应完整日志的 Scan 目标和批量 INSERT 参数。
var activityLogColumnDefs = []struct {
	name string
	decl string
}{
	{"id", "TEXT NOT NULL PRIMARY KEY"},
	{"timestamp", "INTEGER NOT NULL"},
	{"method", "TEXT NOT NULL"},
	{"path", "TEXT NOT NULL"},
	{"status_code", "INTEGER NOT NULL"},
	{"duration_ms", "INTEGER NOT NULL"},
	{"first_token_ms", "INTEGER"},
	{"first_text_ms", "INTEGER"},
	{"last_token_ms", "INTEGER"},
	{"generation_duration_ms", "INTEGER"},
	{"tokens_per_second", "REAL"},
	{"time_per_output_token_ms", "REAL"},
	{"performance_output_tokens", "INTEGER"},
	{"first_chunk_performance_tokens", "INTEGER"},
	{"speed_metrics_version", "INTEGER"},
	{"speed_unmeasurable_reason", "TEXT"},
	{"max_chunk_gap_ms", "INTEGER"},
	{"stall_count", "INTEGER NOT NULL DEFAULT 0"},
	{"stall_duration_ms", "INTEGER"},
	{"input_tokens", "INTEGER"},
	{"output_tokens", "INTEGER"},
	{"cache_read_tokens", "INTEGER"},
	{"cache_write_tokens", "INTEGER"},
	{"reasoning_tokens", "INTEGER"},
	{"unattributed_tokens", "INTEGER"},
	{"total_tokens", "INTEGER"},
	{"model_id", "TEXT"},
	{"provider_name", "TEXT"},
	{"client_source", "TEXT"},
	{"is_official_passthrough", "INTEGER NOT NULL DEFAULT 0"},
	{"retry_count", "INTEGER NOT NULL DEFAULT 0"},
	{"session_id", "TEXT"},
	{"host_account_email", "TEXT"},
	{"routed_account_id", "TEXT"},
	{"routed_account_email", "TEXT"},
	{"is_relayed", "INTEGER NOT NULL DEFAULT 0"},
	{"error_message", "TEXT"},
	{"error_source", "TEXT"},
	{"has_payload", "INTEGER NOT NULL DEFAULT 0"},
	{"compression_state", "TEXT"},
	{"checkpoint_index", "INTEGER"},
	{"tool_call_name", "TEXT"},
	{"model_identity_json", "TEXT"},
	{"extra_metadata_json", "TEXT"},
	{"routing_strategy", "TEXT"},
	{"is_subagent", "INTEGER NOT NULL DEFAULT 0"},
}

var fullActivityLogColumns, createTablesSQL = buildActivityLogSchema()

var insertActivityLogSQL = `INSERT OR REPLACE INTO activity_logs (` + fullActivityLogColumns +
	`) VALUES (` + strings.Repeat("?, ", len(activityLogColumnDefs)-1) + `?)`

func buildActivityLogSchema() (columns, createTables string) {
	names := make([]string, 0, len(activityLogColumnDefs))
	declarations := make([]string, 0, len(activityLogColumnDefs))
	for _, col := range activityLogColumnDefs {
		names = append(names, col.name)
		declarations = append(declarations, col.name+" "+col.decl)
	}
	return strings.Join(names, ", "), `CREATE TABLE IF NOT EXISTS activity_logs (` +
		strings.Join(declarations, ", ") + `);` + createPayloadTableSQL
}

const createPayloadTableSQL = `
	CREATE TABLE IF NOT EXISTS activity_payloads (
		log_id TEXT NOT NULL PRIMARY KEY,
		request_headers_json TEXT,
		request_body TEXT,
		response_headers_json TEXT,
		response_body TEXT,
		FOREIGN KEY(log_id) REFERENCES activity_logs(id) ON DELETE CASCADE
	);`

// 父会话索引跳过历史损坏 JSON；查询须包含 json_valid 才能使用这个部分索引。
const createIndexesSQL = `
	DROP INDEX IF EXISTS index_activity_logs_duration_ms;
	DROP INDEX IF EXISTS index_activity_logs_first_token_ms;
	DROP INDEX IF EXISTS index_activity_logs_model_id;
	CREATE INDEX IF NOT EXISTS index_activity_logs_timestamp ON activity_logs (timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_status_code ON activity_logs (status_code);
	CREATE INDEX IF NOT EXISTS index_activity_logs_compression_state ON activity_logs (compression_state);
	CREATE INDEX IF NOT EXISTS index_activity_logs_ts_client ON activity_logs (timestamp DESC, client_source);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_ts ON activity_logs (model_id, timestamp DESC);
	CREATE INDEX IF NOT EXISTS index_activity_logs_session_ts ON activity_logs (session_id, timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_parent_session ON activity_logs (json_extract(extra_metadata_json, '$.parent_session_id')) WHERE json_valid(extra_metadata_json);
	CREATE INDEX IF NOT EXISTS index_activity_logs_subagent_session ON activity_logs (session_id COLLATE NOCASE) WHERE is_subagent = 1;
	CREATE INDEX IF NOT EXISTS index_activity_logs_official_acc_ts ON activity_logs (routed_account_id, timestamp) WHERE is_official_passthrough = 1;
	CREATE INDEX IF NOT EXISTS index_activity_logs_official_completed ON activity_logs (` + officialCompletedMS + `) WHERE is_official_passthrough = 1;`

func (s *ActivityStore) initTables() error {
	wdb := s.writerHandle()
	// 显式确保连接外键使能
	if _, err := wdb.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		return fmt.Errorf("failed to enable foreign_keys: %w", err)
	}

	if _, err := wdb.Exec(createTablesSQL); err != nil {
		return err
	}

	// 历史库可能由旧版本创建，缺失 is_subagent、first_text_ms 等后续演进列；
	// 在创建索引前统一扫描并幂等补齐所有缺失列。
	if err := s.ensureActivityLogColumns(); err != nil {
		return fmt.Errorf("failed to migrate activity_logs columns: %w", err)
	}

	if _, err := wdb.Exec(createIndexesSQL); err != nil {
		return err
	}

	var userVer int
	if err := wdb.QueryRow(`PRAGMA user_version`).Scan(&userVer); err == nil && userVer < 11 {
		_, _ = wdb.Exec(`PRAGMA user_version = 11;`)
	}

	return nil
}

// ensureActivityLogColumns 为历史库一次性检查并补齐所有缺失列。
func (s *ActivityStore) ensureActivityLogColumns() error {
	wdb := s.writerHandle()
	rows, err := wdb.Query(`PRAGMA table_info(activity_logs)`)
	if err != nil {
		return err
	}

	existing := make(map[string]bool, len(activityLogColumnDefs))
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue sql.NullString
			primaryKey   int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, col := range activityLogColumnDefs {
		if col.name == "id" || existing[col.name] {
			continue
		}
		decl := col.decl + activityLogMigrationDefault(col.name)
		if _, err := wdb.Exec(`ALTER TABLE activity_logs ADD COLUMN ` + col.name + ` ` + decl); err != nil {
			return fmt.Errorf("add column %s: %w", col.name, err)
		}
	}
	return nil
}

// 补齐历史缺列时需要回填既有行；新库仍要求调用方显式提供这些值。
func activityLogMigrationDefault(column string) string {
	switch column {
	case "timestamp", "status_code", "duration_ms":
		return " DEFAULT 0"
	case "method", "path":
		return " DEFAULT ''"
	default:
		return ""
	}
}
