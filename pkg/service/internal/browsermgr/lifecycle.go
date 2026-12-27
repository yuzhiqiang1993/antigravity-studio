package browsermgr

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/browser"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// annotateRuntimeState 一次性填充已检测浏览器、系统 Profile、全局默认目标的运行状态，
// 并按实际进程实例去重计算 RunningInstanceCount（托管环境 + 全局默认/已绑定非托管浏览器）。
func annotateRuntimeState(cfg model.ExternalBrowserConfig, env *model.BrowserEnvironmentSnapshot) {
	procSnap := browser.ScanNonManagedBrowserProcesses()
	browserRunning := make(map[string]bool, len(env.Browsers))
	for i := range env.Browsers {
		if !env.Browsers[i].Available {
			continue
		}
		exe := browser.ResolveBrowserExecutable(env.Browsers[i].ExecutablePath)
		running := procSnap.IsExecutableRunning(exe)
		env.Browsers[i].IsRunning = running
		browserRunning[env.Browsers[i].ID] = running
	}
	for i := range env.SystemProfiles {
		env.SystemProfiles[i].IsRunning = browserRunning[env.SystemProfiles[i].BrowserID]
	}

	managedRunning := 0
	managedByID := make(map[string]bool, len(env.ManagedProfiles))
	for _, mp := range env.ManagedProfiles {
		if mp.IsRunning {
			managedRunning++
			managedByID[mp.ID] = true
		}
	}

	def := env.DefaultTarget
	if def.Mode == model.BrowserTargetManagedProfile {
		env.DefaultTargetRunning = managedByID[def.ProfileID]
	} else {
		env.DefaultTargetRunning = procSnap.IsExecutableRunning(browser.ResolveTargetExecutable(cfg, def))
	}

	nonManagedRunning := 0
	for _, exe := range browser.CollectNonManagedExecutables(cfg) {
		if procSnap.IsExecutableRunning(exe) {
			nonManagedRunning++
		}
	}
	env.RunningInstanceCount = managedRunning + nonManagedRunning
}

// CloseAllManagedProfiles 一键优雅关闭所有正在运行的托管浏览器实例。
func (s *Service) CloseAllManagedProfiles() (int, error) {
	cfg := s.currentBrowserConfig()
	rootDir := s.profilesRoot()
	extraDirs := collectExternalProfileDirs(rootDir, cfg.ManagedProfiles)
	return browser.CloseAllManagedProfileDirs(rootDir, extraDirs)
}

// CloseAllSessions 一键优雅关闭所有运行中的托管浏览器实例，并一并退出当前全局默认及已绑定运行中的非托管浏览器。
func (s *Service) CloseAllSessions() (int, error) {
	cfg := s.currentBrowserConfig()
	rootDir := s.profilesRoot()
	extraDirs := collectExternalProfileDirs(rootDir, cfg.ManagedProfiles)
	closed, managedErr := browser.CloseAllManagedProfileDirs(rootDir, extraDirs)
	nonManagedClosed, nonManagedErr := browser.CloseAllNonManagedTargets(cfg)
	closed += nonManagedClosed
	if managedErr != nil {
		return closed, managedErr
	}
	return closed, nonManagedErr
}

// CloseTarget 优雅关闭指定目标对应的运行中浏览器（托管独立环境仅关该隔离窗口；非托管目标退出对应浏览器应用）。
func (s *Service) CloseTarget(target model.BrowserLaunchTarget) error {
	norm, err := model.NormalizeBrowserLaunchTarget(target)
	if err != nil {
		return err
	}
	if norm.Mode == model.BrowserTargetManagedProfile {
		return s.CloseManagedProfile(norm.ProfileID)
	}
	_, err = browser.CloseBrowserTarget(s.currentBrowserConfig(), norm)
	return err
}
