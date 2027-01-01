package accounts

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestRepresentativeWindows(t *testing.T) {
	const now int64 = 1700000000
	bucket := func(id, window string, left float64, sec int64) model.ModelQuotaInfo {
		return model.ModelQuotaInfo{ID: id, Window: window, RemainingFraction: left, Percentage: int(left * 100), ResetTimeEpochSeconds: new(now + sec)}
	}
	snap := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{
		{Family: gemini, Buckets: []model.ModelQuotaInfo{bucket("a", "5h", .42, 500), bucket("b", "5h", .0201, 80)}},
		{ID: gemini, Buckets: []model.ModelQuotaInfo{bucket("a", "5h", .01, 100), bucket("c", "5h", .0201, 50)}},
		{Family: claude, Buckets: []model.ModelQuotaInfo{bucket("weekly", "weekly", .3, 3400)}},
	}}
	g, c := familyWindows(snap, gemini, model.QuotaThresholds{FiveHour: 2, Weekly: 2}), familyWindows(snap, claude, model.QuotaThresholds{FiveHour: 2, Weekly: 2})
	if g.week != nil || g.five == nil || g.five.ID != "c" || !g.eligible || c.five != nil || c.week == nil {
		t.Fatal("双池窗口、同 ID 去重、平局重置时间或精确阈值错误")
	}
	if math.Abs(g.urgency(now)-.0201*100*3600/60) > 1e-8 {
		t.Fatal("紧迫分下限未按 60 秒计算")
	}
	week := bucket("gemini-weekly", "weekly", .02, 900)
	snap.Models = []model.ModelQuotaInfo{week}
	if w := familyWindows(snap, gemini, model.QuotaThresholds{FiveHour: 2, Weekly: 2}); w.eligible || w.week == nil {
		t.Fatal("旧快照周额度等于阈值时应排在不达标组")
	}
	snap.Models[0].RemainingFraction = 1
	snap.Models[0].ResetTimeEpochSeconds = nil
	if !familyWindows(snap, gemini, model.QuotaThresholds{FiveHour: 2, Weekly: 2}).eligible {
		t.Fatal("满额未下发重置时间仍有效")
	}
}

func TestLoginAndRestartEvidence(t *testing.T) {
	email := "First@example.test"
	hosts := []model.HostDetailedStatus{{Type: "ide", IsRunning: true, ActiveEmail: &email}, {Type: "extension", IsRunning: true, ActiveEmail: &email}, {Type: "vscode", IsRunning: false}}
	result := currentLogins(map[string]string{"ide": "", "app_cli": "old@example.test"}, hosts)
	if len(result) != 1 || result[norm(email)] != model.HostDisplayName(model.HostTypeVSCode) {
		t.Fatal("明确退出的登录态被旧缓存覆盖")
	}
	scan := scanHosts(hosts)
	if !scan.uncertain || scan.running["vscode"] || !scan.running["ide"] {
		t.Fatal("别名冲突时不得自动重启")
	}
}

func TestCredentialPreview(t *testing.T) {
	inputs := []string{`{"type":"antigravity","refresh_token":"sample-a"}`, `{"accounts":[{"platform":"antigravity","type":"oauth","credentials":{"refresh_token":"sample-b"},"notes":"work"}]}`}
	items, err := parseInputs(append(inputs, inputs[0]))
	if err != nil || len(items) != 2 || items[1].Note != "work" {
		t.Fatal("导入预览未能跨格式去重或保留备注")
	}
	if bad, err := parseInputs(append(inputs, `{"access_token":"invalid"}`)); err == nil || len(bad) != 0 {
		t.Fatal("无效凭据不得被部分放行")
	}
}

func isolatedView(t *testing.T, private bool, lang string) (*ui.Tester, *page) {
	t.Helper()
	var v *page
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.FontSize(13)).Children(func() {
			v = newPage(kit.NewPage(nil, nil, lang, private, func(string) {}))
			v.render()
		})
	}, 1080, 700)
	t.Cleanup(tt.Close)
	d := &snapshot{claudeCount: 1, exportable: 6, tags: []string{"secret-tag"}, tagCounts: map[string]int{"secret-tag": 6}, relay: model.DefaultAccountPoolRelayConfig(), refresh: refreshConfig{true, true, 60, 1800}}
	for i := 0; i < 6; i++ {
		q := &model.AccountQuotaSnapshot{Tier: model.TierPro, FetchedAt: time.Now().UnixMilli(), Groups: []model.QuotaGroup{{Family: gemini, Buckets: []model.ModelQuotaInfo{{ID: "primary", Window: "5h", RemainingFraction: .721, Percentage: 72, ResetTimeEpochSeconds: new(time.Now().Unix() + 3600)}}}}}
		e := &entry{AccountInfo: model.AccountInfo{ID: fmt.Sprint(i), Profile: model.AccountProfile{Email: fmt.Sprintf("account-long-address-%d@example.test", i)}, HasUsableCredential: true, CustomNote: new("private-note"), Tags: d.tags}, quota: q, hasClaude: i == 0, inPool: true}
		e.windows[0] = familyWindows(q, gemini, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
		if i == 0 {
			e.login = "VS Code"
			e.windows[1] = windows{week: &model.ModelQuotaInfo{RemainingFraction: .31, Window: "weekly"}}
		}
		e.tier, e.tierLabel = tier(e)
		d.accounts = append(d.accounts, e)
	}
	v.data.Set(d)
	tt.Advance(time.Second)
	return tt, v
}

func TestNativeGridPrivacyAndFilters(t *testing.T) {
	tt, v := isolatedView(t, true, "zh-CN")
	texts := strings.Join(tt.Texts(), "\n")
	for _, raw := range []string{"account-long-address", "secret-tag", "private-note"} {
		if strings.Contains(texts, raw) {
			t.Fatal("隐私模式暴露账号信息")
		}
	}
	if !tt.HasText("72.10%") || !tt.HasText(v.T("accountsHostBadgeCurrent")) {
		t.Fatalf("卡片未渲染 %q", tt.Texts())
	}
	if err := tt.Click("Claude  1"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("31.00%") || tt.HasText("72.10%") {
		t.Fatal("页签切换后仍显示上个池的额度")
	}
	if err := tt.Focus(v.T("accountsSearchPlaceholder")); err != nil {
		t.Fatal(err)
	}
	tt.Type("does-not-exist")
	if !tt.HasText(v.T("accountsNoMatchingAccounts")) {
		t.Fatal("筛选空状态未显示")
	}
	if err := tt.Click(v.T("accountsTierClearFilters")); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("31.00%") {
		t.Fatal("未恢复筛选结果")
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("未绑定的响应式读取 %v", u)
	}
}

func TestDisabledAccountCardAndFilter(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	old := v.data.Peek()
	next := *old
	next.accounts = nil
	first := *old.accounts[0]
	first.Disabled = true
	e := next.prepareEntry(old, &first, false)
	next.accounts = append([]*entry{e}, old.accounts[1:]...)
	v.data.Set(&next)
	tt.Advance(time.Second)
	counts := tierCounts(&next, 0)
	if counts[allTiers] != 6 || counts[poolTier] != 5 || counts[disabledKey] != 1 || counts[unavailable] != 0 {
		t.Fatalf("禁用筛选统计错误 %v", counts)
	}
	if err := tt.Click(v.T(disabledKey) + "  1"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if len(v.visible.Peek()) != 1 || !tt.HasText(v.T("accountsHostBadgeCurrent")) || !tt.HasText("72.10%") {
		t.Fatal("禁用账号丢失宿主标识或额度快照")
	}
	if err := tt.RightClick(v.Mask(e.Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText(v.T("accountsDisabledEnable")) {
		t.Fatal("禁用卡片缺少启用入口")
	}
}

func TestNativeDialogs(t *testing.T) {
	tt, v := isolatedView(t, false, "en-US")
	e := v.data.Peek().accounts[0]
	for _, test := range []struct {
		open   func()
		action string
	}{
		{func() { v.authorize(nil, true) }, "accountsAddPasteClipboard"},
		{func() { v.authorize(e, false) }, "accountsAddOpenBrowser"},
		{func() { v.export(false) }, "accountsExportSaveAction"},
		{func() { v.refreshAllDialog() }, "accountsRefreshConfirmSubmit"},
		{v.refreshSettings, "commonSave"},
		{func() { v.editTags(e) }, "commonSave"},
		{func() { v.proxy(e) }, "commonSave"},
		{func() { v.jobDialog(false) }, "accountsWakeStartBtn"},
		{func() { v.jobDialog(true) }, "claudeScreeningStart"},
		{func() { v.details(e, 0) }, "accountsAnomalyRefreshAccount"},
		{func() {
			restricted := *e
			restricted.issue = "accountsBadgeRestricted"
			restricted.quota = &model.AccountQuotaSnapshot{IsForbidden: true, IneligibleReason: "VALIDATION_REQUIRED", ValidationURL: "https://accounts.google.com/v3/signin/challenge"}
			v.anomalyDialog(&restricted)
		}, "accountsAnomalyWatchUnlockAction"},
		{func() { v.binding(e) }, "browserAccountActionSaveBind"},
		{func() { v.resetRT(e) }, "accountsResetRTConfirmBtn"},
	} {
		test.open()
		tt.Advance(time.Second)
		box, ok := tt.Find(v.T(test.action))
		if !ok || box.H < 10 || box.W < 10 {
			t.Errorf("%s 操作不可见 %+v", test.action, box)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		if v.dialog.Peek() != nil {
			t.Fatalf("%s 关闭后未释放", test.action)
		}
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("未绑定的响应式读取 %v", u)
	}
}

func TestPoolAndActionLayout(t *testing.T) {
	for _, lang := range model.StudioLanguages() {
		t.Run(lang, func(t *testing.T) {
			tt, v := isolatedView(t, false, lang)
			d := *v.data.Peek()
			d.relay.SetQuotaThresholds(10, 2)
			d.pool = &model.ComposerHUDPoolQuota{Threshold: 5, Families: []model.ComposerHUDPoolFamily{{Family: gemini, Members: 6, Available: 5, FiveHour: &model.ComposerHUDPoolWindow{Remaining: 275, Capacity: 550}}}}
			v.data.Set(&d)
			tt.Advance(time.Second)
			if !strings.Contains(v.poolLabel(d.pool, 0), "50.00%") {
				t.Error("汇总没有按有效容量展示")
			}
			thresholdLabel := v.T("accountsPoolThresholdPrefix") + " " + v.T("accountsPoolThresholdPair", "five", "10", "weekly", "2")
			if box, ok := tt.Find(thresholdLabel); !ok || box.X < 0 || box.X+box.W > 1081 {
				t.Errorf("双窗口阈值快捷入口越界 %+v", box)
			}
			for _, key := range []string{"accountsPoolQuotaOverview", "accountsAddAccountButton", "accountsSwitchDialogTitle", "accountsRefreshThisTooltip", "accountsCardViewButton"} {
				box, ok := tt.Find(v.T(key))
				if !ok || box.W < 18 || box.H < 18 || box.X < 0 || box.X+box.W > 1081 || box.Y+box.H > 700 {
					t.Errorf("%s 控件布局异常 %+v", key, box)
				}
			}
			if err := tt.Click(v.T("accountsPoolQuotaOverview")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if !tt.HasText("50.00%") {
				t.Error("额度汇总弹窗未显示")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(time.Second)
			if err := tt.Click(v.T("accountsRefreshQuotaButton")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if err := tt.Click(v.T("accountsRefreshConfirmCheckOption")); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click(v.T("commonCancel")); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			if u := tt.Untracked(); len(u) != 0 {
				t.Fatalf("未绑定读取 %v", u)
			}
		})
	}
}

func TestImportPastePrivacy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tt, v := isolatedView(t, true, "zh-CN")
		// 只运行本地解析。零值服务用于托管任务，测试不会执行确认导入。
		v.Svc = &service.StudioService{}
		v.authorize(nil, true)
		tt.Frame()
		if err := tt.Focus(v.T("accountsAddTokenPlaceholder")); err != nil {
			t.Fatal(err)
		}
		tt.SetClipboard("[\n{\"refresh_token\":\"sample-first\",\"email\":\"sample-first@example.test\"},\n{\"refresh_token\":\"sample-second\"}]")
		tt.Key(ui.Cmd, ui.KeyV)
		synctest.Wait()
		tt.Frame()
		if !tt.HasText(v.T("accountsAddRecognized", "count", "2")) || strings.Contains(strings.Join(tt.Texts(), " "), "sample-") {
			t.Fatal("多行粘贴没有正确识别或泄露了输入")
		}
		if err := tt.Click("#2"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(v.T("accountsAddConfirmSelection", "count", "1")) {
			t.Fatal("预览数量未随勾选更新")
		}
		if err := tt.Click(v.T("commonClearInput")); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(v.T("accountsAddPasteClipboard")) {
			t.Fatal("预览未清除")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
	})
}

func TestImportRTMultilineLiveCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tt, v := isolatedView(t, false, "zh-CN")
		v.authorize(nil, true)
		tt.Frame()
		if !tt.HasText(v.T("accountsAddTabTokenImport")) || !tt.HasText(v.T("accountsImportPasteTitle")) {
			t.Fatal("缺少导入 RT 标题或粘贴区")
		}
		tt.SetClipboard("1//0gfirst-sample-token-0001\n1//0gsecond-sample-token-0002")
		if err := tt.Click(v.T("accountsAddPasteClipboard")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText(v.T("accountsImportLiveCount", "count", "2")) {
			t.Fatalf("未实时识别 2 条 RT: %v", tt.Texts())
		}
		if err := tt.Click(v.T("accountsAddSubmit") + " (2)"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		tt.Frame()
		if tt.HasText(v.T("accountsAddRecognized", "count", "2")) {
			t.Fatalf("非隐私模式粘贴纯 RT 应直接导入，不应多停留在预览确认页: %v", tt.Texts())
		}
		if u := tt.Untracked(); len(u) != 0 {
			t.Fatalf("未绑定的响应式读取 %v", u)
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
	})
}

func TestDisabledBucketAndResetOrdering(t *testing.T) {
	q := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{{Family: gemini, Buckets: []model.ModelQuotaInfo{
		{ID: "inactive", Window: "weekly", Disabled: true, RemainingFraction: 0},
		{ID: "ok", Window: "weekly", RemainingFraction: .57, ResetTimeIso: new("2030-01-01T00:00:00Z")},
	}}}}
	w := familyWindows(q, gemini, model.QuotaThresholds{FiveHour: 5, Weekly: 5})
	if w.week == nil || w.week.ID != "ok" || w.week.ResetUnix() != 1893456000 || len(q.Groups[0].Buckets) != 2 {
		t.Fatal("显示应排除禁用桶并保留输入快照")
	}
	withReset := &entry{AccountInfo: model.AccountInfo{ID: "known"}, windows: [2]windows{w}}
	missing := &entry{AccountInfo: model.AccountInfo{ID: "missing"}}
	login := &entry{AccountInfo: model.AccountInfo{ID: "login"}, login: "VS Code", tier: unavailable}
	for _, desc := range []bool{true, false} {
		f := filters{by: weekReset, group: allTiers, desc: desc}
		out := f.visible(&snapshot{accounts: []*entry{missing, withReset, login}}, 1700000000)
		if out[0] != login || out[1] != withReset || out[2] != missing {
			t.Fatal("切换升降序不得让无时间的账号提前或挤掉当前登录")
		}
	}
}

func TestCardMenuLayoutAndActions(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	d := v.data.Peek()
	if d == nil || len(d.accounts) == 0 {
		t.Fatal("缺少测试账号")
	}
	target := d.accounts[0]
	v.browsers.Set(map[string]browserStatus{
		target.ID: {name: "profile-main", browser: "Google Chrome", running: "prof-1"},
	})
	tt.Advance(time.Second)

	if err := tt.RightClick(v.Mask(target.Profile.Email)); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)

	findBox := func(key string) ui.Rect {
		t.Helper()
		b, ok := tt.Find(v.T(key))
		if !ok || b.W < 40 || b.H < 20 {
			t.Fatalf("菜单项 %s 未正常渲染: ok=%v box=%+v", key, ok, b)
		}
		return b
	}
	findBox("accountsBrowserReauth")
	findBox("accountsDisabledDisable")
	findBox("accountsResetRTAction")
	pinBox := findBox("accountsPinAccount")
	browserBox := findBox("browserActionOpenBrowser")
	findBox("browserActionCloseBrowser")
	availBox := findBox("accountsCheckAvailabilityMenuLabel")
	wakeBox := findBox("accountsWakeMenuLabel")
	findBox("accountsDeleteThisTooltip")

	if diff := pinBox.X - availBox.X; diff < -1 || diff > 1 {
		t.Errorf("左列上下锚线未对齐: pin.X=%.1f avail.X=%.1f", pinBox.X, availBox.X)
	}
	if diff := browserBox.X - wakeBox.X; diff < -1 || diff > 1 {
		t.Errorf("右列上下锚线未对齐: browser.X=%.1f wake.X=%.1f", browserBox.X, wakeBox.X)
	}
	// 矮窗口（700px）中段滚动后仍可点击底部诊断操作。
	tt.Scroll(ui.Point{X: availBox.X + availBox.W/2, Y: availBox.Y + availBox.H/2}, 0, 120)
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click(v.T("accountsAnomalyViewDetails")); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if v.dialog.Peek() == nil || !tt.HasText(v.T("accountsAnomalyRefreshAccount")) {
		t.Fatal("点击查看详情未打开额度诊断弹窗")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("未绑定的响应式读取 %v", u)
	}
}

func TestActivePromotionHoldHoverFreezeAndGlide(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	// 制造第 0 张（宿主）与第 1 张卡片不同的内容高度，顺带校验 Grid 同行等高撑齐。
	d := *v.data.Peek()
	d.accounts = append([]*entry(nil), d.accounts...)
	tall := *d.accounts[1]
	tall.ProxyConfig = &model.AccountProxyConfig{Enabled: true, Protocol: "http", Port: 7890}
	d.accounts[1] = &tall
	v.data.Set(&d)
	tt.Advance(500 * time.Millisecond)

	cardBox := func(id string) ui.Rect {
		t.Helper()
		email := fmt.Sprintf("account-long-address-%s@example.test", id)
		b, ok := tt.Find(email)
		if !ok {
			t.Fatalf("未找到卡片 %s", email)
		}
		return b
	}
	host0 := cardBox("0")
	slot1 := cardBox("1")
	before4 := cardBox("4")
	if math.Abs(float64(host0.H-slot1.H)) > 1 || host0.H < 120 {
		t.Fatalf("同行高矮卡片未等高对齐: host=%.1f tall=%.1f", host0.H, slot1.H)
	}
	if before4.Y <= slot1.Y+20 {
		t.Fatalf("预期卡片 4 初始位于第二行: slot1=%+v card4=%+v", slot1, before4)
	}

	// 1. 第 4、5 号账号先后进入活跃，按首次上浮 FIFO 排在宿主 0 号之后。
	mkSession := func(id string) model.ActiveSessionNodeState {
		return model.ActiveSessionNodeState{
			RequestID: "req-" + id, SessionID: "sess-" + id, AccountID: id,
			IsOfficial: true, ExitAlpha: 1, FlowPhase: model.PhaseThinking, ModelName: "gemini-2.5-pro",
		}
	}
	v.sessions([]model.ActiveSessionNodeState{mkSession("4")})
	tt.Advance(200 * time.Millisecond) // 跨越 120ms 合并节流，进入 380ms 滑行中途
	mid4 := cardBox("4")
	if !(mid4.Y < before4.Y-5 && mid4.Y > slot1.Y+5) {
		t.Fatalf("活跃卡片未执行平滑滑行位移: before=%.1f mid=%.1f target=%.1f", before4.Y, mid4.Y, slot1.Y)
	}
	tt.Advance(450 * time.Millisecond)
	after4 := cardBox("4")
	if math.Abs(float64(after4.X-slot1.X)) > 2 || math.Abs(float64(after4.Y-slot1.Y)) > 2 {
		t.Fatalf("活跃卡片 4 未落位至宿主后首位: got=%+v want=%+v", after4, slot1)
	}

	// 并发第 5 号活跃应排在 4 号之后（FIFO 不互换），宿主 0 号始终首位。
	v.sessions([]model.ActiveSessionNodeState{mkSession("4"), mkSession("5")})
	tt.Advance(600 * time.Millisecond)
	ids := func(rows []*entry) string {
		out := make([]string, len(rows))
		for i, e := range rows {
			out[i] = e.ID
		}
		return strings.Join(out, ",")
	}
	if got := ids(v.ordered.Peek()); got != "0,4,5,1,2,3" {
		t.Fatalf("并发活跃 FIFO 排位错误: got=%s want=0,4,5,1,2,3", got)
	}

	// 2. 请求全部释放后进入 10s 热滞留：5s 内仍保持在活跃区不掉回。
	v.sessions(nil)
	tt.Advance(5 * time.Second)
	if got := ids(v.ordered.Peek()); got != "0,4,5,1,2,3" {
		t.Fatalf("10s 热滞留未生效，5s 时提前退回: got=%s", got)
	}

	// 3. 滞留第 5s 时 4 号再次活跃，原地保留序号；5 号继续走到第 10s。
	// 同时鼠标悬停在网格上，冻结 5 号退回，避免误点。
	v.sessions([]model.ActiveSessionNodeState{mkSession("4")})
	v.gridHovered.Set(true)
	tt.Advance(8 * time.Second)
	if got := ids(v.ordered.Peek()); got != "0,4,5,1,2,3" {
		t.Fatalf("网格悬停冻结未生效: got=%s", got)
	}

	// 4. 鼠标离开网格，已过期的 5 号立即结算退回，4 号仍在活跃留在宿主后首位。
	v.gridHovered.Set(false)
	tt.Advance(600 * time.Millisecond)
	if got := ids(v.ordered.Peek()); got != "0,4,1,2,3,5" {
		t.Fatalf("解除悬停后未按预期结算归位: got=%s want=0,4,1,2,3,5", got)
	}

	// 5. 释放 4 号，超过 10s 后平滑退回原位。
	v.sessions(nil)
	tt.Advance(11 * time.Second)
	if got := ids(v.ordered.Peek()); got != "0,1,2,3,4,5" {
		t.Fatalf("10s 热滞留到期后未归位: got=%s want=0,1,2,3,4,5", got)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Fatalf("未绑定的响应式读取 %v", u)
	}
}

func TestReducedMotionKeepsHoveredAccountInPlace(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	tt.SetReduceMotion(true)
	v.gridHovered.Set(true)
	v.sessions([]model.ActiveSessionNodeState{{
		RequestID: "req", AccountID: "4", IsOfficial: true, ExitAlpha: 1,
		FlowPhase: model.PhaseThinking, ModelName: "gemini-2.5-pro",
	}})
	tt.Advance(time.Second)
	if v.visible.Peek()[1].ID != "4" || v.ordered.Peek()[1].ID != "1" {
		t.Fatal("减少动态效果时，自动重排仍应避开鼠标悬停的卡片")
	}
	// 位置冻结期间，同一账号的数据仍要更新。
	d := *v.data.Peek()
	d.accounts = append([]*entry(nil), d.accounts...)
	updated := *d.accounts[4]
	updated.CustomNote = new("updated")
	d.accounts[4] = &updated
	v.data.Set(&d)
	tt.Frame()
	if v.ordered.Peek()[4] != &updated {
		t.Fatal("悬停期间丢失卡片更新")
	}
	v.gridHovered.Set(false)
	tt.Frame()
	if v.ordered.Peek()[1] != &updated {
		t.Fatal("鼠标离开后未立即落位")
	}
	v.gridHovered.Set(true)
	v.query.Set("address-3")
	tt.Frame()
	if rows := v.ordered.Peek(); len(rows) != 1 || rows[0].ID != "3" {
		t.Fatal("主动筛选被悬停拦截")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestMergeSwitchRestartHosts(t *testing.T) {
	// 首次运行 App 并勾选 App -> 记住 app。
	got := mergeSwitchRestartHosts(nil, map[string]bool{model.HostTypeApp: true}, map[string]bool{model.HostTypeApp: true})
	if strings.Join(got, ",") != "app" {
		t.Fatalf("首次记忆错误: got=%v", got)
	}
	// IDE 这次未运行，仅运行 App 并保持勾选 -> 保留原 ide 记忆，不误删。
	got = mergeSwitchRestartHosts([]string{model.HostTypeIDE, model.HostTypeApp}, map[string]bool{model.HostTypeApp: true}, map[string]bool{model.HostTypeApp: true})
	if strings.Join(got, ",") != "ide,app" {
		t.Fatalf("未运行端记忆被误删: got=%v", got)
	}
	// App 运行中且用户显式取消勾选 -> 移除 app，仍保留未运行的 ide。
	got = mergeSwitchRestartHosts([]string{model.HostTypeIDE, model.HostTypeApp}, map[string]bool{model.HostTypeApp: true}, map[string]bool{model.HostTypeApp: false})
	if strings.Join(got, ",") != "ide" {
		t.Fatalf("取消勾选未生效: got=%v", got)
	}
}

func TestSingleRefreshAndSwitchDirectFlow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tt, v := isolatedView(t, false, "zh-CN")
		// 1. 点击账号卡片刷新图标应直接原地触发刷新，不弹确认窗。
		if err := tt.Click(v.T("accountsRefreshThisTooltip")); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if v.dialog.Peek() != nil {
			t.Fatal("单号刷新不应再弹出确认窗")
		}
		synctest.Wait()
		tt.Frame()
		// 1b. 检测服务可用性也应直接开始，不再弹二次确认窗。
		v.check(v.data.Peek().accounts[0])
		tt.Frame()
		if v.dialog.Peek() != nil || tt.HasText(v.T("commonConfirm")) {
			t.Fatal("检测服务可用性不应再弹出确认框")
		}
		synctest.Wait()
		tt.Frame()
		// 2. 切号弹窗应自动预勾选已记住的运行中宿主，并在弹窗内展示重启提示、无需二层确认框。
		v.Prefs.SwitchRestartHosts = []string{model.HostTypeApp}
		e := v.data.Peek().accounts[0]
		scan := &hostScan{running: map[string]bool{model.HostTypeApp: true}}
		v.openDialog(sheetOptions{title: v.T("accountsSwitchDialogTitle"), icon: "repeat", width: 500}, func(d *sheet) {
			d.restartOptionsWithScan(e, scan)
		})
		tt.Frame()
		if !tt.Checked(model.HostDisplayName(model.HostTypeApp)) {
			t.Fatal("已记住的运行中宿主未自动预勾选")
		}
		if !tt.HasText(v.T("accountsSwitchAutoRestartNotice")) || !tt.HasText(v.T("accountsSwitchConfirmRestart")) {
			t.Fatal("勾选重启应用后应在当前弹窗直接显示保存提示与切换并重启按钮")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
	})
}

func TestShouldPreviewImport(t *testing.T) {
	tokenOnly := []importItem{{Token: "1//a"}, {Token: "1//b"}}
	withEmail := []importItem{{Token: "1//a", Email: "a@example.com"}, {Token: "1//b", Email: "b@example.com"}}
	singleEmail := []importItem{{Token: "1//a", Email: "a@example.com"}}

	if shouldPreviewImport(tokenOnly, false, false) {
		t.Fatal("非隐私模式粘贴纯 RT 应直接导入")
	}
	if shouldPreviewImport(withEmail, false, false) {
		t.Fatal("非隐私模式粘贴明文内容应直接导入")
	}
	if shouldPreviewImport(singleEmail, true, false) {
		t.Fatal("文件解析单条账号应直接导入")
	}
	if shouldPreviewImport(tokenOnly, true, false) {
		t.Fatal("文件解析多条纯 RT 无法按邮箱区分，应直接导入")
	}
	if !shouldPreviewImport(withEmail, true, false) {
		t.Fatal("文件解析多条含邮箱账号应保留勾选预览页")
	}
	if !shouldPreviewImport(tokenOnly, false, true) {
		t.Fatal("隐私模式不可见内容应保留预览确认页")
	}
}
