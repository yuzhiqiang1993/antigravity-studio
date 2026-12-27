package kit

import (
	"cmp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// TierAdvancedPro 只区分 Pro 徽章样式，不参与模型权限和额度判断。
const TierAdvancedPro = "advanced"

func ResolveAccountTierKey(acc model.AccountInfo, snap *model.AccountQuotaSnapshot) string {
	if acc.Profile.Tier == "" && snap == nil {
		return ""
	}
	tier := model.ResolveBaseAccountTier(acc, snap)
	switch tier {
	case model.TierUltra:
		plan, _, _ := model.ResolveEffectivePlanTier(acc, snap)
		return plan
	case model.TierPro:
		if snap.EffectiveAdvancedModelsCohort() {
			return TierAdvancedPro
		}
		if snap != nil && snap.ProChannelTier == model.ProChannelPromoGemini {
			return model.ProChannelPromoGemini
		}
	}
	return tier
}

// AccountTiers 仅保留展示所需的 ID、邮箱和徽章键，不持有账号或额度明细。
type AccountTiers map[string]string

func IndexAccountTiers(accounts []model.AccountInfo, quotas map[string]model.AccountQuotaSnapshot) AccountTiers {
	tiers := make(AccountTiers, len(accounts)*2)
	for i := range accounts {
		acc := &accounts[i]
		var snap *model.AccountQuotaSnapshot
		if q, ok := quotas[acc.ID]; ok {
			snap = &q
		}
		key := ResolveAccountTierKey(*acc, snap)
		if acc.ID != "" {
			tiers["id:"+acc.ID] = key
		}
		if addr := strings.ToLower(strings.TrimSpace(acc.Profile.Email)); addr != "" {
			tiers[addr] = key
		}
	}
	return tiers
}

// ForLog 优先保留记录时的套餐。历史 PRO 不区分高阶、促销和企业，用匹配的账号快照补足。
func (tiers AccountTiers) ForLog(id, email, recorded string) string {
	current := cmp.Or(tiers["id:"+id], tiers[strings.ToLower(strings.TrimSpace(email))])
	switch stored := strings.ToUpper(strings.TrimSpace(recorded)); stored {
	case model.TierPro:
		switch current {
		case TierAdvancedPro, model.ProChannelPromoGemini, model.TierEnterprise:
			return current
		}
		return model.TierPro
	case model.TierUltra:
		if model.IsUltraPlanTier(current) {
			return current
		}
		return stored
	case model.TierFree, model.TierEnterprise, model.PlanTierUltra5x, model.PlanTierUltra20x, model.ProChannelPromoGemini:
		return stored
	default:
		return current
	}
}

func TierLabelKey(key string) string {
	switch key {
	case model.TierEnterprise:
		return "accountsTierEnterprise"
	case model.TierUltra:
		return "accountsTierUltra"
	case model.PlanTierUltra5x:
		return "accountsTierUltra5x"
	case model.PlanTierUltra20x:
		return "accountsTierUltra20x"
	case model.TierFree:
		return "accountsTierFree"
	case model.TierPro, TierAdvancedPro, model.ProChannelPromoGemini:
		return "accountsTierPro"
	default:
		return "accountsTierGroupUnknown"
	}
}

func TierRank(key string) int {
	switch key {
	case model.PlanTierUltra20x:
		return 0
	case model.TierUltra, model.PlanTierUltra5x:
		return 1
	case model.TierEnterprise:
		return 2
	case TierAdvancedPro:
		return 3
	case model.TierPro:
		return 4
	case model.ProChannelPromoGemini:
		return 5
	default:
		return 6
	}
}

func TierDisplayText(p *Page, key string) string {
	label := p.T(TierLabelKey(key))
	if key == model.TierUltra || model.IsUltraPlanTier(key) {
		return strings.ToUpper(label)
	}
	return label
}

func tierPair(day, night string) s.Color { return s.LightDark(s.Hex(day), s.Hex(night)) }

type badgeColors struct{ from, mid, to, text, border s.Color }

func tierColors(tier string) badgeColors {
	switch tier {
	case model.TierUltra, model.PlanTierUltra5x:
		return badgeColors{tierPair("#181411", "#14100b"), tierPair("#2c2113", "#2d2111"), tierPair("#422f15", "#473214"), tierPair("#fde68a", "#fef08a"), tierPair("#d9a441", "#fbbf24").Alpha(.88)}
	case model.PlanTierUltra20x:
		return badgeColors{tierPair("#130b24", "#10091e"), tierPair("#2d1659", "#2b1456"), tierPair("#6d28d9", "#7c3aed"), tierPair("#f5d0fe", "#fae8ff"), tierPair("#c084fc", "#d8b4fe").Alpha(.88)}
	case model.TierEnterprise:
		return badgeColors{tierPair("#f0f9ff", "#13566f"), tierPair("#e0f2fe", "#0c4a6e"), tierPair("#bae6fd", "#12334a"), tierPair("#075985", "#bae6fd"), s.Palette.Accent.Alpha(.45)}
	case model.TierFree, "":
		return badgeColors{tierPair("#e4ebf2", "#090e1a"), tierPair("#eef2f7", "#111827"), tierPair("#f8fafc", "#1e293b"), tierPair("#475569", "#94a3b8"), s.Palette.Border}
	case TierAdvancedPro:
		return badgeColors{tierPair("#fffdf5", "#543e16"), tierPair("#fae8b4", "#403211"), tierPair("#ecc978", "#35250c"), tierPair("#714708", "#fde08d"), tierPair("#b47c1c", "#f5bc4c").Alpha(.62)}
	case model.ProChannelPromoGemini:
		return badgeColors{tierPair("#f8fafc", "#354356"), tierPair("#e6eef5", "#253244"), tierPair("#d5e0eb", "#202c40"), tierPair("#243b53", "#e2e8f0"), s.Palette.TextMuted.Alpha(.5)}
	}
	return badgeColors{tierPair("#f6f8ff", "#313565"), tierPair("#e2eaff", "#262d54"), tierPair("#ced9ff", "#1e274b"), tierPair("#3730a3", "#c7d2fe"), s.Hex("#6366f1").Alpha(.52)}
}

// 字号、字距和内边距同时用于日志首帧测宽，徽章在窄列内不压缩。
func tierTextStyle(key string, compact bool) (s.Attr, float32) {
	size, spacing, pad := float32(11), float32(.16), float32(7)
	if key == model.TierUltra || model.IsUltraPlanTier(key) {
		size, spacing, pad = 10.5, .63, 8
	}
	if compact {
		size, pad = 10.5, 6.5
	}
	return s.Of(s.FontSize(size), s.LetterSpacing(spacing), s.FontWeight(s.Bold)), pad
}

func tierBadgeWidth(p *Page, key string) float32 {
	text, pad := tierTextStyle(key, true)
	return ui.Current().ShapeText(TierDisplayText(p, key), text, 0).Width + 2*(pad+1)
}

// DrawTierBadge 统一账号卡、日志、调度、托盘与备份的套餐样式。交互由宿主页面绑定。
func DrawTierBadge(p *Page, key string, compact bool) ui.Element {
	colors := tierColors(key)
	text, pad := tierTextStyle(key, compact)
	label := TierDisplayText(p, key)
	badge := ui.Row().Group().Label(label)
	switch key {
	case TierAdvancedPro:
		badge.Tooltip(p.T("accountsNewModelsHint"))
	case model.ProChannelPromoGemini:
		badge.Tooltip(p.T("accountsTierProGeminiOnlyTooltip"))
	}
	ultra := key == model.TierUltra || model.IsUltraPlanTier(key)
	badge.Style(text, s.Height(20), s.Padding(0, pad), s.Radius(5), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.BorderColor(colors.border), s.BorderWidth(1), s.TextColor(colors.text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: colors.border.Alpha(.24)}),
		ui.GradientFill(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: colors.from}, {At: .48, Color: colors.mid}, {At: 1, Color: colors.to}}}),
		s.When(ultra, s.Height(21), s.Radius(5.5)), s.When(compact, s.Height(19))).Children(func() {
		if key != "" && key != model.TierFree {
			ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Width(s.Percent(140)), s.Height(s.Fill), s.Left(s.Percent(-100)), s.Top(0), s.When(motionEnabled, s.GroupHover(s.Pose(s.Transform{XPercent: 175}))),
				ui.GradientFill(ui.LinearGradient{Angle: 66, Stops: []ui.GradientStop{{Color: s.Transparent}, {At: .5, Color: s.RGBA(255, 255, 255, .45)}, {At: 1, Color: s.Transparent}}}),
				ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 700 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}}))
		}
		ui.Text(label).Style(s.SingleLine(true))
	})
	return badge
}

func LogTierBadge(p *Page, tier func() string) {
	if tier == nil {
		return
	}
	ui.DynamicOn(tier, func(key string) {
		if key != "" {
			DrawTierBadge(p, key, true)
		}
	})
}
