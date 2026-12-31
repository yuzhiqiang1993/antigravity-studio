package service

import (
	"context"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/passwordbook"
)

type ControlCandidateRequest = model.ControlCandidateRequest
type ControlCandidateResult = passwordbook.CandidateResult
type ControlVaultEntrySummary = passwordbook.VaultEntrySummary
type ControlVaultTrackingRequest = model.ControlVaultTrackingRequest

var (
	ErrCandidateTarget   = passwordbook.ErrCandidateTarget
	ErrCandidateConflict = passwordbook.ErrCandidateConflict
)

// ControlProxyCandidates 仅暴露账号的备选地址，不复用或解锁桌面窗口的密码本会话。
func ControlProxyCandidates(ctx context.Context, s *StudioService, action string, req ControlCandidateRequest, master string) ([]ControlCandidateResult, error) {
	return passwordbook.ApplyCandidates(ctx, s.paths, s.GetAccounts(), s.gatewayPort(), action, req, master)
}

// ControlVaultTrackingList 返回密码本中非凭据运维视图（状态、冷静期、独立浏览器绑定与备选计数）。
func ControlVaultTrackingList(ctx context.Context, s *StudioService, master string) ([]ControlVaultEntrySummary, error) {
	return passwordbook.ListVaultTracking(ctx, s.paths, s.GetAccounts(), master)
}

// ControlVaultTrackingUpdate 局部更新密码本条目的自定义状态、冷静期或独立条目浏览器绑定。
func ControlVaultTrackingUpdate(ctx context.Context, s *StudioService, req ControlVaultTrackingRequest, master string) (ControlVaultEntrySummary, bool, error) {
	return passwordbook.ApplyVaultTracking(ctx, s.paths, s.GetAccounts(), req, master)
}
