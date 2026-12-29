package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

const (
	hudCompletedSuccessWhereSQL  = activitySuccessSQL
	hudNonAuxCompressionWhereSQL = "lower(coalesce(compression_state, '')) NOT IN (" + activityAuxiliaryCompressionStatesSQL + ")"
	hudExcludeStudioAuxWhereSQL  = "NOT " + activityStudioAuxiliarySQL
)

// LocalStepActivityRow 表示用于本地步骤候选识别的轻量活动日志投影行。
type LocalStepActivityRow struct {
	SessionID             string
	StatusCode            int
	Timestamp             int64
	DurationMs            int64
	ModelID               string
	RoutedAccountID       string
	RoutedAccountEmail    string
	HostAccountEmail      string
	RoutingStrategy       string
	IsRelayed             bool
	ProviderName          string
	IsOfficialPassthrough bool
	ClientSource          string
	IsSubagent            bool
	ToolCallName          string
	ContextTokens         int64
	OutputTokens          int64
	ModelIdentityJSON     string
	ExtraMetadataJSON     string
}

// SubagentActivityRow 表示子代理追踪所需的活动日志投影行。
type SubagentActivityRow struct {
	SessionID               string
	StatusCode              int
	Timestamp               int64
	DurationMs              int64
	TokensPerSecond         *float64
	SpeedMetricsVersion     int
	SpeedUnmeasurableReason string
	FirstChunkTokens        int
	ToolCallName            string
	InputTokens             int
	OutputTokens            int
	CacheReadTokens         int
	CacheWriteTokens        int
	ReasoningTokens         int
	ModelID                 string
	IsOfficialPassthrough   bool
	RoutedAccountID         string
	RoutedAccountEmail      string
	HostAccountEmail        string
	ProviderName            string
	RoutingStrategy         string
	IsRelayed               bool
	ModelIdentityJSON       string
	ErrorSource             string
	ErrorMessage            string
	ExtraMetadataJSON       string
}

// ConversationHUDActivityRow 表示单会话 HUD 汇总所需的成功活动日志行。
type ConversationHUDActivityRow struct {
	SessionID               string
	IsSubagent              bool
	CompressionState        string
	ModelID                 string
	IsOfficialPassthrough   bool
	ModelIdentityJSON       string
	ExtraMetadataJSON       string
	InputTokens             int
	OutputTokens            int
	CacheReadTokens         int
	CacheWriteTokens        int
	ReasoningTokens         int
	DurationMs              *int64
	FirstTokenMs            *int64
	GenerationDurationMs    *int64
	TokensPerSecond         *float64
	SpeedMetricsVersion     int
	SpeedUnmeasurableReason string
	FirstChunkTokens        int
	ToolCallName            string
}

const localStepCandidateSelectSQL = `
		SELECT coalesce(session_id, ''), status_code, timestamp, duration_ms,
		       coalesce(model_id, ''), coalesce(routed_account_id, ''), coalesce(routed_account_email, ''),
		       coalesce(host_account_email, ''), coalesce(routing_strategy, ''), is_relayed,
		       coalesce(provider_name, ''), is_official_passthrough, coalesce(client_source, ''),
		       is_subagent, coalesce(tool_call_name, ''),
		       coalesce(input_tokens, 0) + coalesce(cache_read_tokens, 0) + coalesce(cache_write_tokens, 0),
		       coalesce(output_tokens, 0), coalesce(model_identity_json, ''), coalesce(extra_metadata_json, '')`

func scanLocalStepActivityRow(scanner *sql.Rows) (LocalStepActivityRow, error) {
	var r LocalStepActivityRow
	err := scanner.Scan(
		&r.SessionID, &r.StatusCode, &r.Timestamp, &r.DurationMs,
		&r.ModelID, &r.RoutedAccountID, &r.RoutedAccountEmail,
		&r.HostAccountEmail, &r.RoutingStrategy, &r.IsRelayed,
		&r.ProviderName, &r.IsOfficialPassthrough, &r.ClientSource,
		&r.IsSubagent, &r.ToolCallName,
		&r.ContextTokens, &r.OutputTokens, &r.ModelIdentityJSON, &r.ExtraMetadataJSON,
	)
	return r, err
}

// ListRecentLocalStepCandidates 查询最近时间窗内非辅助任务的会话活动记录，供本地活步骤追踪匹配。
func (s *ActivityStore) ListRecentLocalStepCandidates(ctx context.Context, cutoffMs int64, limit int) ([]LocalStepActivityRow, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = 64
	}
	rows, err := s.db.QueryContext(ctx, localStepCandidateSelectSQL+` FROM activity_logs
		WHERE timestamp >= ?
		  AND coalesce(session_id, '') != ''
		  AND `+hudNonAuxCompressionWhereSQL+`
		ORDER BY timestamp DESC, rowid DESC
		LIMIT ?
	`, cutoffMs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LocalStepActivityRow
	for rows.Next() {
		r, err := scanLocalStepActivityRow(rows)
		if err != nil {
			continue
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// ListLatestLocalStepCandidatesBySessions 按会话 ID 集合反查各自最新一条非辅助网关记录（命中 session_id+timestamp 复合索引），
// 供超过 15 分钟的长时后台任务持续恢复代理路由与账号归因。
func (s *ActivityStore) ListLatestLocalStepCandidatesBySessions(ctx context.Context, sessionIDs []string) ([]LocalStepActivityRow, error) {
	if s == nil || s.db == nil || len(sessionIDs) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(sessionIDs))
	ids := make([]string, 0, len(sessionIDs))
	for _, sid := range sessionIDs {
		if sid != "" && !seen[sid] {
			seen[sid] = true
			ids = append(ids, sid)
		}
	}
	out := make([]LocalStepActivityRow, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	data, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// 按请求的会话 ID 顺序，用会话与时间索引定位各自唯一的最新行。
	rows, err := s.db.QueryContext(ctx, localStepCandidateSelectSQL+`
		FROM json_each(?) AS requested CROSS JOIN activity_logs
		WHERE activity_logs.rowid = (
			SELECT latest.rowid FROM activity_logs AS latest
			WHERE latest.session_id = requested.value AND `+hudNonAuxCompressionWhereSQL+`
			ORDER BY latest.timestamp DESC, latest.rowid DESC LIMIT 1
		)
		ORDER BY requested.key`, string(data))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		row, err := scanLocalStepActivityRow(rows)
		if err != nil {
			return out, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListSubagentActivities 查询指定父会话关联的子代理非辅助活动日志（按时间升序）。
func (s *ActivityStore) ListSubagentActivities(ctx context.Context, parentConvID, _ string) ([]SubagentActivityRow, error) {
	if s == nil || s.db == nil || parentConvID == "" {
		return nil, nil
	}
	rangeStart := parentConvID + "::"
	rangeEnd := parentConvID + ":;"
	// 用 CTE + UNION 拆分两个不同部分索引分支，避免 OR + COLLATE NOCASE 范围触发整表扫描。
	rows, err := s.db.QueryContext(ctx, `
		WITH matched AS (
			SELECT rowid FROM activity_logs
			WHERE json_valid(extra_metadata_json)
			  AND json_extract(extra_metadata_json, '$.parent_session_id') = ?
			UNION
			SELECT rowid FROM activity_logs
			WHERE is_subagent = 1
			  AND session_id >= ? COLLATE NOCASE
			  AND session_id < ? COLLATE NOCASE
		)
		SELECT coalesce(session_id, ''), status_code, timestamp, duration_ms,
		       tokens_per_second, coalesce(speed_metrics_version, 0), coalesce(speed_unmeasurable_reason, ''),
		       coalesce(first_chunk_performance_tokens, 0), coalesce(tool_call_name, ''),
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0), coalesce(reasoning_tokens, 0),
		       coalesce(model_id, ''), is_official_passthrough,
		       coalesce(routed_account_id, ''), coalesce(routed_account_email, ''), coalesce(host_account_email, ''),
		       coalesce(provider_name, ''), coalesce(routing_strategy, ''), is_relayed,
		       coalesce(model_identity_json, ''),
		       coalesce(error_source, ''), coalesce(error_message, ''), coalesce(extra_metadata_json, '')
		FROM matched
		JOIN activity_logs ON activity_logs.rowid = matched.rowid
		WHERE `+hudNonAuxCompressionWhereSQL+`
		ORDER BY activity_logs.timestamp ASC, activity_logs.rowid ASC
	`, parentConvID, rangeStart, rangeEnd)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SubagentActivityRow
	for rows.Next() {
		var r SubagentActivityRow
		var tps sql.NullFloat64
		if err := rows.Scan(
			&r.SessionID, &r.StatusCode, &r.Timestamp, &r.DurationMs,
			&tps, &r.SpeedMetricsVersion, &r.SpeedUnmeasurableReason,
			&r.FirstChunkTokens, &r.ToolCallName,
			&r.InputTokens, &r.OutputTokens, &r.CacheReadTokens,
			&r.CacheWriteTokens, &r.ReasoningTokens, &r.ModelID,
			&r.IsOfficialPassthrough,
			&r.RoutedAccountID, &r.RoutedAccountEmail, &r.HostAccountEmail,
			&r.ProviderName, &r.RoutingStrategy, &r.IsRelayed,
			&r.ModelIdentityJSON,
			&r.ErrorSource, &r.ErrorMessage, &r.ExtraMetadataJSON,
		); err != nil {
			continue
		}
		if tps.Valid {
			v := tps.Float64
			r.TokensPerSecond = &v
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// CountHUDCompletedSteps 统计指定主会话已完成且非 Studio 辅助任务的成功请求步数。
func (s *ActivityStore) CountHUDCompletedSteps(ctx context.Context, convID string) (int, error) {
	if s == nil || s.db == nil || convID == "" {
		return 0, nil
	}
	var count int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM activity_logs
		WHERE `+hudCompletedSuccessWhereSQL+`
		  AND session_id = ?
		  AND `+hudExcludeStudioAuxWhereSQL+`
	`, convID).Scan(&count)
	return count, err
}

// ListConversationHUDActivityRows 查询会话（含其子代理）所有已完成成功请求的指标明细行。
func (s *ActivityStore) ListConversationHUDActivityRows(ctx context.Context, convID string) ([]ConversationHUDActivityRow, error) {
	if s == nil || s.db == nil || convID == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT coalesce(session_id, ''), coalesce(is_subagent, 0), coalesce(compression_state, ''),
		       coalesce(model_id, ''), is_official_passthrough, coalesce(model_identity_json, ''), coalesce(extra_metadata_json, ''),
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cache_read_tokens, 0), coalesce(cache_write_tokens, 0), coalesce(reasoning_tokens, 0),
		       duration_ms, first_token_ms, generation_duration_ms, tokens_per_second,
		       coalesce(speed_metrics_version, 0), coalesce(speed_unmeasurable_reason, ''),
		       coalesce(first_chunk_performance_tokens, 0), coalesce(tool_call_name, '')
		FROM activity_logs
		WHERE `+hudCompletedSuccessWhereSQL+`
		  AND `+hudExcludeStudioAuxWhereSQL+`
		  AND (session_id = ? OR (json_valid(extra_metadata_json) AND json_extract(extra_metadata_json, '$.parent_session_id') = ?))
	`, convID, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ConversationHUDActivityRow
	for rows.Next() {
		var r ConversationHUDActivityRow
		var isSubInt int
		var durMs, ftMs, genMs sql.NullInt64
		var tps sql.NullFloat64
		if err := rows.Scan(
			&r.SessionID, &isSubInt, &r.CompressionState,
			&r.ModelID, &r.IsOfficialPassthrough, &r.ModelIdentityJSON, &r.ExtraMetadataJSON,
			&r.InputTokens, &r.OutputTokens,
			&r.CacheReadTokens, &r.CacheWriteTokens, &r.ReasoningTokens,
			&durMs, &ftMs, &genMs, &tps,
			&r.SpeedMetricsVersion, &r.SpeedUnmeasurableReason,
			&r.FirstChunkTokens, &r.ToolCallName,
		); err != nil {
			continue
		}
		if durMs.Valid {
			v := durMs.Int64
			r.DurationMs = &v
		}
		if ftMs.Valid {
			v := ftMs.Int64
			r.FirstTokenMs = &v
		}
		if genMs.Valid {
			v := genMs.Int64
			r.GenerationDurationMs = &v
		}
		if tps.Valid {
			v := tps.Float64
			r.TokensPerSecond = &v
		}
		r.IsSubagent = isSubInt != 0
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	return out, nil
}
