package composer

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type previewMetrics struct {
	stamp, modelName, email     string
	quota                       map[string][]model.ModelQuotaInfo
	input, output, cache, total *int
	first                       *int64
	duration                    int64
	speed                       *float64
	cost                        *float64
	lowerBound                  bool
	context                     *model.ContextBreakdown
}

// 仅取最近成功的会话请求。预览不读取报文、会话正文或凭据，也不调用配额刷新。
func readMetrics(svc *service.StudioService) (*previewMetrics, error) {
	page, err := svc.GetActivityLogs(&model.ActivityQuery{Page: 1, PageSize: 1, OnlyAiChat: true, Statuses: []string{"success"}})
	if err != nil || page == nil || len(page.Items) == 0 {
		return nil, err
	}
	row := page.Items[0]
	var identity model.ActivityModelIdentity
	if row.ModelIdentityJSON != nil {
		_ = json.Unmarshal([]byte(*row.ModelIdentityJSON), &identity)
	}
	var extra struct {
		Cost       *float64                `json:"cost_usd"`
		LowerBound bool                    `json:"cost_lower_bound"`
		Context    *model.ContextBreakdown `json:"context_breakdown"`
	}
	if row.ExtraMetadataJSON != nil {
		_ = json.Unmarshal([]byte(*row.ExtraMetadataJSON), &extra)
	}
	v := &previewMetrics{
		stamp:     time.UnixMilli(row.Timestamp).Local().Format("2006-01-02 15:04:05"),
		modelName: model.FirstNonEmptyTrimmed(identity.DetailedDisplayName(), model.StringOrEmpty(row.ModelID)),
		email:     model.StringOrEmpty(row.RoutedAccountEmail),
		input:     row.InputTokens, output: row.OutputTokens, total: row.TotalTokens, cache: row.CacheReadTokens,
		first: row.FirstTokenMs, duration: row.DurationMs, speed: row.TokensPerSecond,
		cost: extra.Cost, lowerBound: extra.LowerBound, context: extra.Context,
	}
	if v.first == nil || *v.first <= 0 {
		v.first = row.FirstTextMs
	}
	if !row.IsOfficialPassthrough {
		v.email = ""
		return v, nil
	}
	if v.email == "" {
		v.email = model.StringOrEmpty(row.HostAccountEmail)
	}
	accountID := model.StringOrEmpty(row.RoutedAccountID)
	if accountID == "" && v.email == "" {
		return v, nil
	}
	for id, snapshot := range svc.GetQuotas() {
		if (accountID != "" && id != accountID) || (accountID == "" && !strings.EqualFold(v.email, snapshot.Email)) {
			continue
		}
		if snapshot.IsError || snapshot.IsForbidden {
			break
		}
		if v.email == "" {
			v.email = snapshot.Email
		}
		v.quota = quotaWindows(&snapshot)
		break
	}
	return v, nil
}

func quotaWindows(snapshot *model.AccountQuotaSnapshot) map[string][]model.ModelQuotaInfo {
	return map[string][]model.ModelQuotaInfo{
		"gemini": service.ControlQuotaWindows(snapshot, "gemini"),
		"claude": service.ControlQuotaWindows(snapshot, "claude"),
	}
}

func (c *controller) previewDialog(panel ui.Element, cfg model.ComposerHUDConfig) {
	panel.Style(s.Width(790), s.Height(s.Percent(90)), s.MaxHeight(680))
	c.dialogTitle(panel, c.T("composerHudPreviewBadge"), c.T("composerHudSubtitle"))
	section := ui.NewSignal(0)
	metrics := ui.NewSignal[*previewMetrics](nil)
	data := ui.NewSignal[*sidebarData](nil)
	loading, failed := ui.NewSignal(true), ui.NewSignal(false)
	svc := c.Svc
	load := func() {
		if !cfg.HidePoolQuota {
			c.loadSidebar(data)
		}
		var v *previewMetrics
		c.Load("composer.metrics", func() error {
			var err error
			v, err = readMetrics(svc)
			return err
		}, func(err error) {
			metrics.Set(v)
			failed.Set(err != nil)
			loading.Set(false)
		})
	}
	load()
	c.previewSections(panel, section)
	body := scroll(func() {
		ui.Dynamic(func() {
			focus := section.Get()
			if focus == 4 {
				return
			}
			switch {
			case loading.Get():
				kit.Muted(c.T("commonLoading"))
			case failed.Get():
				kit.Muted(c.T("activityLoadFailed"))
			case metrics.Get() == nil:
				kit.Empty(c.T("activityEmpty"), c.T("activityEmptyDesc"))
			default:
				c.metricRows(focus, metrics.Get())
			}
			if focus == 0 {
				rule()
			}
		})
		if !cfg.HidePoolQuota {
			v := cfg.EffectivePoolSidebar()
			expanded := ui.NewSignal(v.Expanded)
			ui.Dynamic(func() {
				if section.Get() == 0 || section.Get() == 1 {
					side := v
					side.Expanded = expanded.Get()
					kit.Muted(c.T("composerHudPoolSidebarShort"))
					c.sidebarPreview(side, data.Get(), func() { expanded.Set(!expanded.Peek()) })
				}
			})
		}
		c.polishPreview(section, cfg)
	}).Style(kit.TabMotion(section.Get))
	ui.Watch(section.Get, func(_, _ int) { body.ScrollTo(0, 0) })
	ui.Row().Style(kit.DialogActions).Children(func() {
		kit.DialogQuietButton(c.T("navActivity"), "activity", func() { c.dismiss(); c.Navigate("activity") })
		kit.DialogQuietButton(c.T("commonRefresh"), "refresh-cw", func() { loading.Set(true); load() }).Disabled(loading)
		kit.Spacer()
		kit.DialogOutlineButton(c.T("commonClose"), "", c.dismiss)
	})
}

func (c *controller) previewSections(panel ui.Element, section *ui.Signal[int]) {
	labels := []string{c.T("composerHudPreviewSpotAll"), c.T("composerHudPreviewSpotQuota"), c.T("composerHudPreviewSpotUsage"), c.T("composerHudPreviewSpotPerf"), c.T("composerHudPreviewSpotPolish")}
	title := c.T("composerHudPreviewBadge")
	size := panel.Size()
	ui.Show(func() bool { return size.Get().Width < 660 }, func() {
		current := ui.NewSignal(labels[section.Peek()])
		kit.DialogSelect(current, labels, nil).Label(title).Style(s.Width(s.Fill), s.NoShrink(true)).OnChange(func() {
			section.Set(slices.Index(labels, current.Peek()))
		})
	}, func() {
		bar := kit.Segmented(section, labels...).FillEqually()
		bar.Label(title)
		for i, text := range labels {
			bar.Choice(i).Tooltip(text).Style(s.PaddingX(5))
		}
	})
}

func (c *controller) metricRows(focus int, v *previewMetrics) {
	kit.Toolbar(func() {
		kit.Heading(c.T("composerHudPreviewTopTag"))
		if !c.Private && v.modelName != "" {
			kit.Muted(c.safeText(v.modelName))
		}
		kit.Spacer()
		kit.Muted(c.T("activityDetailTimestamp") + " · " + v.stamp)
	})
	if focus == 0 || focus == 1 {
		kit.Toolbar(func() {
			ui.Text(c.T("composerHudPreviewSpotQuota")).Style(s.FontWeight(s.Semibold))
			if v.email != "" {
				ui.Text(c.safeText(v.email))
			}
			shown := false
			for _, family := range []string{"gemini", "claude"} {
				if label := c.quotaText(v.quota[family]); label != "" {
					shown = true
					statusBadge(c.familyText(family)+" · "+label, s.Palette.Accent)
				}
			}
			if !shown {
				kit.Muted(c.T("accountsPoolNoQuotaSnapshot"))
			}
		})
	}
	if focus == 0 || focus == 2 {
		kit.Toolbar(func() {
			for _, item := range []struct {
				label string
				n     *int
			}{
				{"composerHudPreviewInputLabel", v.input}, {"composerHudPreviewOutputLabel", v.output},
				{"composerHudPreviewCacheLabel", v.cache}, {"composerHudPreviewUsageLabel", v.total},
			} {
				if item.n != nil {
					ui.Text(c.T(item.label) + " " + strconv.Itoa(*item.n))
				}
			}
			cost := c.T("usageCostUnavailable")
			if v.cost != nil {
				key := "usageCostValue"
				if v.lowerBound {
					key = "usageCostLowerBound"
				}
				cost = c.T(key, "cost", fmt.Sprintf("%.4f", *v.cost))
			}
			kit.Muted(c.T("activityCostLabel") + " · " + cost)
		})
	}
	if focus == 0 || focus == 3 {
		kit.Toolbar(func() {
			ui.Text(c.T("composerHudPreviewSpotPerf")).Style(s.FontWeight(s.Semibold))
			if v.first != nil && *v.first > 0 {
				ui.Text(fmt.Sprintf("%s %.2f s", c.T("composerHudPreviewTtftLabel"), float64(*v.first)/1000))
			}
			if v.duration > 0 {
				ui.Text(fmt.Sprintf("%s %.2f s", c.T("composerHudPreviewDurationLabel"), float64(v.duration)/1000))
			}
			if v.speed != nil && *v.speed > 0 {
				ui.Text(fmt.Sprintf("%s %.1f t/s", c.T("composerHudPreviewSpeedLabel"), *v.speed))
			}
			if ctx := v.context; ctx != nil && ctx.ContextLimit > 0 {
				statusBadge(fmt.Sprintf("%d / %d", ctx.TotalTokens, ctx.ContextLimit), s.Palette.Accent)
			}
		})
	}
}

func (c *controller) quotaText(windows []model.ModelQuotaInfo) string {
	var labels []string
	for _, window := range []string{model.QuotaWindowFiveHour, model.QuotaWindowWeekly} {
		remaining := math.Inf(1)
		for _, q := range windows {
			if q.Window != window || q.Disabled || math.IsNaN(q.RemainingFraction) || q.RemainingFraction > 1 {
				continue
			}
			if q.IsExhausted {
				remaining = 0
			} else {
				remaining = min(remaining, max(0, q.RemainingFraction))
			}
		}
		if !math.IsInf(remaining, 1) {
			pct := remaining * 100
			if remaining > 0 && remaining < 1 {
				pct = min(99.99, max(.01, pct))
			}
			labels = append(labels, fmt.Sprintf("%s %.2f%%", c.windowText(window), pct))
		}
	}
	return strings.Join(labels, " · ")
}

func (c *controller) polishPreview(section *ui.Signal[int], cfg model.ComposerHUDConfig) {
	const key = "composer.polish"
	input := ui.NewSignal("")
	result := ui.NewSignal[*model.PromptOptimizeResult](nil)
	busy := func() bool { return c.Busy(key) }
	visible := func() bool { return section.Get() == 0 || section.Get() == 4 }
	ui.Show(visible, func() {
		kit.Heading(c.T("composerHudPreviewSpotPolish"))
		if c.Private {
			kit.Muted(c.T("privacyModeOn"))
			return
		}
		label := c.T("accountsWakePromptLabel")
		ui.TextArea(input).Label(label).Placeholder(c.T("accountsWakePromptPlaceholder")).Style(s.Width(s.Fill), s.Height(90)).Disabled(busy).OnChange(func() { result.Set(nil) }).Scrollbars(false)
		ui.Show(func() bool {
			return sensitive.MatchString(input.Get()) || sensitive.MatchString(cfg.OptimizeCustomPrompt)
		}, func() { kit.Muted(c.T("commonHideSecret")) })
		kit.Toolbar(func() {
			ui.Text(func() string {
				return fmt.Sprintf("%d / %d · %d / %d B", utf8.RuneCountInString(input.Get()), model.PromptOptimizeMaxRunes, len(input.Get()), model.PromptOptimizeMaxBytes)
			}).Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			kit.Spacer()
			ui.Show(busy, func() { kit.Spinner().Label(c.T("composerHudHeaderBusy")) })
			ui.PrimaryButton(c.T("composerHudPreviewSpotPolish")).Style(kit.DialogPrimaryStyle).Disabled(func() bool {
				text := strings.TrimSpace(input.Get())
				return busy() || text == "" || sensitive.MatchString(text) || sensitive.MatchString(cfg.OptimizeCustomPrompt) || utf8.RuneCountInString(text) > model.PromptOptimizeMaxRunes || len(text) > model.PromptOptimizeMaxBytes
			}).OnClick(func() {
				req := model.PromptOptimizeRequest{Text: input.Peek(), ModelID: cfg.OptimizeModel, Style: cfg.OptimizeStyle}
				_, labels := c.modelLabels(c.models.Peek(), false)
				name := labels[cfg.OptimizeModel]
				if name == "" {
					message := c.T("composerHudOptimizeModelNoDefault")
					if cfg.OptimizeModel != "" {
						message = c.T("composerHudOptimizeModelUnavailable", "model", c.safeText(cfg.OptimizeModel))
					}
					c.Toast(message)
					return
				}
				svc, empty := c.Svc, c.T("ipcOptimizeEmpty")
				c.Confirm(c.T("activityContextPromptOptimizeDesc"), c.T("activityEndpointGenerationDesc")+" · "+name+"\n"+c.T("activityPromptOptimizeResultHint"), func() {
					result.Set(nil)
					var out *model.PromptOptimizeResult
					c.Do(key, func() error {
						var err error
						out, err = svc.OptimizePrompt(req)
						if err != nil {
							return safeError(err)
						}
						if out != nil && out.Error != "" {
							return safeError(errors.New(out.Error))
						}
						if out == nil || strings.TrimSpace(out.OptimizedText) == "" {
							return errors.New(empty)
						}
						return nil
					}, func() { result.Set(out) })
				})
			})
		})
		ui.Dynamic(func() {
			out := result.Get()
			if out == nil {
				return
			}
			text := c.safeText(out.OptimizedText)
			kit.Toolbar(func() {
				statusBadge(c.T("composerHudPreviewPolishedTag"), s.Palette.Success)
				kit.Muted(fmt.Sprintf("%s · %.2f s", c.safeText(out.ModelID), float64(out.DurationMs)/1000))
				kit.Spacer()
				ui.Button(c.T("commonCopy")).Disabled(sensitive.MatchString(out.OptimizedText)).OnClick(func() { c.copyText(text, "commonCopied") })
			})
			ui.TextArea(ui.NewSignal(text)).Label(c.T("composerHudPreviewPolishedTag")).ReadOnly(true).Style(s.Width(s.Fill), s.Height(108)).Scrollbars(false)
		})
	})
}
