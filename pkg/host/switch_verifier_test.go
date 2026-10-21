package host

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// IDE 状态矩阵：对齐 Kotlin AccountSwitchVerificationPolicy.ideResult
func TestIDESwitchResultMatrix(t *testing.T) {
	const target = "target@example.com"

	cases := []struct {
		name       string
		requested  bool
		obs        HostAccountObservation
		wasRunning bool
		restart    bool
		isRunning  bool
		unavail    bool
		want       model.AccountSwitchTargetStatus
	}{
		{
			name: "not requested",
			want: model.SwitchTargetNotRequested,
		},
		{
			name:      "runtime confirms target",
			requested: true, obs: HostAccountObservation{RuntimeEmail: target},
			wasRunning: true, restart: true, isRunning: true,
			want: model.SwitchTargetConfirmed,
		},
		{
			name:      "not installed",
			requested: true, unavail: true,
			want: model.SwitchTargetNotAvailable,
		},
		{
			name:      "running no restart but configured",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target},
			wasRunning: true, restart: false, isRunning: true,
			want: model.SwitchTargetPendingRestart,
		},
		{
			name:      "running no restart and not configured",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: "other@example.com"},
			wasRunning: true, restart: false, isRunning: true,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "restart requested but not running",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target},
			wasRunning: true, restart: true, isRunning: false,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "runtime is another account",
			requested: true, obs: HostAccountObservation{RuntimeEmail: "other@example.com", ConfiguredEmail: target},
			wasRunning: false, restart: false, isRunning: true,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "configured only",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target},
			wasRunning: false, restart: false, isRunning: false,
			want: model.SwitchTargetConfigured,
		},
		{
			name:      "nothing configured",
			requested: true,
			want:      model.SwitchTargetFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ideSwitchResult(tc.requested, target, tc.obs, tc.wasRunning, tc.restart, tc.isRunning, tc.unavail)
			if got.Status != tc.want {
				t.Errorf("status = %q, want %q (msg=%v)", got.Status, tc.want, got.Message)
			}
		})
	}
}

// App & CLI 状态矩阵：对齐 Kotlin AccountSwitchVerificationPolicy.appCliResult
func TestAppCliSwitchResultMatrix(t *testing.T) {
	const target = "target@example.com"

	cases := []struct {
		name       string
		requested  bool
		obs        HostAccountObservation
		credsMatch bool
		wasRunning bool
		restart    bool
		isRunning  bool
		unavail    bool
		want       model.AccountSwitchTargetStatus
	}{
		{name: "not requested", want: model.SwitchTargetNotRequested},
		{
			name:      "credentials mismatch fails first",
			requested: true, obs: HostAccountObservation{RuntimeEmail: target}, credsMatch: false,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "runtime confirms target",
			requested: true, obs: HostAccountObservation{RuntimeEmail: target}, credsMatch: true,
			wasRunning: true, restart: true, isRunning: true,
			want: model.SwitchTargetConfirmed,
		},
		{
			name:      "running no restart",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: true, restart: false, isRunning: true,
			want: model.SwitchTargetPendingRestart,
		},
		{
			name:      "app not installed but CLI configured",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: false, restart: false, isRunning: false, unavail: true,
			want: model.SwitchTargetConfigured,
		},
		{
			name:      "restart requested but app not kept running",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: true, restart: true, isRunning: false,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "runtime still another account",
			requested: true, obs: HostAccountObservation{RuntimeEmail: "other@example.com", ConfiguredEmail: target}, credsMatch: true,
			wasRunning: false, restart: false, isRunning: true,
			want: model.SwitchTargetFailed,
		},
		{
			name:      "not running and not running before -> confirmed",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: false, restart: false, isRunning: false,
			want: model.SwitchTargetConfirmed,
		},
		{
			// wasRunning 且未请求重启 -> PENDING_RESTART（KMP 语义：凭据已就绪，重启后生效）
			name:      "configured but not restarted",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: true, restart: false, isRunning: false,
			want: model.SwitchTargetPendingRestart,
		},
		{
			// 请求了重启且当前在运行，但运行态未确认 -> CONFIGURED
			name:      "configured with restart requested",
			requested: true, obs: HostAccountObservation{ConfiguredEmail: target}, credsMatch: true,
			wasRunning: true, restart: true, isRunning: true,
			want: model.SwitchTargetConfigured,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := appCliSwitchResult(tc.requested, target, tc.obs, tc.credsMatch, tc.wasRunning, tc.restart, tc.isRunning, tc.unavail)
			if got.Status != tc.want {
				t.Errorf("status = %q, want %q (msg=%v)", got.Status, tc.want, got.Message)
			}
		})
	}
}

// 邮箱匹配必须忽略大小写
func TestSwitchResultEmailCaseInsensitive(t *testing.T) {
	obs := HostAccountObservation{RuntimeEmail: "TARGET@Example.COM"}
	got := ideSwitchResult(true, "target@example.com", obs, true, true, true, false)
	if got.Status != model.SwitchTargetConfirmed {
		t.Errorf("case-insensitive match failed, status = %q", got.Status)
	}
}

// 验证错误消息应汇总所有 FAILED 目标
func TestBuildVerificationErrorAggregatesFailures(t *testing.T) {
	ideMsg := "IDE 未确认目标账号"
	appMsg := "App & CLI 共享凭据文件未确认目标账号"
	report := &model.AccountSwitchReport{
		IDE:    model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &ideMsg},
		AppCli: model.AccountSwitchTargetResult{Status: model.SwitchTargetFailed, Message: &appMsg},
	}
	got := buildVerificationError(report)
	if got != ideMsg+"；"+appMsg {
		t.Errorf("aggregated error = %q", got)
	}
}
