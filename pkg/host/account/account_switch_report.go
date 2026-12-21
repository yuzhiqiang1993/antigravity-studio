package account

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func initSwitchReport(account model.AccountInfo, req model.AccountSwitchRequest) *model.AccountSwitchReport {
	report := &model.AccountSwitchReport{
		TargetEmail:    account.Profile.Email,
		AppliedAccount: account,
		Targets:        make(map[string]model.AccountSwitchTargetResult, 6),
	}
	for _, key := range []string{"shared_file", "system", "ide", "app", "cli", "extension"} {
		requested := req.ApplyToAppCli
		if key == "ide" {
			requested = req.ApplyToIDE
		}
		if requested {
			report.Targets[key] = switchTargetResult(model.SwitchTargetFailed, "尚未执行此项认证更新")
		} else {
			report.Targets[key] = switchTargetResult(model.SwitchTargetNotRequested, "")
		}
	}
	return report
}

func sharedSwitchTargetsUpdated(report *model.AccountSwitchReport) bool {
	if report == nil {
		return false
	}
	return switchTargetUpdated(report.Targets["shared_file"]) || switchTargetUpdated(report.Targets["system"])
}

func switchTargetResult(status model.AccountSwitchTargetStatus, message string) model.AccountSwitchTargetResult {
	item := model.AccountSwitchTargetResult{Status: status}
	if message != "" {
		item.Message = &message
	}
	return item
}

func switchTargetUpdated(item model.AccountSwitchTargetResult) bool {
	return item.Status == model.SwitchTargetConfigured || item.Status == model.SwitchTargetConfirmed || item.Status == model.SwitchTargetPendingRestart
}

func summarizeSwitchTargets(targets map[string]model.AccountSwitchTargetResult, keys []string) model.AccountSwitchTargetResult {
	status := model.SwitchTargetFailed
	var messages []string
	for _, key := range keys {
		item := targets[key]
		if item.Status == model.SwitchTargetPendingRestart {
			status = model.SwitchTargetPendingRestart
		} else if switchTargetUpdated(item) && status != model.SwitchTargetPendingRestart {
			// 汇总不能把一个宿主的运行态确认扩张到全部应用。
			status = model.SwitchTargetConfigured
		}
		if warning := switchTargetWarning(key, item); warning != "" {
			messages = append(messages, warning)
		}
	}
	return switchTargetResult(status, strings.Join(messages, "；"))
}

// 认证存储的 CONFIGURED 已代表写入成功；宿主的 CONFIGURED 则仍缺少运行态证据。
func switchTargetWarning(key string, item model.AccountSwitchTargetResult) string {
	label := map[string]string{
		"shared_file": "共享认证文件",
		"system":      "系统认证",
		"ide":         "IDE",
		"app":         "App",
		"cli":         "CLI",
		"extension":   "VS Code",
	}[key]
	switch item.Status {
	case model.SwitchTargetFailed:
		if key == model.HostTypeApp && item.ActualEmail != nil {
			return "App：重启后仍在使用其他账号，请在应用内核对登录状态"
		}
		if item.RollbackIncomplete {
			return label + "：更新失败且回滚不完整，请手动检查认证"
		}
		return label + "：更新失败，请查看该项详情"
	case model.SwitchTargetPendingRestart:
		return label + "：需手动重新启动或检查运行账号"
	case model.SwitchTargetConfigured:
		if key != "shared_file" && key != "system" {
			return label + "：运行账号尚未确认"
		}
	}
	return ""
}

func finalizeSwitchReport(report *model.AccountSwitchReport, updated bool, resultErr error) {
	var messages []string
	if !updated {
		messages = append(messages, "未能更新任何认证，主账号未更新")
	}
	for _, key := range []string{"shared_file", "system", "ide", "app", "cli", "extension"} {
		if warning := switchTargetWarning(key, report.Targets[key]); warning != "" {
			messages = append(messages, warning)
		}
	}
	if resultErr != nil {
		messages = append(messages, "切号已中断，已完成的外部认证更新保留："+resultErr.Error())
	}
	if report.ErrorMessage != nil {
		messages = append(messages, *report.ErrorMessage)
	}
	report.OverallStatus = model.SwitchOverallSuccess
	report.ErrorMessage = nil
	if len(messages) > 0 {
		report.OverallStatus = model.SwitchOverallWarning
		message := strings.Join(messages, "；")
		report.ErrorMessage = &message
	}
	if !updated {
		report.OverallStatus = model.SwitchOverallError
	}
}
