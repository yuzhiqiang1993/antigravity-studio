package control

import (
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 控制面只读回可配置字段。压缩提示词、宿主路径和提供商凭据不进入摘要。
type settingsSummary struct {
	Revision          int64                           `json:"revision"`
	Language          string                          `json:"language"`
	TitleModel        string                          `json:"title_model"`
	HUDModel          string                          `json:"hud_optimize_model"`
	Subagent          model.SubagentModelPolicy       `json:"subagent"`
	Guardian          model.PolicyGuardianModelPolicy `json:"guardian"`
	CatalogHost       string                          `json:"catalog_host"`
	CatalogAccount    string                          `json:"catalog_account"`
	Outbound          outboundSummary                 `json:"outbound_proxy"`
	QuotaEnabled      bool                            `json:"quota_auto_refresh_enabled"`
	ActiveSeconds     int                             `json:"active_seconds"`
	BackgroundSeconds int                             `json:"background_seconds"`
	IdleEnabled       bool                            `json:"idle_refresh_enabled"`
	Compression       []compressionSummary            `json:"compression"`
}

type compressionSummary struct {
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	Enabled        bool   `json:"enabled"`
	TokenThreshold int64  `json:"token_threshold"`
}

func summarizeSettings(c model.AppConfig) settingsSummary {
	st := settingsSummary{
		Revision: c.ConfigRevision, Language: c.Language, TitleModel: c.AITitleModel, HUDModel: c.ComposerHUD.OptimizeModel,
		Subagent: c.SubagentModelPolicy, Guardian: c.PolicyGuardianModelPolicy, CatalogHost: c.OfficialCatalogHost, CatalogAccount: c.OfficialCatalogAccountID,
		Outbound: redactOutbound(c.OutboundProxy), QuotaEnabled: c.QuotaAutoRefreshEnabled, ActiveSeconds: c.QuotaActiveIntervalSeconds,
		BackgroundSeconds: c.QuotaBackgroundIntervalSeconds, IdleEnabled: c.QuotaBackgroundAutoRefreshEnabled == nil || *c.QuotaBackgroundAutoRefreshEnabled,
		Compression: make([]compressionSummary, 0, len(c.CompressionPolicyAssignments)),
	}
	for _, v := range c.CompressionPolicyAssignments {
		st.Compression = append(st.Compression, compressionSummary{TargetType: v.TargetType, TargetID: v.TargetID, Enabled: v.Policy.Enabled, TokenThreshold: v.Policy.TokenThreshold})
	}
	return st
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(summarizeSettings(s.studioService.GetConfig()))})
}
