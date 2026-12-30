package store

import (
	"context"
	"database/sql"
	"strings"
)

// OfficialWindowLogRow 套餐窗口额度结算所需的最小只读官方调用日志投影。
type OfficialWindowLogRow struct {
	ID                string
	Timestamp         int64
	DurationMs        int64
	ModelID           string
	ModelIdentityJSON string
	ExtraMetadataJSON string
	IsGeneration      bool
	InputTokens       int64
	OutputTokens      int64
	CacheReadTokens   int64
	CacheWriteTokens  int64
	ReasoningTokens   int64
	TotalTokens       int64
}

// CompletedAtMS 返回该请求的完成时刻（Unix 毫秒），避免长流式请求按开始时间被窗口游标漏计。
func (r OfficialWindowLogRow) CompletedAtMS() int64 {
	if r.DurationMs > 0 {
		return r.Timestamp + r.DurationMs
	}
	return r.Timestamp
}

// Flush 等待当前已入队的活动日志全部落盘，供配额台账结算前对齐 SQLite 可见性。
// 当队列暂时满载时在 ctx 允许范围内阻塞投递 flush 栅栏，避免静默跳过导致台账漏计。
func (s *ActivityStore) Flush(ctx context.Context) {
	if s == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan struct{})
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return
	}
	select {
	case s.queue <- logItem{flushDone: done}:
		s.mu.RUnlock()
	case <-ctx.Done():
		s.mu.RUnlock()
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

const officialCompletedMS = `timestamp + max(duration_ms, 0)`

const officialWindowLogsSelectPrefix = `
	SELECT
		id,
		timestamp,
		duration_ms,
		coalesce(model_id, ''),
		coalesce(model_identity_json, ''),
		coalesce(extra_metadata_json, ''),
		` + activityGenerationPathSQL + `,
		coalesce(input_tokens, 0),
		coalesce(output_tokens, 0),
		coalesce(cache_read_tokens, 0),
		coalesce(cache_write_tokens, 0),
		coalesce(reasoning_tokens, 0),
		coalesce(total_tokens, 0)
	FROM activity_logs
	WHERE is_official_passthrough = 1
	  AND status_code >= 200
	  AND status_code < 400
	  AND (` + officialCompletedMS + `) BETWEEN ? AND ?`

// QueryOfficialWindowLogs 按完成边界与账号归属只读查询窗口内的官方成功请求。
// 优先匹配 routed_account_id；仅当调用方确认邮箱在本地唯一并传入非空 fallbackHostEmail 时，
// 才对 routed_account_id 为空的旧/直通记录按 LOWER(host_account_email) 兜底归属。
func (s *ActivityStore) QueryOfficialWindowLogs(
	ctx context.Context,
	accountID string,
	fallbackHostEmail string,
	minCompleteMS int64,
	maxCompleteMS int64,
) ([]OfficialWindowLogRow, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.RLock()
	closed := s.closed
	db := s.db
	s.mu.RUnlock()
	if closed || db == nil {
		return nil, nil
	}
	accountID = strings.TrimSpace(accountID)
	fallbackHostEmail = strings.TrimSpace(fallbackHostEmail)
	if accountID == "" && fallbackHostEmail == "" {
		return nil, nil
	}
	if maxCompleteMS < minCompleteMS {
		return nil, nil
	}

	var rows *sql.Rows
	var err error
	switch {
	case accountID != "" && fallbackHostEmail != "":
		query := officialWindowLogsSelectPrefix + `
	  AND (routed_account_id = ? OR (coalesce(routed_account_id, '') = '' AND lower(coalesce(host_account_email, '')) = lower(?)))
	ORDER BY timestamp ASC, id ASC`
		rows, err = db.QueryContext(ctx, query, minCompleteMS, maxCompleteMS, accountID, fallbackHostEmail)
	case accountID != "":
		query := officialWindowLogsSelectPrefix + `
	  AND routed_account_id = ?
	ORDER BY timestamp ASC, id ASC`
		rows, err = db.QueryContext(ctx, query, minCompleteMS, maxCompleteMS, accountID)
	default:
		query := officialWindowLogsSelectPrefix + `
	  AND coalesce(routed_account_id, '') = ''
	  AND lower(coalesce(host_account_email, '')) = lower(?)
	ORDER BY timestamp ASC, id ASC`
		rows, err = db.QueryContext(ctx, query, minCompleteMS, maxCompleteMS, fallbackHostEmail)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []OfficialWindowLogRow
	for rows.Next() {
		var row OfficialWindowLogRow
		if err := rows.Scan(
			&row.ID,
			&row.Timestamp,
			&row.DurationMs,
			&row.ModelID,
			&row.ModelIdentityJSON,
			&row.ExtraMetadataJSON,
			&row.IsGeneration,
			&row.InputTokens,
			&row.OutputTokens,
			&row.CacheReadTokens,
			&row.CacheWriteTokens,
			&row.ReasoningTokens,
			&row.TotalTokens,
		); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// OfficialPairedQuotaRow 仅投影 5 小时与周额度同期折算所需的最小官方日志字段。
type OfficialPairedQuotaRow struct {
	AccountID         string
	HostEmail         string
	ExtraMetadataJSON string
}

// QueryOfficialPairedQuotaLogs 查询时间范围内同时包含 5 小时与周余量快照的官方成功日志元数据。
func (s *ActivityStore) QueryOfficialPairedQuotaLogs(
	ctx context.Context,
	minTSMS int64,
	maxTSMS int64,
) ([]OfficialPairedQuotaRow, error) {
	if s == nil || maxTSMS < minTSMS {
		return nil, nil
	}
	s.mu.RLock()
	closed := s.closed
	db := s.db
	s.mu.RUnlock()
	if closed || db == nil {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `
		SELECT
			coalesce(routed_account_id, ''),
			lower(coalesce(host_account_email, '')),
			extra_metadata_json
		FROM activity_logs
		WHERE is_official_passthrough = 1
		  AND status_code >= 200
		  AND status_code < 400
		  AND timestamp BETWEEN ? AND ?
		  AND extra_metadata_json LIKE '%quota_5h_remaining%'
		  AND extra_metadata_json LIKE '%quota_weekly_remaining%'
		ORDER BY timestamp ASC, id ASC`, minTSMS, maxTSMS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []OfficialPairedQuotaRow
	for rows.Next() {
		var row OfficialPairedQuotaRow
		if err := rows.Scan(&row.AccountID, &row.HostEmail, &row.ExtraMetadataJSON); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
