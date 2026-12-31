package accounts

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRemovalPreviewRechecksAffectedAccount(t *testing.T) {
	tt, v := isolatedView(t, true, "zh-CN")
	d := *v.data.Peek()
	d.accounts = slices.Clone(d.accounts[:2])
	e := *d.accounts[1]
	e.browserBound = true
	d.accounts[1] = &e
	v.data.Set(&d)
	targets := map[string]removalTarget{e.ID: removalRef(&e)}
	impact, ok := v.removalImpact(targets)
	if !ok || !impact.disablesPool || impact.members != 1 || impact.left != 1 || impact.bindings != 1 {
		t.Fatalf("impact %+v", impact)
	}
	ran := false
	v.confirmRemoval(targets, v.T("accountsDeleteConfirmTitle"), v.T("accountsDeleteConfirmBtn"), e.Profile.Email, func() { ran = true })
	tt.Advance(300 * time.Millisecond)
	text := strings.Join(tt.Texts(), " ")
	if !strings.Contains(text, v.T("accountsRemoveGuard")) || strings.Contains(text, e.Profile.Email) {
		t.Fatal("missing impact or unmasked account")
	}
	v.active.Set(map[activityKey][]accountSession{{e.ID, gemini}: {{id: "new"}}})
	tt.Frame()
	if err := tt.Click(v.T("accountsDeleteConfirmBtn")); err != nil {
		t.Fatal(err)
	}
	if ran {
		t.Fatal("accepted stale confirmation after new request")
	}
}
