package pool

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// TestOnlyWeeklyBucketStrictAdmission 覆盖「上游只返回周窗口」时的准入一致性。
//
// 旧实现要求 5h 桶必须存在，于是同一份只有周桶的快照下：
//   - Failover / Reset First 拒绝该账号；
//   - Sticky / RR 放行，单账号直通也放行。
//
// 结果是账号池里有多个号却全部拒绝，删到只剩一个反而能用。此用例固定修复后的口径：
// 周桶本身是充分证据，5h 桶存在时才作为额外的严格下限。
func TestOnlyWeeklyBucketStrictAdmission(t *testing.T) {
	acc := relayTestAccount("only-weekly", true)
	snap := relayTestQuota(acc.ID, "gemini", .8, .8)
	// 只保留周桶，模拟上游缺少 5h 窗口的快照。
	snap.Groups[0].Buckets = snap.Groups[0].Buckets[:1]
	quotas := map[string]model.AccountQuotaSnapshot{acc.ID: snap}
	now := time.Now().Unix()

	if !IsEligibleForWeeklyResetSelection(&snap, "gemini", 5, now) {
		t.Fatal("weekly-only snapshot must satisfy strict admission")
	}
	if !isEligibleForHealthyRoutingPool(&snap, "gemini", 5, now) {
		t.Fatal("weekly-only snapshot must satisfy healthy pool admission")
	}
	if !NewAccountPool(nil).passDirectModelRouting(&acc, "gemini", quotas) {
		t.Fatal("weekly-only snapshot must satisfy single-account direct routing")
	}
}

// TestOnlyWeeklyBucketKeepsFiveHourThreshold 确认放宽不等于放弃 5h 校验：
// 5h 桶存在但低于阈值时，严格准入仍须拒绝。
func TestOnlyWeeklyBucketKeepsFiveHourThreshold(t *testing.T) {
	snap := relayTestQuota("account", "gemini", .8, .04)
	if IsEligibleForWeeklyResetSelection(&snap, "gemini", 5, time.Now().Unix()) {
		t.Fatal("five-hour bucket below threshold must still reject strict admission")
	}
}

// TestFailoverKeepsServingAcrossModelScopedPermissions 覆盖同模型族内不同模型交替请求。
//
// serving 映射的粒度是模型族，而候选集按具体模型过滤。旧实现只要 serving 账号
// 不在本次候选集里就清除映射，导致「补全用 flash、对话用 pro」这类正常用法
// 每次请求都翻转代跑号，破坏故障转移的稳定性和 Prompt Cache 亲和。
func TestFailoverKeepsServingAcrossModelScopedPermissions(t *testing.T) {
	const flash, pro = "gemini-flash-test", "gemini-pro-test"
	host, serving := relayTestAccount("host", true), relayTestAccount("serving", false)
	other := relayTestAccount("other", false)

	// serving 只有 pro 权限；other 只有 flash 权限；宿主无 gemini 额度。
	servingSnap := relayTestQuota(serving.ID, "gemini", .8, .8)
	servingSnap.Models = []model.ModelQuotaInfo{{ID: pro}}
	otherSnap := relayTestQuota(other.ID, "gemini", .8, .8)
	otherSnap.Models = []model.ModelQuotaInfo{{ID: flash}}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:    relayTestQuota(host.ID, "gemini", 0, .8),
		serving.ID: servingSnap,
		other.ID:   otherSnap,
	}

	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, serving, other}, quotas))
	baseCtx := model.AccountDecisionContext{HostAccountID: host.ID}

	// 首次 pro 请求建立 serving 映射。
	proDecision, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || proDecision == nil || proDecision.SelectedAccount.ID != serving.ID {
		t.Fatalf("pro selection=%+v err=%v, want %s", proDecision, err, serving.ID)
	}
	p.BeginRelayAttempt(serving.ID, pro, proDecision.Reservation).Cancel()
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got != serving.ID {
		t.Fatalf("serving mapping=%q, want %q", got, serving.ID)
	}

	// flash 请求：serving 无该模型权限，应临时另选且保留映射。
	flashDecision, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, flash))
	if err != nil || flashDecision == nil || flashDecision.SelectedAccount.ID != other.ID {
		t.Fatalf("flash selection=%+v err=%v, want %s", flashDecision, err, other.ID)
	}
	p.BeginRelayAttempt(other.ID, flash, flashDecision.Reservation).Cancel()
	if !strings.Contains(flashDecision.Reason, "mapping preserved") {
		t.Fatalf("temporary decision reason=%q, want an explicit preservation note", flashDecision.Reason)
	}
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got != serving.ID {
		t.Fatalf("serving mapping after flash=%q, want unchanged %q", got, serving.ID)
	}

	// 再次 pro 请求应回到原 serving，而不是被 flash 的结果带偏。
	again, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || again == nil || again.SelectedAccount.ID != serving.ID {
		t.Fatalf("second pro selection=%+v err=%v, want %s", again, err, serving.ID)
	}
	p.BeginRelayAttempt(serving.ID, pro, again.Reservation).Cancel()
}

// TestFailoverClearsServingForRemovedAccount 确认放宽不等于保留僵尸映射：
// 账号被移出池后，映射必须清除，而不是因为「不在候选集」被误判为「无权限」。
func TestFailoverClearsServingForRemovedAccount(t *testing.T) {
	const pro = "gemini-pro-test"
	host, serving := relayTestAccount("host", true), relayTestAccount("serving", false)
	servingSnap := relayTestQuota(serving.ID, "gemini", .8, .8)
	servingSnap.Models = []model.ModelQuotaInfo{{ID: pro}}
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:    relayTestQuota(host.ID, "gemini", 0, .8),
		serving.ID: servingSnap,
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, serving}, quotas))
	baseCtx := model.AccountDecisionContext{HostAccountID: host.ID}

	first, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro))
	if err != nil || first == nil || first.SelectedAccount.ID != serving.ID {
		t.Fatalf("initial selection=%+v err=%v", first, err)
	}
	p.BeginRelayAttempt(serving.ID, pro, first.Reservation).Cancel()

	if err := p.accountStore.DeleteAccount(serving.ID); err != nil {
		t.Fatal(err)
	}
	// 删号后池内只剩宿主，单账号分支会因宿主无额度返回 ErrRoutingDenied；
	// 这里只关心映射是否被清除，不要求本次请求成功。
	if _, err := p.SelectAccountWithContext(context.Background(), withDecisionModel(baseCtx, pro)); err != nil && !errors.Is(err, ErrRoutingDenied) {
		t.Fatal(err)
	}
	if got := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); got == serving.ID {
		t.Fatalf("serving mapping kept a removed account: %q", got)
	}
}

func withDecisionModel(dCtx model.AccountDecisionContext, modelID string) model.AccountDecisionContext {
	dCtx.ModelID = modelID
	return dCtx
}

// TestRankedBackupCandidatesExcludeActiveHosts 覆盖预览与真实选号的口径一致性。
//
// 其它宿主正在登录的账号不会被真实选号当作备用；预览若不排除，
// 界面会显示一个实际用不上的候选。
func TestRankedBackupCandidatesExcludeActiveHosts(t *testing.T) {
	host, activeHost, backup := relayTestAccount("host", true), relayTestAccount("active-host", false), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:       relayTestQuota(host.ID, "gemini", 0, .8),
		activeHost.ID: relayTestQuota(activeHost.ID, "gemini", .9, .9),
		backup.ID:     relayTestQuota(backup.ID, "gemini", .8, .8),
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, activeHost, backup}, quotas))

	// 未注入提供者时保持原有行为：两个备用号都出现在预览里。
	if preview := p.GetRankedBackupCandidates(host.ID, "gemini"); len(preview) != 2 {
		t.Fatalf("preview without provider=%d accounts, want 2", len(preview))
	}

	p.SetActiveHostIDsProvider(func() []string { return []string{activeHost.ID} })
	preview := p.GetRankedBackupCandidates(host.ID, "gemini")
	if len(preview) != 1 || preview[0].ID != backup.ID {
		t.Fatalf("preview with provider=%+v, want only %s", preview, backup.ID)
	}

	// 后台恢复留存的代跑绑定也必须排除其它宿主登录账号。
	p.CheckAndRestoreHostRelay()
	if serving := p.selectors.FindServingAccount(model.StrategyFailoverRelay, host.ID, "gemini"); serving != backup.ID {
		t.Fatalf("background restore bound %q, want %q", serving, backup.ID)
	}
}

// Argon 备用预览与真实选号同口径：其它宿主正在登录的账号不作为候选。
func TestTopRelayPreviewExcludesActiveHosts(t *testing.T) {
	host, active, backup := relayTestAccount("host", true), relayTestAccount("active-host", false), relayTestAccount("backup", false)
	quotas := map[string]model.AccountQuotaSnapshot{
		host.ID:   argonTestQuota(host.ID, .8, time.Hour),
		active.ID: argonTestQuota(active.ID, .8, 2*time.Hour),
		backup.ID: argonTestQuota(backup.ID, .8, 3*time.Hour),
	}
	p := NewAccountPool(relayTestStore(t, []model.AccountInfo{host, active, backup}, quotas), WithStrategy(model.StrategyStickySession))
	p.SetActiveHostIDsProvider(func() []string { return []string{active.ID} })
	if got := p.GetTopRelayBackupAccounts(host.ID, argonHigh); len(got) != 1 || got[0].ID != backup.ID {
		t.Fatalf("preview=%+v, want only %s", got, backup.ID)
	}
}
