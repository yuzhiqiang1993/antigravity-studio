package accountmgr

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetProxyRiskAccounts 返回连续上游传输失败达到代理风险阈值的账号映射。
func (s *Service) GetProxyRiskAccounts() map[string]int {
	if s == nil || s.Pool == nil {
		return map[string]int{}
	}
	return s.Pool.GetProxyRiskAccounts()
}

// GetAccountProxyRecoveryPlan 聚合账号当前代理、连续传输故障信号、本机可用端口、最近一次节点体检结果与托管浏览器绑定状态。
func (s *Service) GetAccountProxyRecoveryPlan(accountID string) (model.AccountProxyRecoveryPlan, error) {
	id := strings.TrimSpace(accountID)
	if id == "" {
		return model.AccountProxyRecoveryPlan{}, errors.New("账号 ID 不能为空")
	}
	acc, ok := s.findAccountReadOnly(id)
	if !ok {
		return model.AccountProxyRecoveryPlan{}, fmt.Errorf("未找到账号 %q", id)
	}
	plan := model.AccountProxyRecoveryPlan{
		AccountID:           acc.ID,
		ConsecutiveFailures: s.GetProxyRiskAccounts()[acc.ID],
		CurrentProxy:        sanitizeProxyForRecovery(acc.ProxyConfig),
	}
	if s.BoundBrowserSummary != nil {
		plan.BoundBrowserProfileID, plan.BoundBrowserName = s.BoundBrowserSummary(acc.ID)
	}

	var hints []model.LocalProxyHint
	if s.ScanProxyHints != nil {
		hints = s.ScanProxyHints()
	}
	var snap model.NodeCheckSnapshot
	if s.NodeCheckSnapshot != nil {
		snap = s.NodeCheckSnapshot()
	}
	healthyNodes := collectHealthyCheckNodes(snap)
	plan.HasNodeCheckResult = len(healthyNodes) > 0
	plan.Candidates = buildProxyRecoveryCandidates(hints, healthyNodes, acc.ProxyConfig)
	return plan, nil
}

// ApplyAccountProxyFix 更新账号专属出站代理、清除代理故障风险/冷却，并按需联动同步其绑定的托管浏览器环境。
func (s *Service) ApplyAccountProxyFix(req model.ApplyAccountProxyFixRequest) (model.ApplyAccountProxyFixResult, error) {
	id := strings.TrimSpace(req.AccountID)
	if id == "" {
		return model.ApplyAccountProxyFixResult{}, errors.New("账号 ID 不能为空")
	}
	nextCfg := &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: req.Protocol,
		Host:     strings.TrimSpace(req.Host),
		Port:     req.Port,
		Username: req.Username,
		Password: req.Password,
	}
	if err := s.UpdateAccountProxyConfig(id, nextCfg); err != nil {
		return model.ApplyAccountProxyFixResult{}, err
	}
	if s.Pool != nil {
		s.Pool.ClearProxyRisk(id)
		s.Pool.ClearCooldown(id)
	}
	res := model.ApplyAccountProxyFixResult{
		AccountID:    id,
		ProxyApplied: true,
	}
	if req.SyncBrowserProfile && s.SyncBoundBrowser != nil {
		synced, name, err := s.SyncBoundBrowser(id, strings.TrimSpace(req.Region))
		if err != nil {
			return res, err
		}
		res.BrowserSynced = synced
		res.BrowserProfileName = name
	}
	s.emitStoreChanged()
	return res, nil
}

func (s *Service) findAccountReadOnly(id string) (model.AccountInfo, bool) {
	if s == nil || s.Accounts == nil {
		return model.AccountInfo{}, false
	}
	for _, acc := range s.Accounts.AccountsSnapshotReadOnly() {
		if acc.ID == id {
			return acc, true
		}
	}
	return model.AccountInfo{}, false
}

func sanitizeProxyForRecovery(cfg *model.AccountProxyConfig) *model.AccountProxyConfig {
	if cfg == nil || !cfg.Enabled {
		return nil
	}
	return &model.AccountProxyConfig{
		Enabled:  true,
		Protocol: cfg.Protocol,
		Host:     cfg.Host,
		Port:     cfg.Port,
	}
}

func collectHealthyCheckNodes(snap model.NodeCheckSnapshot) []model.NodeCheckResult {
	var out []model.NodeCheckResult
	for _, row := range snap.Results {
		status := strings.ToLower(strings.TrimSpace(row.Status))
		if status == "ok" || status == "passed" || status == "qualified" || row.Rank > 0 {
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rank > 0 && out[j].Rank > 0 && out[i].Rank != out[j].Rank {
			return out[i].Rank < out[j].Rank
		}
		if out[i].LatencyMS > 0 && out[j].LatencyMS > 0 && out[i].LatencyMS != out[j].LatencyMS {
			return out[i].LatencyMS < out[j].LatencyMS
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func buildProxyRecoveryCandidates(
	hints []model.LocalProxyHint,
	healthyNodes []model.NodeCheckResult,
	current *model.AccountProxyConfig,
) []model.AccountProxyRecoveryCandidate {
	out := make([]model.AccountProxyRecoveryCandidate, 0, len(hints))
	for _, h := range hints {
		isCurr := current != nil && current.Enabled &&
			strings.EqualFold(strings.TrimSpace(current.Host), strings.TrimSpace(h.Host)) &&
			current.Port == h.Port
		cand := model.AccountProxyRecoveryCandidate{
			Label:     h.Label,
			Source:    h.Source,
			Protocol:  h.Protocol,
			Host:      h.Host,
			Port:      h.Port,
			Region:    h.Region,
			Timezone:  h.Timezone,
			Reachable: h.Reachable,
			IsCurrent: isCurr,
		}
		if matched, ok := matchHealthyNodeForHint(h, healthyNodes); ok {
			cand.NodeName = matched.Name
			cand.LatencyMs = matched.LatencyMS
			if cand.Region == "" && strings.TrimSpace(matched.Region) != "" {
				cand.Region = strings.TrimSpace(matched.Region)
			}
		}
		out = append(out, cand)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return recoveryCandidateScore(out[i]) > recoveryCandidateScore(out[j])
	})
	for i := range out {
		if out[i].Reachable && !out[i].IsCurrent {
			out[i].Recommended = true
			break
		}
	}
	return out
}

func recoveryCandidateScore(c model.AccountProxyRecoveryCandidate) int {
	score := 0
	if c.Reachable {
		score += 1000
	}
	if !c.IsCurrent {
		score += 300
	}
	if c.NodeName != "" {
		score += 200
	}
	if c.Source == "clash_listener" {
		score += 80
	}
	if c.Region != "" {
		score += 40
	}
	if c.LatencyMs > 0 {
		score += max(0, 150-int(c.LatencyMs/10))
	}
	return score
}

func matchHealthyNodeForHint(h model.LocalProxyHint, nodes []model.NodeCheckResult) (model.NodeCheckResult, bool) {
	if len(nodes) == 0 {
		return model.NodeCheckResult{}, false
	}
	labelLower := strings.ToLower(h.Label)
	for _, n := range nodes {
		name := strings.ToLower(strings.TrimSpace(n.Name))
		if name != "" && strings.Contains(labelLower, name) {
			return n, true
		}
	}
	regionKey := canonicalRegionCode(h.Region)
	if regionKey != "" {
		for _, n := range nodes {
			if canonicalRegionCode(n.Region) == regionKey {
				return n, true
			}
		}
	}
	return model.NodeCheckResult{}, false
}

func canonicalRegionCode(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if preset, err := model.ResolveBrowserRegionPreset(trimmed); err == nil {
		return preset.Code
	}
	return strings.ToUpper(trimmed)
}
