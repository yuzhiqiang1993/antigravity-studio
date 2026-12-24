package hud

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/pool"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// buildComposerHUDQuotaSummary 提取当前会话归属账号的 Gemini / Claude 真实双窗口配额，
// 供宿主上下文与额度统一弹窗展示；严格使用真实窗口，不复制 5h 伪造周窗口。
func buildComposerHUDQuotaSummary(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
	nowSec int64,
) *model.ComposerHUDQuotaSummary {
	if s == nil || s.AccountStore == nil {
		return nil
	}
	acc, isRelayed := resolveHUDQuotaAccount(s, ctx, hostType, convID, metrics)
	return buildComposerHUDQuotaSummaryForAccount(s.AccountStore, acc, isRelayed, resolveHUDQuotaActiveFamily(metrics), nowSec)
}

func buildHUDHostQuotaSummary(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
	activeFamily string,
	nowSec int64,
) *model.ComposerHUDQuotaSummary {
	if s == nil || s.AccountStore == nil {
		return nil
	}
	acc := resolveHUDHostAccount(s, ctx, hostType, convID, metrics)
	return buildComposerHUDQuotaSummaryForAccount(s.AccountStore, acc, false, activeFamily, nowSec)
}

func buildComposerHUDQuotaSummaryForAccount(
	accountStore *store.AccountStore,
	acc *model.AccountInfo,
	isRelayed bool,
	activeFamily string,
	nowSec int64,
) *model.ComposerHUDQuotaSummary {
	if accountStore == nil || acc == nil {
		return nil
	}
	snap, ok := accountStore.GetQuotaSnapshot(acc.ID)
	if !ok {
		return nil
	}

	families := make([]model.ComposerHUDQuotaFamily, 0, 2)
	for _, fam := range []string{"gemini", "claude"} {
		weekly, fiveHour := pool.ExtractFamilyQuotaInfo(&snap, fam)
		wWin := toComposerHUDQuotaWindow(weekly, nowSec)
		hWin := toComposerHUDQuotaWindow(fiveHour, nowSec)
		if wWin == nil && hWin == nil {
			continue
		}
		families = append(families, model.ComposerHUDQuotaFamily{
			Family:   fam,
			Weekly:   wWin,
			FiveHour: hWin,
		})
	}
	if len(families) == 0 {
		return nil
	}
	return &model.ComposerHUDQuotaSummary{
		AccountEmail: strings.TrimSpace(acc.Profile.Email),
		IsRelayed:    isRelayed,
		ActiveFamily: activeFamily,
		Families:     families,
	}
}

func resolveHUDQuotaActiveFamily(metrics *model.ComposerHUDMetrics) string {
	if metrics == nil {
		return ""
	}
	if metrics.Routing != nil && !metrics.Routing.IsOfficial && strings.TrimSpace(metrics.Routing.ProviderName) != "" {
		return ""
	}
	var raw string
	if metrics.Routing != nil {
		raw = model.FirstNonEmptyTrimmed(
			metrics.Routing.RuntimeModelID,
			metrics.Routing.UpstreamModelID,
			metrics.Routing.ResponseModelID,
			metrics.Routing.RequestedModelID,
			metrics.Routing.DisplayModel,
		)
	}
	if raw == "" && metrics.Performance != nil {
		raw = strings.TrimSpace(metrics.Performance.ModelID)
	}
	if raw == "" && metrics.Context != nil {
		raw = model.FirstNonEmptyTrimmed(metrics.Context.ModelID, metrics.Context.ModelDisplayName)
	}
	if raw == "" {
		return ""
	}
	return resolveHUDQuotaFamilyFromModel(raw)
}

func resolveHUDQuotaFamilyFromModel(modelID string) string {
	trimmed := strings.TrimSpace(modelID)
	if trimmed == "" {
		return ""
	}
	return pool.ResolveModelFamily(trimmed)
}

func resolveHUDHostAccount(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
) *model.AccountInfo {
	if metrics != nil && metrics.Routing != nil && strings.TrimSpace(metrics.Routing.HostAccountEmail) != "" {
		if acc := findAccountByEmailReadOnly(s.AccountStore, metrics.Routing.HostAccountEmail); acc != nil {
			return acc
		}
	}
	_, acc := resolveDirectHostHUDAccount(s, ctx, hostType, convID)
	return acc
}

func resolveHUDQuotaAccount(
	s *Deps,
	ctx context.Context,
	hostType model.HostType,
	convID string,
	metrics *model.ComposerHUDMetrics,
) (*model.AccountInfo, bool) {
	if metrics != nil && metrics.Routing != nil {
		if metrics.Routing.IsOfficial && strings.TrimSpace(metrics.Routing.AccountEmail) != "" {
			if acc := findAccountByEmailReadOnly(s.AccountStore, metrics.Routing.AccountEmail); acc != nil {
				return acc, metrics.Routing.IsRelayed
			}
		}
		if strings.TrimSpace(metrics.Routing.HostAccountEmail) != "" {
			if acc := findAccountByEmailReadOnly(s.AccountStore, metrics.Routing.HostAccountEmail); acc != nil {
				return acc, false
			}
		}
	}
	_, acc := resolveDirectHostHUDAccount(s, ctx, hostType, convID)
	return acc, false
}

func toComposerHUDQuotaWindow(q *model.ModelQuotaInfo, nowSec int64) *model.ComposerHUDQuotaWindow {
	if q == nil || q.Disabled {
		return nil
	}
	win := &model.ComposerHUDQuotaWindow{
		IsExhausted: q.IsExhausted,
	}
	if q.IsExhausted || q.RemainingFraction <= 0 {
		win.RemainingPercent = 0
		win.IsExhausted = true
	} else {
		frac := q.RemainingFraction
		if math.IsNaN(frac) || math.IsInf(frac, 0) || frac < 0 || frac > 1 {
			return nil
		}
		if frac >= 1 {
			win.RemainingPercent = 100
		} else {
			win.RemainingPercent = min(max(math.Round(frac*10000)/100, 0.01), 99.99)
		}
	}
	if resetSec := resolveQuotaResetEpochSeconds(q); resetSec > nowSec {
		win.ResetAtSeconds = resetSec
	}
	return win
}

func resolveQuotaResetEpochSeconds(q *model.ModelQuotaInfo) int64 {
	if q == nil {
		return 0
	}
	if q.ResetTimeEpochSeconds != nil && *q.ResetTimeEpochSeconds > 0 {
		return *q.ResetTimeEpochSeconds
	}
	if q.ResetTimeIso != nil {
		raw := strings.TrimSpace(*q.ResetTimeIso)
		if raw != "" {
			if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
				return parsed.Unix()
			}
		}
	}
	return 0
}
