package relay

import (
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestRelaySelectionAndWindows(t *testing.T) {
	acc := model.AccountInfo{ID: "active", IsActive: true, HasUsableCredential: true, HasRefreshToken: true}
	q := &model.AccountQuotaSnapshot{Groups: []model.QuotaGroup{
		{Family: "gemini", Buckets: []model.ModelQuotaInfo{
			{ID: "window", Window: "5h", RemainingFraction: 0.021, Percentage: 2},
			{ID: "secondary", Window: "5h", RemainingFraction: 0.5, ResetTimeEpochSeconds: new(int64(105))},
		}},
		{Family: "claude", Buckets: []model.ModelQuotaInfo{{ID: "weekly", Window: "weekly", RemainingFraction: 0.97}}},
	}}
	g, c := quotaFor(q, "gemini", 100), quotaFor(q, "claude", 100)
	if g.week != nil || g.activeUntil != 105 || g.lowest().RemainingFraction != 0.021 || c.five != nil || c.activeUntil != 0 {
		t.Fatal("额度展示混用了窗口或精度")
	}
	rows := []member{makeMember(acc, q), {id: "invalid", issue: "accountsBadgeExpired"}}
	if result := selection(rows, nil); result.blocked != "" || result.selected != 1 {
		t.Fatal("主账号不能代替宿主身份")
	}
	acc.Disabled = true
	disabled := makeMember(acc, q)
	if disabled.issue != "accountsDisabled" || disabled.group == "accountsTierGroupUnavailable" || selection([]member{disabled}, nil).selectable != 0 {
		t.Fatal("禁用号不能入池或计为异常")
	}
	rows[0].host = true
	if result := selection(rows, nil); result.blocked != "accountsRelayHostOnlyPoolTooltip" {
		t.Fatal("未阻止仅宿主入池")
	}
	o := wakeOptions{gemini: ui.NewSignal(false), claude: ui.NewSignal(true)}
	if !o.inactive(member{hasQuota: true, hasClaude: true, claude: c}, 100) || o.inactive(member{hasQuota: true, hasClaude: false}, 100) {
		t.Fatal("未激活窗口筛选混入无权限账号")
	}
}

func testPage(t *testing.T, private bool) (*page, *ui.Tester) {
	t.Helper()
	var v *page
	tt := ui.NewTester(func() {
		v = newPage(kit.NewPage(nil, nil, "zh-CN", private, func(string) {}))
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12), s.FontSize(13)).Children(v.render)
	}, 1080, 700)
	t.Cleanup(tt.Close)
	cfg := model.DefaultAccountPoolRelayConfig()
	cfg.CandidateMinPercent = 2
	cfg.RateLimitCooldownSeconds = 45
	cfg.ExcludedAccountIDs = []string{"absent"}
	live := &snapshot{settings: settings{cfg, 7}, family: "gemini", standby: "backup"}
	for _, id := range []string{"primary", "backup", "expired"} {
		m := makeMember(model.AccountInfo{ID: id, Profile: model.AccountProfile{Email: id + "@example.invalid"}, HasUsableCredential: id != "expired", CustomNote: new("local note"), Tags: []string{"hidden tag"}}, nil)
		m.host = id == "primary"
		live.members = append(live.members, m)
	}
	v.accept(live)
	v.screen.models.Set([]screenModel{{"m1", "Model 1", ui.NewSignal(true)}, {"m2", "Model 2", ui.NewSignal(true)}})
	v.screen.result.Set(&screenReport{total: 1, states: map[string]attempt{"primary": {selected: true}, "backup": {}, "expired": {}}})
	v.wake.result.Set(&model.AccountWakeProgress{TotalCount: 1, States: map[string]model.AccountWakeItemState{
		"primary": {AccountID: "primary", Email: "primary@example.invalid", IsSelected: true}, "backup": {AccountID: "backup"}, "expired": {AccountID: "expired"},
	}})
	tt.Frame()
	t.Cleanup(func() {
		issues := append(tt.Untracked(), tt.OwnedWrites()...)
		issues = append(issues, tt.StaticEffects()...)
		if issues = append(issues, tt.DisposedMemos()...); len(issues) > 0 {
			t.Errorf("无效响应式读写 %v", issues)
		}
	})
	return v, tt
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s %v, %v", label, err, tt.Texts())
	}
}

func TestFilteredDraftAndConflict(t *testing.T) {
	v, tt := testPage(t, false)
	if !tt.HasText(v.T("relayDialogStandbyPrimary")) || !tt.HasText("45s") {
		t.Fatalf("未展示服务预览或自定义值 %v", tt.Texts())
	}
	click(t, tt, v.T("accountsRelayEnableSwitch"))
	if v.editor.Peek().enabled.Peek() {
		t.Fatal("调度开关未关闭")
	}
	click(t, tt, v.T("navAccounts"))
	click(t, tt, v.T("commonCancel"))
	click(t, tt, v.T("accountsRelayEnableSwitch"))
	click(t, tt, v.T("relayDialogSearchPlaceholder"))
	tt.Type("backup")
	click(t, tt, v.T("relayDialogDeselectAll"))
	d := v.editor.Peek()
	if got := d.value(); !slices.Equal(got.ExcludedAccountIDs, []string{"absent", "backup"}) || !tt.HasText(v.T("accountsRelayHostOnlyPoolTooltip")) {
		t.Fatalf("筛选批选影响了隐藏或缺席账号 %v, %v", got, tt.Texts())
	}
	click(t, tt, v.T("relayDialogSelectAll"))
	click(t, tt, v.T("accountsPoolStrategySticky"))
	if d.strategy.Peek() != model.StrategyStickySession || tt.HasText(v.T("relayDialogStandbyPrimary")) {
		t.Fatal("草稿错误地沿用已保存的候选排序")
	}
	latest := *v.live.Peek()
	latest.revision++
	latest.config.CandidateMinPercent = 10
	v.accept(&latest)
	tt.Frame()
	save, ok := tt.AccessNamed(v.T("accountsRelaySaveAction"))
	if !ok || !save.Disabled || !tt.HasText(v.T("accountsRelayConfigStale")) || v.editor.Peek().base.revision != 7 || d.value().CandidateMinPercent != 2 {
		t.Fatalf("外部版本覆盖了编辑中草稿 %v", tt.Texts())
	}
	click(t, tt, v.T("accountsRelayConfigRefreshDraft"))
	click(t, tt, v.T("commonDiscardChanges"))
	if v.editor.Peek().base.revision != 8 || v.editor.Peek().value().CandidateMinPercent != 10 {
		t.Fatal("放弃草稿后未恢复最新版本")
	}
}

func TestPrivateBatchViews(t *testing.T) {
	v, tt := testPage(t, true)
	checkPrivate := func() {
		t.Helper()
		for _, node := range tt.AccessAll() {
			text := node.Name + node.Description + node.Value
			for _, raw := range []string{"primary@", "backup@", "expired@", "local note", "hidden tag", "sensitive prompt", "sensitive answer"} {
				if strings.Contains(text, raw) {
					t.Fatal("隐私模式泄露了账号或会话字段")
				}
			}
		}
	}
	checkPrivate()
	click(t, tt, v.T("accountsPoolQuotaOverview"))
	checkPrivate()
	click(t, tt, v.T("accountsPoolQuotaConfigureMembersBtn"))
	click(t, tt, v.T("claudeScreeningTitle"))
	click(t, tt, "Model 1")
	if !slices.Equal(v.screen.modelIDs(), []string{"m2"}) {
		t.Fatal("模型多选未更新")
	}
	checkPrivate()
	click(t, tt, v.T("accountsWakeTitle"))
	click(t, tt, v.T("accountsWakeSingleTitle")+" · "+v.Mask("primary@example.invalid"))
	checkPrivate()
	click(t, tt, v.T("commonClose"))
	click(t, tt, v.T("accountsWakeNextStep"))
	if !tt.HasText(v.T("accountsWakePromptLabel")) {
		t.Fatal("未进入参数配置")
	}
	v.wake.acceptProgress(&model.AccountWakeProgress{IsRunning: true, TotalCount: 1, States: map[string]model.AccountWakeItemState{
		"primary": {AccountID: "primary", Email: "primary@example.invalid", IsSelected: true, Status: model.AccountWakeStatusRunning, Prompt: new("sensitive prompt"), GeminiResponse: new("sensitive answer")},
	}})
	tt.Frame()
	click(t, tt, v.T("accountsAnomalyViewDetails"))
	checkPrivate()
	click(t, tt, v.T("commonClose"))
	click(t, tt, v.T("accountsWakeRunInBackground"))
	if v.tab.Peek() != poolTab || !tt.HasText("0/1") {
		t.Fatal("离开向导后没有后台进度")
	}
}

func TestWakePendingAndSkipped(t *testing.T) {
	v, tt := testPage(t, false)
	click(t, tt, v.T("accountsWakeTitle"))
	pending := model.AccountWakeItemState{AccountID: "backup", Email: "backup@example.invalid", IsSelected: true, Status: model.AccountWakeStatusPending}
	skipped := model.AccountWakeItemState{AccountID: "primary", Email: "primary@example.invalid", IsSelected: true, Status: model.AccountWakeStatusSuccess, ClaudeSkipped: new(true)}
	r := model.AccountWakeProgress{IsRunning: true, TotalCount: 2, FinishedCount: 1, SuccessCount: 1, States: map[string]model.AccountWakeItemState{"primary": skipped, "backup": pending}}
	v.wake.acceptProgress(&r)
	tt.Frame()
	if !tt.HasText(v.T("accountsWakeDetailsPendingCall")) || !tt.HasText(v.T("accountsWakeTargetSkippedBadge")) {
		t.Fatal("未区分等待与跳过")
	}
	stopped := r
	stopped.IsRunning = false
	v.wake.acceptProgress(&stopped)
	tt.Frame()
	if tt.HasText(v.T("accountsWakeDetailsPendingCall")) || !tt.HasExactText(v.T("accountsWakeStatusStopped")) {
		t.Fatal("停止后等待行未更新")
	}
	finished := stopped
	finished.TotalCount = 1
	finished.States = map[string]model.AccountWakeItemState{"primary": skipped}
	v.wake.acceptProgress(&finished)
	tt.Frame()
	if !tt.HasText(v.T("accountsWakeStep3FinishedSummary", "success", "0", "failed", "0", "total", "1")) {
		t.Fatal("全部跳过不能报告唤醒成功")
	}
}
