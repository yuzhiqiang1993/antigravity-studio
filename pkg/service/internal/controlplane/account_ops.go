package controlplane

import (
	"fmt"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AvailabilitySummary 是脱敏后的账号在线可用性探测结果（不含原始上游错误体）。
type AvailabilitySummary struct {
	AccountID              string                        `json:"account_id"`
	Email                  string                        `json:"email"`
	Status                 model.AvailabilityProbeStatus `json:"status"`
	ModelID                string                        `json:"model_id,omitempty"`
	RestoredFromSuspension bool                          `json:"restored_from_suspension,omitempty"`
	CheckedAt              int64                         `json:"checked_at"`
}

// WakeItemSummary 是脱敏后的单账号唤醒结果（剥离模型回复与上游错误原文）。
type WakeItemSummary struct {
	AccountID            string                  `json:"account_id"`
	Email                string                  `json:"email"`
	Status               model.AccountWakeStatus `json:"status"`
	GeminiModel          string                  `json:"gemini_model,omitempty"`
	GeminiSuccess        *bool                   `json:"gemini_success,omitempty"`
	GeminiAssignedStatus string                  `json:"gemini_assigned_status,omitempty"`
	GeminiSkipped        *bool                   `json:"gemini_skipped,omitempty"`
	ClaudeModel          string                  `json:"claude_model,omitempty"`
	ClaudeSuccess        *bool                   `json:"claude_success,omitempty"`
	ClaudeAssignedStatus string                  `json:"claude_assigned_status,omitempty"`
	ClaudeSkipped        *bool                   `json:"claude_skipped,omitempty"`
}

// WakeProgressSummary 是脱敏后的批量唤醒进度。
type WakeProgressSummary struct {
	IsRunning     bool              `json:"is_running"`
	TotalCount    int               `json:"total_count"`
	FinishedCount int               `json:"finished_count"`
	SuccessCount  int               `json:"success_count"`
	FailedCount   int               `json:"failed_count"`
	Items         []WakeItemSummary `json:"items,omitempty"`
}

// WakeStartInput 是控制面启动单号/批量唤醒的入参。
type WakeStartInput struct {
	Accounts    []string `json:"accounts,omitempty"`
	Targets     []string `json:"targets,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
	GeminiModel string   `json:"gemini_model,omitempty"`
	ClaudeModel string   `json:"claude_model,omitempty"`
}

// ClaudeModelSummary 描述可用于 Claude 筛查的脱敏模型项。
type ClaudeModelSummary struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// ClaudeScreeningItemSummary 是脱敏后的单账号 Claude 筛查状态。
type ClaudeScreeningItemSummary struct {
	AccountID      string `json:"account_id"`
	Email          string `json:"email"`
	Status         string `json:"status"`
	CurrentAttempt int    `json:"current_attempt"`
	TotalAttempts  int    `json:"total_attempts"`
	IsSelected     bool   `json:"is_selected"`
	IsRateLimited  bool   `json:"is_rate_limited,omitempty"`
}

// ClaudeScreeningStatusSummary 是脱敏后的 Claude 筛查状态与可用模型清单。
type ClaudeScreeningStatusSummary struct {
	IsRunning     bool                         `json:"is_running"`
	TotalCount    int                          `json:"total_count"`
	FinishedCount int                          `json:"finished_count"`
	SuccessCount  int                          `json:"success_count"`
	FailedCount   int                          `json:"failed_count"`
	Models        []ClaudeModelSummary         `json:"models,omitempty"`
	Items         []ClaudeScreeningItemSummary `json:"items,omitempty"`
}

// ClaudeScreeningStartInput 是控制面启动 Claude 筛查的入参。
type ClaudeScreeningStartInput struct {
	Accounts    []string `json:"accounts,omitempty"`
	ModelIDs    []string `json:"model_ids,omitempty"`
	Rounds      int      `json:"rounds,omitempty"`
	Concurrency int      `json:"concurrency,omitempty"`
}

// CheckAccountAvailability 对指定账号执行真实在线可用性探测并返回脱敏摘要。
func CheckAccountAvailability(s *Service, target string) (AvailabilitySummary, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return AvailabilitySummary{}, err
	}
	res, err := s.CheckAccountAvailability(acc.ID)
	if err != nil || res == nil {
		if err == nil {
			err = fmt.Errorf("未收到可用性探测结果")
		}
		return AvailabilitySummary{}, err
	}
	return AvailabilitySummary{
		AccountID:              res.AccountID,
		Email:                  MaskControlEmail(res.Email),
		Status:                 res.Status,
		ModelID:                res.ModelID,
		RestoredFromSuspension: res.RestoredFromSuspension,
		CheckedAt:              res.CheckedAt,
	}, nil
}

// ClaimBankedQuotaReset 为指定账号核销一枚预存配额重置券，并返回刷新后的脱敏账号摘要。
func ClaimBankedQuotaReset(s *Service, target, resetID string) (model.ControlAccountSummary, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return model.ControlAccountSummary{}, err
	}
	rid := strings.TrimSpace(resetID)
	if rid == "" {
		return model.ControlAccountSummary{}, fmt.Errorf("请提供待核销的 reset_id")
	}
	if _, err := s.ClaimAccountBankedQuotaReset(acc.ID, rid); err != nil {
		return model.ControlAccountSummary{}, err
	}
	return accountSummaryByID(s, acc.ID)
}

// RevokeAccountToken 远程撤销指定账号的 Google Refresh Token 并清理本机凭据。
func RevokeAccountToken(s *Service, target string) (*model.RevokeRefreshTokenResult, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return nil, err
	}
	return s.RevokeAccountRefreshToken(acc.ID)
}

// GetWakeProgress 返回脱敏后的批量唤醒进度。
func GetWakeProgress(s *Service) WakeProgressSummary {
	return summarizeWakeProgress(s.GetAccountWakeProgress())
}

// QuickWakeAccount 对单个账号执行快捷唤醒。
func QuickWakeAccount(s *Service, target string, rawTargets []string, prompt string) (WakeItemSummary, error) {
	acc, err := findControlAccount(s, target)
	if err != nil {
		return WakeItemSummary{}, err
	}
	targets, err := parseWakeTargets(rawTargets)
	if err != nil {
		return WakeItemSummary{}, err
	}
	res, err := s.QuickWakeAccount(acc.ID, targets, strings.TrimSpace(prompt))
	if err != nil || res == nil {
		if err == nil {
			err = fmt.Errorf("单账号唤醒未返回结果")
		}
		return WakeItemSummary{}, err
	}
	return summarizeWakeItem(*res), nil
}

// StartBatchWake 按账号列表与目标模型族启动批量唤醒。
func StartBatchWake(s *Service, in WakeStartInput) (WakeProgressSummary, error) {
	targets, err := parseWakeTargets(in.Targets)
	if err != nil {
		return WakeProgressSummary{}, err
	}
	ids, err := resolveWakeAccountIDs(s, in.Accounts)
	if err != nil {
		return WakeProgressSummary{}, err
	}
	req := model.AccountWakeRequest{
		AccountIDs:  ids,
		Targets:     targets,
		Concurrency: in.Concurrency,
		Prompt:      strings.TrimSpace(in.Prompt),
		GeminiModel: strings.TrimSpace(in.GeminiModel),
		ClaudeModel: strings.TrimSpace(in.ClaudeModel),
	}
	if err := s.StartAccountWake(req); err != nil {
		return WakeProgressSummary{}, err
	}
	return summarizeWakeProgress(s.GetAccountWakeProgress()), nil
}

// StopWake 停止指定单号或批量唤醒任务。
func StopWake(s *Service, target string) (WakeProgressSummary, error) {
	if strings.TrimSpace(target) != "" {
		acc, err := findControlAccount(s, target)
		if err != nil {
			return WakeProgressSummary{}, err
		}
		if err := s.StopQuickWakeAccount(acc.ID); err != nil {
			return WakeProgressSummary{}, err
		}
		return summarizeWakeProgress(s.GetAccountWakeProgress()), nil
	}
	return summarizeWakeProgress(s.StopAccountWake()), nil
}

// GetClaudeScreeningStatus 返回可选模型列表与当前脱敏筛查进度。
func GetClaudeScreeningStatus(s *Service) ClaudeScreeningStatusSummary {
	return summarizeClaudeScreening(s.GetClaudeScreeningProgress(), s.GetAvailableClaudeModels())
}

// StartClaudeScreening 按目标账号、模型和轮次启动批量 Claude 可用性筛查。
func StartClaudeScreening(s *Service, in ClaudeScreeningStartInput) (ClaudeScreeningStatusSummary, error) {
	models := s.GetAvailableClaudeModels()
	modelIDs := normalizeNonEmpty(in.ModelIDs)
	if len(modelIDs) == 0 && len(models) > 0 {
		modelIDs = []string{models[0].ID}
	}
	rounds := in.Rounds
	if rounds <= 0 {
		rounds = 1
	}
	concurrency := in.Concurrency
	if concurrency <= 0 {
		concurrency = 2
	}
	s.PrepareClaudeScreening(rounds, len(modelIDs))
	if len(in.Accounts) > 0 {
		ids, err := resolveWakeAccountIDs(s, in.Accounts)
		if err != nil {
			return ClaudeScreeningStatusSummary{}, err
		}
		s.SetAllClaudeScreeningSelected(false)
		for _, id := range ids {
			s.ToggleClaudeScreeningAccount(id, true)
		}
	} else {
		s.SetAllClaudeScreeningSelected(true)
	}
	if err := s.StartClaudeScreening(modelIDs, rounds, concurrency); err != nil {
		return ClaudeScreeningStatusSummary{}, err
	}
	return summarizeClaudeScreening(s.GetClaudeScreeningProgress(), models), nil
}

// StopClaudeScreening 请求停止运行中的 Claude 筛查。
func StopClaudeScreening(s *Service) ClaudeScreeningStatusSummary {
	s.StopClaudeScreening()
	return summarizeClaudeScreening(s.GetClaudeScreeningProgress(), s.GetAvailableClaudeModels())
}

// ApplyClaudeScreening 将已完成筛查的 Claude 状态写回账号池。
func ApplyClaudeScreening(s *Service) (int, ClaudeScreeningStatusSummary, error) {
	applied, err := s.ApplyClaudeScreeningResults()
	return applied, summarizeClaudeScreening(s.GetClaudeScreeningProgress(), s.GetAvailableClaudeModels()), err
}

func parseWakeTargets(raw []string) ([]model.AccountWakeTarget, error) {
	if len(raw) == 0 {
		return []model.AccountWakeTarget{model.AccountWakeTargetGemini}, nil
	}
	var out []model.AccountWakeTarget
	for _, item := range raw {
		switch strings.ToUpper(strings.TrimSpace(item)) {
		case "GEMINI":
			if !slices.Contains(out, model.AccountWakeTargetGemini) {
				out = append(out, model.AccountWakeTargetGemini)
			}
		case "CLAUDE":
			if !slices.Contains(out, model.AccountWakeTargetClaude) {
				out = append(out, model.AccountWakeTargetClaude)
			}
		case "":
		default:
			return nil, fmt.Errorf("不支持的唤醒目标 %q，仅支持 GEMINI 或 CLAUDE", item)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("请至少指定一个唤醒目标：GEMINI 或 CLAUDE")
	}
	return out, nil
}

func resolveWakeAccountIDs(s *Service, targets []string) ([]string, error) {
	if len(targets) == 0 {
		var ids []string
		for _, acc := range s.GetAccounts() {
			if !acc.Disabled && acc.HasUsableCredential {
				ids = append(ids, acc.ID)
			}
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("没有可用账号可执行该操作")
		}
		return ids, nil
	}
	var ids []string
	for _, raw := range targets {
		acc, err := findControlAccount(s, raw)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, acc.ID) {
			ids = append(ids, acc.ID)
		}
	}
	return ids, nil
}

func normalizeNonEmpty(items []string) []string {
	var out []string
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" && !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	return out
}

func summarizeWakeItem(item model.AccountWakeItemState) WakeItemSummary {
	return WakeItemSummary{
		AccountID:            item.AccountID,
		Email:                MaskControlEmail(item.Email),
		Status:               item.Status,
		GeminiModel:          model.StringOrEmpty(item.GeminiModel),
		GeminiSuccess:        item.GeminiSuccess,
		GeminiAssignedStatus: model.StringOrEmpty(item.GeminiAssignedStatus),
		GeminiSkipped:        item.GeminiSkipped,
		ClaudeModel:          model.StringOrEmpty(item.ClaudeModel),
		ClaudeSuccess:        item.ClaudeSuccess,
		ClaudeAssignedStatus: model.StringOrEmpty(item.ClaudeAssignedStatus),
		ClaudeSkipped:        item.ClaudeSkipped,
	}
}

func summarizeWakeProgress(p model.AccountWakeProgress) WakeProgressSummary {
	out := WakeProgressSummary{
		IsRunning:     p.IsRunning,
		TotalCount:    p.TotalCount,
		FinishedCount: p.FinishedCount,
		SuccessCount:  p.SuccessCount,
		FailedCount:   p.FailedCount,
		Items:         make([]WakeItemSummary, 0, len(p.States)),
	}
	for _, st := range p.States {
		out.Items = append(out.Items, summarizeWakeItem(st))
	}
	slices.SortFunc(out.Items, func(a, b WakeItemSummary) int { return strings.Compare(a.AccountID, b.AccountID) })
	return out
}

func summarizeClaudeScreening(p auth.ClaudeScreeningProgress, models []auth.ClaudeModelOption) ClaudeScreeningStatusSummary {
	out := ClaudeScreeningStatusSummary{
		IsRunning:     p.IsRunning,
		TotalCount:    p.TotalCount,
		FinishedCount: p.FinishedCount,
		SuccessCount:  p.SuccessCount,
		FailedCount:   p.FailedCount,
		Models:        make([]ClaudeModelSummary, 0, len(models)),
		Items:         make([]ClaudeScreeningItemSummary, 0, len(p.States)),
	}
	for _, m := range models {
		out.Models = append(out.Models, ClaudeModelSummary{ID: m.ID, DisplayName: m.DisplayName})
	}
	for _, st := range p.States {
		out.Items = append(out.Items, ClaudeScreeningItemSummary{
			AccountID:      st.AccountID,
			Email:          MaskControlEmail(st.Email),
			Status:         string(st.Status),
			CurrentAttempt: st.CurrentAttempt,
			TotalAttempts:  st.TotalAttempts,
			IsSelected:     st.IsSelected,
			IsRateLimited:  st.IsRateLimited,
		})
	}
	slices.SortFunc(out.Items, func(a, b ClaudeScreeningItemSummary) int { return strings.Compare(a.AccountID, b.AccountID) })
	return out
}
