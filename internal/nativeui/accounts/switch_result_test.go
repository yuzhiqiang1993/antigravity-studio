package accounts

import (
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestSwitchFeedbackUsesRuntimeEvidence(t *testing.T) {
	tt, v := isolatedView(t, false, "zh-CN")
	tt.SetReduceMotion(true)
	const target = "target@example.test"
	old := "old@example.test"
	for _, tc := range []struct {
		status         model.AccountSwitchTargetStatus
		actual         *string
		restart, modal bool
		message        string
	}{
		{model.SwitchTargetConfirmed, new(target), false, false, "accountsHostSwitchSuccess"},
		{model.SwitchTargetConfigured, nil, false, false, "accountsHostSwitchSuccess"},
		{model.SwitchTargetPendingRestart, nil, false, false, "accountsHostSwitchSuccess"},
		{model.SwitchTargetPendingRestart, &old, false, false, "accountsSwitchHotReloadHint"},
		{model.SwitchTargetPendingRestart, nil, true, true, "accountsSwitchAppPending"},
		{model.SwitchTargetFailed, &old, true, true, "accountsSwitchAppMismatch"},
	} {
		v.open("accountsSwitchDialogTitle", func(*sheet) {})
		tt.Frame()
		result := &model.AccountSwitchReport{
			OverallStatus: model.SwitchOverallSuccess, PrimaryAccountUpdated: true, TargetEmail: target,
			Targets: map[string]model.AccountSwitchTargetResult{model.HostTypeApp: {Status: tc.status, ActualEmail: tc.actual}},
		}
		if tc.status == model.SwitchTargetFailed || tc.status == model.SwitchTargetPendingRestart {
			result.OverallStatus = model.SwitchOverallWarning
		}
		v.Post(func() {
			v.dialog.Peek().finishSwitch(model.AccountSwitchRequest{TargetAccountID: "0", RestartApp: tc.restart}, result)
		})
		tt.Frame()
		msg := v.feedback.Peek()["0"].message
		if (v.dialog.Peek() != nil) != tc.modal || tc.modal && !tt.HasText(v.T(tc.message)) || !tc.modal && !strings.Contains(msg, v.T(tc.message)) {
			t.Fatalf("unexpected %s feedback, restart=%t, modal=%t, message=%s", tc.status, tc.restart, v.dialog.Peek() != nil, msg)
		}
		if strings.Contains(msg, old) || tt.HasText(old) {
			t.Fatal("switch feedback exposed an email")
		}
	}
}
