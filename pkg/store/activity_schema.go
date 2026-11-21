package store

import "fmt"

var activityLogColumnDefs = []struct {
	name string
	decl string
}{
	{"timestamp", "INTEGER NOT NULL DEFAULT 0"},
	{"method", "TEXT NOT NULL DEFAULT ''"},
	{"path", "TEXT NOT NULL DEFAULT ''"},
	{"status_code", "INTEGER NOT NULL DEFAULT 0"},
	{"duration_ms", "INTEGER NOT NULL DEFAULT 0"},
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

const createTablesSQL = `
	CREATE TABLE IF NOT EXISTS activity_logs (
		id TEXT NOT NULL PRIMARY KEY,
		timestamp INTEGER NOT NULL,
		method TEXT NOT NULL,
		path TEXT NOT NULL,
		status_code INTEGER NOT NULL,
		duration_ms INTEGER NOT NULL,
		first_token_ms INTEGER,
		first_text_ms INTEGER,
		last_token_ms INTEGER,
		generation_duration_ms INTEGER,
		tokens_per_second REAL,
		time_per_output_token_ms REAL,
		performance_output_tokens INTEGER,
		first_chunk_performance_tokens INTEGER,
		speed_metrics_version INTEGER,
		speed_unmeasurable_reason TEXT,
		max_chunk_gap_ms INTEGER,
		stall_count INTEGER NOT NULL DEFAULT 0,
		stall_duration_ms INTEGER,
		input_tokens INTEGER,
		output_tokens INTEGER,
		cache_read_tokens INTEGER,
		cache_write_tokens INTEGER,
		reasoning_tokens INTEGER,
		unattributed_tokens INTEGER,
		total_tokens INTEGER,
		model_id TEXT,
		provider_name TEXT,
		client_source TEXT,
		is_official_passthrough INTEGER NOT NULL DEFAULT 0,
		retry_count INTEGER NOT NULL DEFAULT 0,
		session_id TEXT,
		host_account_email TEXT,
		routed_account_id TEXT,
		routed_account_email TEXT,
		is_relayed INTEGER NOT NULL DEFAULT 0,
		error_message TEXT,
		error_source TEXT,
		has_payload INTEGER NOT NULL DEFAULT 0,
		compression_state TEXT,
		checkpoint_index INTEGER,
		tool_call_name TEXT,
		model_identity_json TEXT,
		extra_metadata_json TEXT,
		routing_strategy TEXT,
		is_subagent INTEGER NOT NULL DEFAULT 0
	);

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
	CREATE INDEX IF NOT EXISTS index_activity_logs_timestamp ON activity_logs (timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_status_code ON activity_logs (status_code);
	CREATE INDEX IF NOT EXISTS index_activity_logs_duration_ms ON activity_logs (duration_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_first_token_ms ON activity_logs (first_token_ms);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_id ON activity_logs (model_id);
	CREATE INDEX IF NOT EXISTS index_activity_logs_compression_state ON activity_logs (compression_state);
	CREATE INDEX IF NOT EXISTS index_activity_logs_ts_client ON activity_logs (timestamp DESC, client_source);
	CREATE INDEX IF NOT EXISTS index_activity_logs_model_ts ON activity_logs (model_id, timestamp DESC);
	CREATE INDEX IF NOT EXISTS index_activity_logs_session_ts ON activity_logs (session_id, timestamp);
	CREATE INDEX IF NOT EXISTS index_activity_logs_parent_session ON activity_logs (json_extract(extra_metadata_json, '$.parent_session_id')) WHERE json_valid(extra_metadata_json);
	CREATE INDEX IF NOT EXISTS index_activity_logs_subagent_session ON activity_logs (session_id COLLATE NOCASE) WHERE is_subagent = 1;`

func (s *ActivityStore) initTables() error {
	// 显式确保连接外键使能
	if _, err := s.db.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		return fmt.Errorf("failed to enable foreign_keys: %w", err)
	}

	if _, err := s.db.Exec(createTablesSQL); err != nil {
		return err
	}

	// 历史库可能由旧版本创建，缺失 is_subagent、first_text_ms 等后续演进列；
	// 在创建索引前统一扫描并幂等补齐所有缺失列。
	if err := s.ensureActivityLogColumns(); err != nil {
		return fmt.Errorf("failed to migrate activity_logs columns: %w", err)
	}

	if _, err := s.db.Exec(createIndexesSQL); err != nil {
		return err
	}

	var userVer int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&userVer); err == nil && userVer < 10 {
		_, _ = s.db.Exec(`PRAGMA user_version = 10;`)
	}

	return nil
}

// ensureActivityLogColumns 为历史库一次性检查并补齐所有缺失列。
func (s *ActivityStore) ensureActivityLogColumns() error {
	rows, err := s.db.Query(`PRAGMA table_info(activity_logs)`)
	if err != nil {
		return err
	}

	existing := make(map[string]bool, len(activityLogColumnDefs)+1)
	for rows.Next() {
		var (
			cid          int
			name         string
			columnType   string
			notNull      int
			defaultValue any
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
		if existing[col.name] {
			continue
		}
		if _, err := s.db.Exec(`ALTER TABLE activity_logs ADD COLUMN ` + col.name + ` ` + col.decl); err != nil {
			return fmt.Errorf("add column %s: %w", col.name, err)
		}
	}
	return nil
}
