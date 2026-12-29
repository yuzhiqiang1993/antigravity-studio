package accounts

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestSnapshotReusesOnlyUnchangedCards(t *testing.T) {
	_, v := isolatedView(t, false, "zh-CN")
	old := v.data.Peek()
	next := *old
	next.accounts = nil
	first := old.accounts[0]
	input := func() *entry {
		return &entry{AccountInfo: first.AccountInfo, login: first.login, quota: new(*first.quota)}
	}
	if next.prepareEntry(old, input(), false) != first {
		t.Fatal("相同账号未复用卡片")
	}
	change := input()
	change.quota.FetchedAt++
	if next.prepareEntry(old, change, false) == first {
		t.Fatal("忽略了额度快照更新")
	}
	if next.prepareEntry(old, input(), true).inPool {
		t.Fatal("忽略了账号池排除项")
	}
	next.relay.CandidateMinPercent = 80
	if next.prepareEntry(old, input(), false).windows[0].eligible {
		t.Fatal("调整阈值后未重新计算额度窗口")
	}
	next.relay = old.relay
	next.developer = !old.developer
	if next.prepareEntry(old, input(), false) == first {
		t.Fatal("开发者模式变更后必须重建诊断入口")
	}
}

func TestAccountTierAndMissingQuota(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	tt.SetReduceMotion(true)
	d := *v.data.Peek()
	e := *d.accounts[0]
	e.quota, e.windows = nil, [2]windows{}
	e.tier, e.tierLabel = tier(&e)
	e.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Protocol: "http", Port: 7891}
	d.accounts = append([]*entry{&e}, d.accounts[1:]...)
	v.data.Set(&d)
	tt.Advance(time.Second)
	filter := v.T(unknown) + "  1"
	if err := tt.Click(filter); err != nil {
		t.Fatal(err)
	}
	if len(v.visible.Peek()) != 1 || !tt.HasText(v.T("accountsNoQuotaData")) || !tt.HasText("HTTP 7891") {
		t.Fatal("未拉取额度时应保留代理入口，不能用其他账号的额度填充")
	}
	if err := tt.Click(filter); err != nil {
		t.Fatal(err)
	}
	if v.group.Peek() != allTiers || len(v.visible.Peek()) != len(d.accounts) {
		t.Fatal("再次点击已选套餐应回到全部")
	}
	v.data.Set(nil)
	tt.Frame()
	if !tt.HasText(v.T("commonLoading")) || len(v.visible.Peek()) != 0 {
		t.Fatal("等待快照时不应显示上一批卡片")
	}
}

func TestProxyCredentialsFollowOnlyTheirEndpoint(t *testing.T) {
	cfg := model.AccountProxyConfig{Enabled: true, Protocol: "http", Host: "proxy.example.test", Port: 8123, Username: new("stored-user"), Password: new("stored-pass")}
	for name, edit := range map[string]func(*proxyDraft){
		"host":     func(f *proxyDraft) { f.host.Set("new.example.test") },
		"port":     func(f *proxyDraft) { f.port.Set("8124") },
		"protocol": func(f *proxyDraft) { f.protocol.Set("socks5") },
	} {
		t.Run(name, func(t *testing.T) {
			form := newProxyDraft(cfg)
			if initial, reason := form.config(); reason != "" || value(initial.Username) != "stored-user" || value(initial.Password) != "stored-pass" {
				t.Fatal("原地址的认证丢失")
			}
			form.user.Set("partially-edited")
			edit(form)
			form.addressChanged()
			if form.user.Peek() != "" || form.password.Peek() != "" {
				t.Fatal("切换地址后仍保留原认证")
			}
			form.user.Set("fresh-user")
			form.password.Set("fresh-pass")
			if next, reason := form.config(); reason != "" || value(next.Username) != "fresh-user" || value(next.Password) != "fresh-pass" {
				t.Fatal("新地址无法重新填写凭据")
			}
			// 模拟仅更新 signal、未触发控件 OnChange 的路径。
			form = newProxyDraft(cfg)
			edit(form)
			if next, reason := form.config(); reason != "" || next.Username != nil || next.Password != nil {
				t.Fatal("提交时跨地址复用了凭据")
			}
		})
	}
	if value(cfg.Password) != "stored-pass" || value(cfg.Username) != "stored-user" {
		t.Fatal("编辑草稿修改了保存的配置")
	}
}

func TestNoteUndoWindowAndBrowserCloseConfirmation(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	defaultLabel := v.T("browserSystemDefault")
	v.profiles.Set(browserCounts{managed: 3, running: 2, defaultBrowser: defaultLabel})
	v.browsers.Set(map[string]browserStatus{
		"": {name: defaultLabel, target: model.BrowserLaunchTarget{Mode: model.BrowserTargetSystemDefault}, active: true},
	})
	tt.Frame()
	if err := tt.Click(v.T("browserTopBarCloseAllTooltip", "count", "2")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(v.T("browserCloseAllIncludeDefaultHint", "target", defaultLabel)) {
		t.Fatal("批量关闭确认弹窗缺少默认浏览器提示")
	}
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	// 非托管默认浏览器运行时，单卡点击关闭应触发确认框而非直接静默退出。
	if err := tt.Click(v.T("browserChipCloseTooltip", "target", defaultLabel)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText(v.T("browserCloseAllIncludeDefaultHint", "target", defaultLabel)) {
		t.Fatal("单卡关闭默认浏览器未弹出确认提示")
	}
	if err := tt.Click(v.T("commonCancel")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	v.Post(func() { v.noteUndo("fixture", "one@example.test", "private-note") })
	tt.Frame()
	tt.Advance(4500 * time.Millisecond)
	label := v.T("accountsNoteUndoAction")
	if !tt.HasText(label) {
		t.Fatal("删除后的五秒内缺少撤销")
	}
	if err := tt.Focus(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText(label) {
		t.Fatal("撤销窗口不应因聚焦而无限延期")
	}
}

func TestAccountNavigation(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	var target kit.Destination
	v.Jump = func(_ string, d kit.Destination) { target = d }
	e := v.data.Peek().accounts[0]
	row := model.ActiveSessionNodeState{SessionID: "first", AccountID: e.ID, IsOfficial: true, ExitAlpha: 1, FlowPhase: model.PhaseThinking, ModelName: "Gemini"}
	row.RoutingStrategy = model.StrategyStickySession
	other, foreign, done, round := row, row, row, row
	other.SessionID = "second"
	foreign.SessionID, foreign.AccountID, foreign.AccountEmail = "unknown", "unknown", e.Profile.Email
	done.SessionID, done.IsRetiring = "done", true
	round.SessionID, round.RoutingStrategy = "round", model.StrategyRoundRobin
	v.sessions([]model.ActiveSessionNodeState{foreign, done, round, row, other, row})
	tt.Advance(time.Second)
	if err := tt.Click(v.T("accountsBadgeSessionBound", "count", "2")); err != nil {
		t.Fatal(err)
	}
	if target.SessionID != "first" {
		t.Fatal("应跳到首个仍在处理的粘性会话")
	}
	d := *v.data.Peek()
	d.pool = &model.ComposerHUDPoolQuota{Families: []model.ComposerHUDPoolFamily{{Family: gemini, Members: 6}}}
	v.data.Set(&d)
	tt.Advance(time.Second)
	for _, label := range []string{"Claude  1", v.T("accountsPoolQuotaOverview"), v.T("accountsPoolQuotaViewEstimatesLink")} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	if !target.QuotaValue || target.QuotaFamily != gemini || target.QuotaTier != "" {
		t.Fatal("池浮窗未使用有快照的有效模型族")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatal(u)
	}
}

func TestPoolCapacityDisplay(t *testing.T) {
	for _, tc := range []struct {
		left, total float64
		text        string
	}{
		{275, 550, "275%"}, {.001, 95, "0.01%"}, {23.75, 23.75, "23.75%"}, {2299.6, 2300, "2299%"},
	} {
		w := &model.ComposerHUDPoolWindow{Remaining: tc.left, Capacity: tc.total}
		if got := remainingCapacity(w); got != tc.text {
			t.Errorf("%g/%g 显示为 %s，期望 %s", tc.left, tc.total, got, tc.text)
		}
	}
}

func TestRecheckClockStopsWhenHiddenOrDismissed(t *testing.T) {
	open, watching, checking := ui.NewSignal(true), ui.NewSignal(true), ui.NewSignal(false)
	left := ui.NewSignal(6)
	checks := 0
	tt := ui.NewTester(func() {
		ui.Show(open, func() { watchRecheckClock(watching, checking, left, func() { checks++; checking.Set(true) }) })
	}, 260, 120)
	defer tt.Close()
	tt.Advance(3 * time.Second)
	tt.SetWindowHidden(true)
	tt.Advance(time.Minute)
	if checks != 0 || left.Peek() != 3 {
		t.Fatalf("隐藏后倒计时仍在运行 %d, %d", checks, left.Peek())
	}
	tt.SetWindowHidden(false)
	tt.Advance(15 * time.Second)
	if checks != 1 {
		t.Fatalf("检查期间重复触发 %d", checks)
	}
	left.Set(6)
	checking.Set(false)
	tt.Frame()
	open.Set(false)
	tt.Frame()
	tt.Advance(2 * time.Minute)
	if checks != 1 {
		t.Fatal("弹窗释放后复查仍在继续")
	}
}

// 刻意让重置时刻偏离整分钟，剩余 59 秒仍在倒计时，到期才切换为周桶阻塞。
func TestQuotaResetLabelTracksBucketBoundaries(t *testing.T) {
	const start int64 = 1700000007
	var v *page
	tt := ui.NewTester(func() {
		v = newPage(kit.NewPage(nil, nil, "zh-CN", false, nil))
		v.clock = ui.NewSignal(start)
		bucket := &model.ModelQuotaInfo{RemainingFraction: 1, ResetTimeEpochSeconds: new(start + 61)}
		weekly := &model.ModelQuotaInfo{IsExhausted: true, ResetTimeEpochSeconds: new(start + 121)}
		v.quotaMatrix(&entry{windows: [2]windows{{five: bucket, week: weekly}}}, 0, preferences{})
	}, 600, 200)
	defer tt.Close()
	check := func(offset int64, want string) {
		t.Helper()
		v.clock.Set(start + offset)
		tt.Frame()
		if !tt.HasText(want) {
			t.Fatalf("after %ds: want %q, got %v", offset, want, tt.Texts())
		}
	}
	suffix := v.T("accountsQuotaResetInSuffix")
	check(1, kit.FormatCountdown(v.Page, 60)+suffix)
	check(2, kit.FormatCountdown(v.Page, 59)+suffix)
	check(61, v.T("accountsQuotaWaitWeeklyReset", "countdown", kit.FormatCountdown(v.Page, 60)))
	check(62, v.T("accountsQuotaWaitWeeklyReset", "countdown", kit.FormatCountdown(v.Page, 59)))
	check(121, v.T("accountsQuotaResetSoon"))
}
