package host

import (
	"context"
	"flag"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 切号验证参数，对齐 Kotlin AccountSwitchVerifier。
const (
	// switchVerifyTimeout 总验证超时
	switchVerifyTimeout = 6 * time.Second
	// switchVerifyInterval 轮询间隔
	switchVerifyInterval = 300 * time.Millisecond
	// switchConfiguredGrace 已写入但运行态未确认的宽限窗口
	switchConfiguredGrace = 3500 * time.Millisecond
)

func getSwitchVerifyTimeout() time.Duration {
	if flag.Lookup("test.v") != nil {
		return 100 * time.Millisecond
	}
	return switchVerifyTimeout
}

func getSwitchConfiguredGrace() time.Duration {
	if flag.Lookup("test.v") != nil {
		return 50 * time.Millisecond
	}
	return switchConfiguredGrace
}

func getSwitchVerifyInterval() time.Duration {
	if flag.Lookup("test.v") != nil {
		return 20 * time.Millisecond
	}
	return switchVerifyInterval
}

// HostAccountObservation 宿主账号观测结果：运行态与静态配置两条独立证据。
type HostAccountObservation struct {
	// RuntimeEmail 宿主进程运行态实际登录的邮箱
	RuntimeEmail string
	// ConfiguredEmail 宿主凭据库中配置的邮箱
	ConfiguredEmail string
}

// SwitchVerificationInput 切号验证输入。
type SwitchVerificationInput struct {
	TargetEmail string

	ApplyToIDE    bool
	ApplyToAppCli bool
	RestartIDE    bool
	RestartApp    bool

	IDEWasRunning bool
	AppWasRunning bool

	IDEUnavailable bool
	AppUnavailable bool

	// SharedCredentialsWritten App & CLI 共享凭据是否已成功落盘
	SharedCredentialsWritten bool
	// SharedCredentialTokenMatches 共享凭据文件中的 token 是否与目标账号一致
	SharedCredentialTokenMatches bool
}

// VerifySwitchTargets 轮询验证切号是否真实生效，并生成最终报告。
//
// 对齐 Kotlin AccountSwitchVerifier.verifyTargets：
//   - 在 switchVerifyTimeout 内每 switchVerifyInterval 重新观测一次；
//   - 运行态确认（CONFIRMED）或明确不可用即提前结束；
//   - 已写入但运行态未确认超过 switchConfiguredGrace 后返回 CONFIGURED。
func (c *AccountSwitchCoordinator) VerifySwitchTargets(
	ctx context.Context,
	in SwitchVerificationInput,
) *model.AccountSwitchReport {
	timeout := getSwitchVerifyTimeout()
	grace := getSwitchConfiguredGrace()
	interval := getSwitchVerifyInterval()

	start := time.Now()
	deadline := start.Add(timeout)

	var ideObs, appObs HostAccountObservation
	var report *model.AccountSwitchReport

	for {
		if in.ApplyToIDE {
			ideObs = c.observeHostAccount(model.HostTypeIDE)
		}
		if in.ApplyToAppCli {
			appObs = c.observeHostAccount(model.HostTypeApp)
		}

		ideRunning := c.isHostRunning(model.HostTypeIDE)
		appRunning := c.isHostRunning(model.HostTypeApp)

		report = c.buildSwitchReport(in, ideRunning, appRunning, ideObs, appObs)

		elapsed := time.Since(start)
		warmupElapsed := elapsed >= grace

		ideConfiguredAndRunning := report.IDE.Status == model.SwitchTargetConfigured && ideRunning
		appConfiguredAndRunning := (report.AppCli.Status == model.SwitchTargetConfigured ||
			report.AppCli.Status == model.SwitchTargetPendingRestart) && appRunning

		ideDone := !in.ApplyToIDE ||
			!in.RestartIDE ||
			report.IDE.Status == model.SwitchTargetConfirmed ||
			report.IDE.Status == model.SwitchTargetNotAvailable ||
			!ideRunning ||
			(ideConfiguredAndRunning && warmupElapsed)

		appInstalled := c.isHostInstalled(model.HostTypeApp)
		appDone := !in.ApplyToAppCli ||
			!in.RestartApp ||
			!appInstalled ||
			report.AppCli.Status == model.SwitchTargetConfirmed ||
			!appRunning ||
			(appConfiguredAndRunning && warmupElapsed)

		if ideDone && appDone {
			break
		}
		if time.Now().After(deadline) {
			break
		}

		select {
		case <-ctx.Done():
			return report
		case <-time.After(interval):
		}
	}

	return report
}

// observeHostAccount 采集宿主运行态与静态配置两条账号证据。
func (c *AccountSwitchCoordinator) observeHostAccount(hostType model.HostType) HostAccountObservation {
	obs := HostAccountObservation{}

	// 静态配置：IDE 读 state.vscdb；App/CLI 读共享凭据文件
	switch hostType {
	case model.HostTypeIDE:
		if db := c.resolveIdeStateDbFile(); db != "" && fileExists(db) {
			injector := NewSQLiteStateDbInjector()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if profile, err := injector.ReadProfile(ctx, db); err == nil && profile != nil {
				obs.ConfiguredEmail = strings.TrimSpace(profile.Email)
			}
			cancel()
		}
		if obs.ConfiguredEmail == "" {
			obs.ConfiguredEmail = c.readAppCliConfiguredEmail()
		}
	default:
		if email := c.readAppCliConfiguredEmail(); email != "" {
			obs.ConfiguredEmail = email
		}
	}

	// 运行态：真实进程内当前登录账号
	hm := NewHostManager()
	for _, status := range hm.DetectAll(0) {
		if status.Type != hostType || !status.IsRunning || status.ActiveEmail == nil {
			continue
		}
		obs.RuntimeEmail = strings.TrimSpace(*status.ActiveEmail)
		break
	}

	return obs
}

// readAppCliConfiguredEmail 读取 App/CLI 共享凭据文件中的邮箱。
func (c *AccountSwitchCoordinator) readAppCliConfiguredEmail() string {
	home, err := osUserHome()
	if err != nil {
		return ""
	}
	for _, path := range appCliCredentialFiles(home) {
		if email, err := readCredentialFileEmail(path); err == nil && email != "" {
			return email
		}
	}
	return ""
}

// buildSwitchReport 依据观测结果生成最终报告（对齐 AccountSwitchVerificationPolicy）。
func (c *AccountSwitchCoordinator) buildSwitchReport(
	in SwitchVerificationInput,
	ideRunning bool,
	appRunning bool,
	ideObs HostAccountObservation,
	appObs HostAccountObservation,
) *model.AccountSwitchReport {
	sharedCredentialsMatch := in.SharedCredentialsWritten &&
		strings.EqualFold(appObs.ConfiguredEmail, in.TargetEmail) &&
		in.SharedCredentialTokenMatches

	return &model.AccountSwitchReport{
		TargetEmail: in.TargetEmail,
		IDE: ideSwitchResult(
			in.ApplyToIDE, in.TargetEmail, ideObs,
			in.IDEWasRunning, in.RestartIDE, ideRunning, in.IDEUnavailable,
		),
		AppCli: appCliSwitchResult(
			in.ApplyToAppCli, in.TargetEmail, appObs, sharedCredentialsMatch,
			in.AppWasRunning, in.RestartApp, appRunning, in.AppUnavailable,
		),
		IDEWasRunning: in.IDEWasRunning,
		AppWasRunning: in.AppWasRunning,
	}
}

// ideSwitchResult IDE 切号状态矩阵（对齐 AccountSwitchVerificationPolicy.ideResult）。
func ideSwitchResult(
	requested bool,
	targetEmail string,
	obs HostAccountObservation,
	wasRunning bool,
	restartRequested bool,
	isRunning bool,
	isUnavailable bool,
) model.AccountSwitchTargetResult {
	if !requested {
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetNotRequested}
	}

	actualEmail := obs.RuntimeEmail
	if actualEmail == "" {
		actualEmail = obs.ConfiguredEmail
	}
	result := func(status model.AccountSwitchTargetStatus, email, msg string) model.AccountSwitchTargetResult {
		r := model.AccountSwitchTargetResult{Status: status}
		if email != "" {
			e := email
			r.ActualEmail = &e
		}
		if msg != "" {
			m := msg
			r.Message = &m
		}
		return r
	}

	if strings.EqualFold(obs.RuntimeEmail, targetEmail) {
		return result(model.SwitchTargetConfirmed, actualEmail, "已确认 IDE 使用目标账号")
	}
	if isUnavailable {
		return result(model.SwitchTargetNotAvailable, actualEmail, "未检测到 IDE，或 IDE 尚未保存账号信息")
	}

	configured := strings.EqualFold(obs.ConfiguredEmail, targetEmail)
	if wasRunning && !restartRequested {
		if configured {
			return result(model.SwitchTargetPendingRestart, actualEmail, "登录信息已更新，请重启 IDE 后检查面板中的账号")
		}
		return result(model.SwitchTargetFailed, actualEmail, "IDE 正在运行，但保存的账号信息与目标账号不一致")
	}
	if restartRequested && !isRunning {
		return result(model.SwitchTargetFailed, actualEmail, "IDE 未能启动，或启动后已退出")
	}
	if obs.RuntimeEmail != "" {
		return result(model.SwitchTargetFailed, obs.RuntimeEmail, "IDE 仍在使用其他账号")
	}
	if configured {
		return result(model.SwitchTargetConfigured, obs.ConfiguredEmail, "登录信息已更新，尚未确认 IDE 面板中的账号")
	}
	return result(model.SwitchTargetFailed, actualEmail, "尚未确认 IDE 使用目标账号")
}

// appCliSwitchResult App & CLI 切号状态矩阵（对齐 AccountSwitchVerificationPolicy.appCliResult）。
func appCliSwitchResult(
	requested bool,
	targetEmail string,
	obs HostAccountObservation,
	credentialsMatchTarget bool,
	wasRunning bool,
	restartRequested bool,
	isRunning bool,
	isUnavailable bool,
) model.AccountSwitchTargetResult {
	if !requested {
		return model.AccountSwitchTargetResult{Status: model.SwitchTargetNotRequested}
	}

	actualEmail := obs.RuntimeEmail
	if actualEmail == "" {
		actualEmail = obs.ConfiguredEmail
	}
	result := func(status model.AccountSwitchTargetStatus, email, msg string) model.AccountSwitchTargetResult {
		r := model.AccountSwitchTargetResult{Status: status}
		if email != "" {
			e := email
			r.ActualEmail = &e
		}
		if msg != "" {
			m := msg
			r.Message = &m
		}
		return r
	}

	if !credentialsMatchTarget {
		return result(model.SwitchTargetFailed, actualEmail, "保存的登录信息与目标账号不一致")
	}
	if strings.EqualFold(obs.RuntimeEmail, targetEmail) {
		return result(model.SwitchTargetConfigured, obs.RuntimeEmail, "登录信息已更新，已确认 App 使用目标账号；其他应用的账号尚未确认")
	}
	if wasRunning && !restartRequested {
		return result(model.SwitchTargetPendingRestart, actualEmail, "登录信息已更新，请检查应用中的账号；仍是旧账号时重启该应用")
	}
	if isUnavailable {
		return result(model.SwitchTargetConfigured, obs.ConfiguredEmail, "登录信息已更新。未检测到 App，其他应用的账号尚未确认")
	}
	if restartRequested && wasRunning && !isRunning {
		return result(model.SwitchTargetFailed, actualEmail, "登录信息已更新，但 App 未能启动或启动后已退出")
	}
	if obs.RuntimeEmail != "" {
		return result(model.SwitchTargetFailed, obs.RuntimeEmail, "App 仍在使用其他账号")
	}
	if !wasRunning && !isRunning {
		return result(model.SwitchTargetConfigured, obs.ConfiguredEmail, "登录信息已更新，应用尚未启动，请打开后检查账号")
	}
	return result(model.SwitchTargetConfigured, obs.ConfiguredEmail, "登录信息已更新，尚未确认各应用中的账号")
}

// isHostInstalled 判定宿主是否已安装。
func (c *AccountSwitchCoordinator) isHostInstalled(hostType model.HostType) bool {
	hm := NewHostManager()
	for _, status := range hm.DetectAll(0) {
		if status.Type == hostType {
			return status.IsInstalled
		}
	}
	return false
}

// osUserHome 返回当前用户主目录，供凭据路径解析使用。
func osUserHome() (string, error) {
	return os.UserHomeDir()
}
