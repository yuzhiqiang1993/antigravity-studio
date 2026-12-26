package relay

import (
	"slices"
	"testing"
)

func TestWakeFilterResetAndLastTarget(t *testing.T) {
	v, tt := testPage(t, false)
	live := *v.live.Peek()
	live.members = slices.Clone(live.members)
	live.members[0].group = "accountsTierGroupUltra"
	live.members[1].group = "accountsTierGroupPro"
	v.accept(&live)
	tt.Resize(572, 424)
	tt.SetReduceMotion(true)
	click(t, tt, v.T("accountsWakeTitle"))
	click(t, tt, v.T("accountsTierGroupPro"))
	if v.wake.filter.tier.Peek() != "accountsTierGroupPro" {
		t.Fatal("套餐筛选未生效")
	}
	click(t, tt, v.T("accountsTierGroupPro"))
	if v.wake.filter.tier.Peek() != "" {
		t.Fatal("再选当前套餐应恢复全部")
	}
	// 清除筛选后，首行不应被旧列表的滚动锚点推到可视范围外。
	click(t, tt, v.T("accountsWakeSingleTitle")+" · "+live.members[0].email)
	click(t, tt, v.T("commonClose"))
	click(t, tt, v.T("accountsWakeNextStep"))
	click(t, tt, v.T("accountsWakeTargetClaude"))
	click(t, tt, v.T("accountsWakeTargetGemini"))
	if !v.wake.gemini.Peek() || v.wake.claude.Peek() {
		t.Fatal("不允许取消最后一个模型族")
	}
}
