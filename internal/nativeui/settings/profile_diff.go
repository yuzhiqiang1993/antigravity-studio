package settings

import (
	"cmp"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type profileDelta struct{ label, from, to string }

func (e *editor) profileProxy(out model.ProfileOutbound) string {
	switch out.Mode {
	case model.OutboundProxyModeManual:
		return strings.ToUpper(out.Protocol) + " · " + net.JoinHostPort(strings.Trim(out.Host, "[]"), strconv.Itoa(out.Port))
	case model.OutboundProxyModeAuto:
		return e.T("settingsOutboundAuto")
	case model.OutboundProxyModeSystem:
		return e.T("settingsOutboundSystem")
	default:
		return e.T("settingsOutboundDirect")
	}
}

func (e *editor) profileDiff(v *service.DesktopSettingsProfileSnapshot, name string) []profileDelta {
	dst, ok := v.Profiles[name]
	if e.Private || !ok || v.Blocked[name] != nil {
		return nil
	}
	src := v.Current
	var rows []profileDelta
	add := func(label, from, to string) {
		if from != to {
			rows = append(rows, profileDelta{label, from, to})
		}
	}
	toggle := func(label string, before, after bool) {
		if before == after {
			return
		}
		on, off := e.T("settingsProfileOn"), e.T("settingsProfileOff")
		if before {
			add(label, on, off)
		} else {
			add(label, off, on)
		}
	}
	number := func(key string, from, to int, suffix string) {
		add(e.T(key), strconv.Itoa(from)+suffix, strconv.Itoa(to)+suffix)
	}
	add(e.T("settingsOutboundCardTitle"), e.profileProxy(src.Outbound), e.profileProxy(dst.Outbound))
	toggle(e.T("settingsOutboundFallback"), src.Outbound.Fallback, dst.Outbound.Fallback)
	toggle(e.T("settingsHostLaunchProxyEnvTitle"), src.HostProxyEnv, dst.HostProxyEnv)
	a, b := src.Relay, dst.Relay
	toggle(e.T("accountsRelayEnableSwitch"), a.Enabled, b.Enabled)
	add(e.T("relayDialogStrategyLabel"), model.SelectionStrategyLabel(a.Strategy, e.Lang), model.SelectionStrategyLabel(b.Strategy, e.Lang))
	from, to := a.QuotaThresholds(), b.QuotaThresholds()
	number("accountsRelayThresholdLabel", from.FiveHour, to.FiveHour, "%")
	number("accountsRelayWeeklyThresholdLabel", from.Weekly, to.Weekly, "%")
	number("accountsRelayCooldownLabel", a.RateLimitCooldownSeconds, b.RateLimitCooldownSeconds, " s")
	profileExclusions(a.ExcludedAccountIDs, b.ExcludedAccountIDs, func(id string, was, now bool) {
		state := func(selected bool) string {
			if selected {
				return e.T("settingsHostFlagsFilterEnabled")
			}
			return e.T("settingsHostFlagsFilterDisabled")
		}
		add(e.T("accountsPoolShortLabel")+" · "+cmp.Or(v.AccountNames[id], id), state(was), state(now))
	})
	profileExclusions(src.DisabledOfficial, dst.DisabledOfficial, func(id string, was, now bool) {
		toggle(e.T("modelsOfficialGroup")+" · "+id, was, now)
	})
	for _, id := range slices.Sorted(maps.Keys(dst.Providers)) {
		toggle(e.T("activityDetailProvider")+" · "+cmp.Or(v.ProviderNames[id], id), src.Providers[id].Enabled, dst.Providers[id].Enabled)
	}
	for _, id := range slices.Sorted(maps.Keys(dst.Bindings)) {
		binding := dst.Bindings[id]
		toggle(cmp.Or(v.ProviderNames[binding.Parent], binding.Parent, "BYOK")+" · "+cmp.Or(binding.Model, id), src.Bindings[id].Enabled, binding.Enabled)
	}
	for _, id := range slices.Sorted(maps.Keys(dst.Variants)) {
		variant := dst.Variants[id]
		toggle(e.T("settingsProfileVariant")+" · "+cmp.Or(variant.Model, id), src.Variants[id].Enabled, variant.Enabled)
	}
	toggle(e.T("settingsLightweightModeTitle"), src.Lightweight, dst.Lightweight)
	toggle(e.T("settingsReduceMotion"), src.ReduceMotion, dst.ReduceMotion)
	toggle(e.T("settingsDesktopNotifications"), src.Notifications, dst.Notifications)
	number("settingsSessionAutoRefreshTitle", src.SessionRefresh, dst.SessionRefresh, " s")
	return rows
}

// 顺序不影响排除列表的含义，逐项显示恢复前后是否参与，人数相同时也能看出替换。
func profileExclusions(before, after []string, show func(string, bool, bool)) {
	changes := make(map[string]uint8, len(before)+len(after))
	for _, id := range before {
		changes[id] |= 1
	}
	for _, id := range after {
		changes[id] |= 2
	}
	for _, id := range slices.Sorted(maps.Keys(changes)) {
		if state := changes[id]; state != 3 {
			show(id, state == 2, state == 1)
		}
	}
}
