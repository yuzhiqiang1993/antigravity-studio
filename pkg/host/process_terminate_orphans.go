package host

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (p *ProcessManager) firstConfirmedRemainingProcess(remaining []ProcessSnapshot) (ProcessSnapshot, bool) {
	for _, s := range remaining {
		if !checkPidAlive(s.PID) {
			continue
		}
		if err := p.verifyControlProcess(s); err == nil {
			return s, true
		}
	}
	return ProcessSnapshot{}, false
}

// terminateAppOrphansContext 在确认 Antigravity App 主进程均已退出后，清理同一安装包残留的
// 孤儿 language_server 与 PPID=1 的 Antigravity Helper（如脱离进程组的 sidecar 进程）。
func (p *ProcessManager) terminateAppOrphansContext(ctx context.Context, controller HostProcessController) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	lsOrphans, helperOrphans, hasLiveMain, err := p.findAppOrphanProcessesContext(ctx)
	if err != nil || hasLiveMain || (len(lsOrphans) == 0 && len(helperOrphans) == 0) {
		return false, err
	}
	lsTerminated, lsErr := p.terminateOrphanBatch(ctx, controller, lsOrphans)
	helperTerminated, helperErr := p.terminateOrphanBatch(ctx, controller, helperOrphans)
	terminatedAny := lsTerminated || helperTerminated
	if err := errors.Join(lsErr, helperErr); err != nil {
		return terminatedAny, err
	}
	remainingLS, _, _, err := p.findAppOrphanProcessesContext(ctx)
	if err != nil {
		return terminatedAny, nil
	}
	for _, s := range remainingLS {
		if checkPidAlive(s.PID) && p.verifyControlProcess(s) == nil {
			return terminatedAny, fmt.Errorf("%s 语言服务进程 PID %d 仍在运行，无法确认已关闭", HostTypeLabel(model.HostTypeApp), s.PID)
		}
	}
	return terminatedAny, nil
}

func (p *ProcessManager) terminateOrphanBatch(ctx context.Context, controller HostProcessController, batch []ProcessSnapshot) (bool, error) {
	if len(batch) == 0 {
		return false, nil
	}
	var mu sync.Mutex
	var failures []error
	var waitPIDs []int
	terminatedAny := false
	runOne := func(orphan ProcessSnapshot) {
		if err := p.verifyControlProcess(orphan); err != nil {
			return
		}
		pid := orphan.PID
		mu.Lock()
		terminatedAny = true
		mu.Unlock()
		if err := controller.GracefulTerminate(ctx, pid); err != nil {
			if ctx.Err() != nil {
				mu.Lock()
				failures = append(failures, errors.Join(err, ctx.Err()))
				mu.Unlock()
				return
			}
			if verifyErr := p.verifyControlProcess(orphan); verifyErr != nil {
				return
			}
			if killErr := controller.ForceKillTree(ctx, pid); killErr != nil && checkPidAlive(pid) {
				mu.Lock()
				failures = append(failures, errors.Join(err, killErr))
				mu.Unlock()
				return
			}
		}
		mu.Lock()
		waitPIDs = append(waitPIDs, pid)
		mu.Unlock()
	}
	if len(batch) == 1 {
		runOne(batch[0])
	} else {
		var wg sync.WaitGroup
		for _, orphan := range batch {
			wg.Add(1)
			go func(target ProcessSnapshot) {
				defer wg.Done()
				runOne(target)
			}(orphan)
		}
		wg.Wait()
	}
	if err := errors.Join(failures...); err != nil {
		return terminatedAny, err
	}
	if len(waitPIDs) > 0 {
		if err := waitHostProcessesExited(ctx, waitPIDs); err != nil {
			return terminatedAny, err
		}
	}
	return terminatedAny, nil
}

func (p *ProcessManager) findAppOrphanProcessesContext(ctx context.Context) (lsOrphans []ProcessSnapshot, helperOrphans []ProcessSnapshot, hasLiveMain bool, err error) {
	custom := p.customHostPath(model.HostTypeApp)
	snapshots, resolvedExecutable, _, err := p.scanControlHostSnapshots(ctx, model.HostTypeApp, custom)
	if err != nil {
		return nil, nil, false, err
	}
	selfPID := os.Getpid()
	customBundlePrefix := appBundleFrameworksPrefix(resolvedExecutable)
	for _, s := range ResolveProcessAncestry(snapshots) {
		if s.PID <= 0 || s.PID == selfPID || isStudioProcess(processExecutable(s)) {
			continue
		}
		if s.executableUnverified || s.executablePath == "" || s.startTimeUnverified || s.startTime == 0 {
			continue
		}
		if trustedAppMain(s) || (resolvedExecutable != "" && sameControlPath(s.executablePath, resolvedExecutable)) {
			return nil, nil, true, nil
		}
		if isLanguageServerProcess(s) {
			if owner, ok := languageServerHost(s); ok && owner == model.HostTypeApp {
				lsOrphans = append(lsOrphans, s)
			}
			continue
		}
		if runtime.GOOS == "darwin" && isVerifiedAppOrphanHelper(s, customBundlePrefix) {
			helperOrphans = append(helperOrphans, s)
		}
	}
	return lsOrphans, helperOrphans, false, nil
}

func isVerifiedAppOrphanHelper(s ProcessSnapshot, customBundlePrefix string) bool {
	if s.PPID != 1 {
		return false
	}
	exec := processExecutable(s)
	if customBundlePrefix != "" {
		return strings.HasPrefix(exec, customBundlePrefix)
	}
	return isAppBundleHelperExecutable(exec)
}

func appBundleFrameworksPrefix(executable string) string {
	if executable == "" {
		return ""
	}
	normalized := strings.ToLower(strings.ReplaceAll(filepath.Clean(executable), `\`, "/"))
	if idx := strings.Index(normalized, ".app/contents/macos/"); idx > 0 {
		return normalized[:idx] + ".app/contents/frameworks/"
	}
	return ""
}
