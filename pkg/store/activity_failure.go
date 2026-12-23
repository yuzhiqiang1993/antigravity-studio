package store

import (
	"database/sql"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ActivityFailure 仅供本机诊断使用，不读取报文、错误原文或会话信息。
type ActivityFailure struct {
	ID, ClientSource, ModelID, ErrorSource string
	Timestamp, LaterSuccessAt              int64
	StatusCode                             int
}

// LookupActivityFailure 指定 ID 时按主键查全部保留记录，否则只查过去 24 小时。无匹配返回 nil。
func (s *ActivityStore) LookupActivityFailure(id, host, modelID string) (*ActivityFailure, error) {
	now := time.Now()
	client := clientKindCaseSQL()
	filter := model.ActivityLogFilter{Statuses: []string{"failed"}}
	if host != "" {
		filter.Clients = []string{host}
	}
	var bounds *activityTimeBounds
	if id == "" {
		bounds = &activityTimeBounds{start: now.Add(-24 * time.Hour).UnixMilli(), end: now.UnixMilli()}
	}
	selection := buildActivityWhere("", modelID, 0, &filter, bounds)
	where := selection.where()
	if id != "" {
		where += " AND id = ?2"
	}

	// timestamp 是请求开始时间，排除失败尚未结束时发起的并发请求。
	query := `WITH failure AS (
		SELECT id, timestamp, duration_ms, status_code, coalesce(` + client + `, '') AS host,
		       coalesce(model_id, '') AS model, coalesce(error_source, '') AS source
		FROM activity_logs` + where + ` ORDER BY timestamp DESC, rowid DESC LIMIT 1
	)
	SELECT id, timestamp, status_code, host, model, source, coalesce((
		SELECT timestamp FROM activity_logs
		WHERE failure.host IN ('app','ide','cli','vscode','studio') AND failure.model <> ''
		  AND model_id = failure.model AND ` + client + ` = failure.host
		  AND timestamp > failure.timestamp + max(0, failure.duration_ms) AND timestamp <= ?3
		  AND ` + activitySuccessSQL + ` ORDER BY timestamp DESC LIMIT 1
	), 0) FROM failure`
	var row ActivityFailure
	err := s.db.QueryRow(query, selection.values, id, now.UnixMilli()).Scan(
		&row.ID, &row.Timestamp, &row.StatusCode, &row.ClientSource, &row.ModelID, &row.ErrorSource, &row.LaterSuccessAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// LastChatSuccess 只读取指定时段中成功结束的主对话路由，不读取正文或会话标题。
func (s *ActivityStore) LastChatSuccess(host, modelID string, since int64) (*model.ActivityLog, error) {
	filter := model.ActivityLogFilter{OnlyAiChat: true, Clients: []string{host}, Statuses: []string{"success"}}
	sel := buildActivityWhere("", modelID, 0, &filter, &activityTimeBounds{start: since, end: time.Now().UnixMilli()})
	var row model.ActivityLog
	var official, relayed int
	err := sel.row(s.db, `SELECT timestamp, model_id, is_official_passthrough, is_relayed, host_account_email, routed_account_email, provider_name, routing_strategy
        FROM activity_logs `+sel.where()+` AND duration_ms > 0 AND coalesce(is_subagent,0)=0 AND NOT `+activityStudioAuxiliarySQL+`
        ORDER BY timestamp DESC, rowid DESC LIMIT 1`).Scan(&row.Timestamp, &row.ModelID, &official, &relayed, &row.HostAccountEmail, &row.RoutedAccountEmail, &row.ProviderName, &row.RoutingStrategy)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	row.IsOfficialPassthrough = official != 0
	row.IsRelayed = relayed != 0
	return &row, nil
}
