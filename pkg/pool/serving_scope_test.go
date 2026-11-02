package pool

import (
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
