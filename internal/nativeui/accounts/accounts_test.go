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
	g, c := familyWindows(snap, gemini, 2), familyWindows(snap, claude, 2)
	if g.week != nil || g.five == nil || g.five.ID != "c" || !g.eligible || c.five != nil || c.week == nil {
		t.Fatal("双池窗口、同 ID 去重、平局重置时间或精确阈值错误")
	}
	if math.Abs(g.urgency(now)-.0201*100*3600/60) > 1e-8 {
		t.Fatal("紧迫分下限未按 60 秒计算")
	}
	week := bucket("gemini-weekly", "weekly", .02, 900)
	snap.Models = []model.ModelQuotaInfo{week}
	if w := familyWindows(snap, gemini, 2); w.eligible || w.week == nil {
		t.Fatal("旧快照周额度等于阈值时应排在不达标组")
	}
	snap.Models[0].RemainingFraction = 1
	snap.Models[0].ResetTimeEpochSeconds = nil
	if !familyWindows(snap, gemini, 2).eligible {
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
		e.windows[0] = familyWindows(q, gemini, 5)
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
		{func() { v.refreshDialog(nil) }, "accountsRefreshConfirmSubmit"},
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
			d.pool = &model.ComposerHUDPoolQuota{Threshold: 5, Families: []model.ComposerHUDPoolFamily{{Family: gemini, Members: 6, Available: 5, FiveHour: &model.ComposerHUDPoolWindow{Remaining: 275, Capacity: 550}}}}
			v.data.Set(&d)
			tt.Advance(time.Second)
			if !strings.Contains(v.poolLabel(d.pool, 0), "50.00%") {
				t.Error("汇总没有按有效容量展示")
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
			if err := tt.Click(v.T("accountsRefreshThisTooltip")); err != nil {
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

func TestDisabledBucketAndResetOrdering(t *testing.T) {
	q := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{{Family: gemini, Buckets: []model.ModelQuotaInfo{
		{ID: "inactive", Window: "weekly", Disabled: true, RemainingFraction: 0},
		{ID: "ok", Window: "weekly", RemainingFraction: .57, ResetTimeIso: new("2030-01-01T00:00:00Z")},
	}}}}
	w := familyWindows(q, gemini, 5)
	if w.week == nil || w.week.ID != "ok" || resetAt(w.week) != 1893456000 || len(q.Groups[0].Buckets) != 2 {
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
