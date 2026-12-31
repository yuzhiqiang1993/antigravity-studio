package accounts

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCompareSelectedAccounts(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	v.batch.Set(true)
	acc := v.data.Peek().accounts
	v.toggleBatchSelect(acc[1].ID)
	v.toggleBatchSelect(acc[3].ID)
	tt.Advance(time.Second)
	click := func(key string) {
		t.Helper()
		if err := tt.Click(v.T(key)); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		tt.Advance(300 * time.Millisecond)
	}
	click("accountsCompare")
	checkLeft := func(email string) {
		t.Helper()
		el, ok := tt.AccessByRole(ui.RolePopUpButton, v.T("activityTraceAccount", "n", "1"))
		if !ok || el.Value != email {
			t.Fatalf("left %q, expected %q", el.Value, email)
		}
	}
	checkLeft(acc[1].Profile.Email)
	click("accountsCompareSwap")
	checkLeft(acc[3].Profile.Email)
	if err := tt.Click("Claude"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	click("commonClose")
	if !v.batch.Peek() || len(v.selected.Peek()) != 2 || v.tab.Peek() != 0 || v.dialog.Peek() != nil {
		t.Fatal("comparison changed parent selection")
	}
	if len(tt.Untracked()) > 0 || len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestCompareMasksNamesAndKeepsMissingDataUnknown(t *testing.T) {
	tt, v := isolatedView(t, true, "zh-CN")
	v.compare(v.data.Peek().accounts[:1])
	tt.Advance(time.Second)
	labels := strings.Join(tt.Texts(), " ")
	if strings.Contains(labels, "account-long-address-") || strings.Contains(labels, "private-note") || !tt.HasText("—") {
		t.Fatal("unsafe comparison or missing data")
	}
}
