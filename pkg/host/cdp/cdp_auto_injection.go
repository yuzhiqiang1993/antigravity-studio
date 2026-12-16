package cdp

import (
	"context"
	"errors"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// NeedsLiveSessionPolling 判断当前是否开启自动注入或已有存活的 CDP HUD 会话（需保持在途与本地步骤采样）。
func (m *CDPManager) NeedsLiveSessionPolling() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return false
	}
	if m.autoEnabled {
		return true
	}
	for _, sess := range m.sessions {
		if sess != nil && sess.isAlive() {
			return true
		}
	}
	return false
}

// SetAutoInjectionEnabled 只更新自动策略；关闭不卸载已有 HUD，重新开启清除本次运行的手动暂停。
// 返回偏好是否变化，供服务在持久化成功后唤醒后台检查。
func (m *CDPManager) SetAutoInjectionEnabled(enabled bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.autoEnabled == enabled {
		return false
	}
	m.autoEnabled = enabled
	if enabled {
		clear(m.autoPaused)
	} else if m.autoCancel != nil {
		m.autoCancel()
	}
	return true
}

// ReconcileAutoInjection 补齐缺失连接；已有 session 负责 Target 发现，不能每轮重新注入。
// 未运行的已安装 IDE / VS Code 仅预配置 argv.json，不启动或重启宿主。
func (m *CDPManager) ReconcileAutoInjection(ctx context.Context) (bool, error) {
	started, _, err := m.reconcileAutoInjection(ctx, false)
	return started, err
}

// ReconcileAutoInjectionWithStatus 补齐缺失连接并在未超时时复用同轮运行态返回最新状态，避免重复扫描进程。
func (m *CDPManager) ReconcileAutoInjectionWithStatus(ctx context.Context) (bool, []model.HostCDPStatus, error) {
	return m.reconcileAutoInjection(ctx, true)
}

func (m *CDPManager) reconcileAutoInjection(ctx context.Context, withStatus bool) (bool, []model.HostCDPStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.injectionMu.Lock()
	defer m.injectionMu.Unlock()
	m.mu.Lock()
	if m.closed || !m.autoEnabled {
		m.mu.Unlock()
		return false, nil, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	m.autoCancel = cancel
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		m.autoCancel = nil
		m.mu.Unlock()
	}()

	statuses, err := m.ProbeAllHosts(ctx)
	if err != nil {
		return false, nil, err
	}
	started := false
	var errs []error
	for i, st := range statuses {
		if err := ctx.Err(); err != nil {
			return started, nil, err
		}
		m.mu.RLock()
		paused := m.autoPaused[st.HostType]
		sess := m.sessions[st.HostType]
		m.mu.RUnlock()
		if paused {
			continue
		}
		changed := false
		if sess != nil && sess.isAlive() {
			// 附着失败的 target 尚未注册，需重新发现；attachedTargets 会跳过已附着页面。
			if err := sess.discoverAndAttachExisting(ctx); err != nil {
				errs = append(errs, err)
			}
			sess.retryPendingTargets(ctx)
			changed = true
		} else {
			argvError := false
			if st.IsInstalled && host.SupportsArgvDebug(st.HostType) && !st.ArgvConfigured {
				if err := m.EnableHostDebug(st.HostType); err != nil {
					m.setHostError(st.HostType, err.Error())
					errs = append(errs, err)
					argvError = true
				} else {
					m.setHostError(st.HostType, "")
				}
				changed = true
			}
			if !st.IsRunning || !st.DebugEnabled {
				if !argvError && st.LastError != "" {
					m.setHostError(st.HostType, "")
					changed = true
				}
				if withStatus && changed {
					statuses[i] = m.probeSingleHost(ctx, st.HostType, st.IsRunning)
				}
				continue
			}
			if err := ctx.Err(); err != nil {
				return started, nil, err
			}
			if err := m.startSingleInjection(ctx, st.HostType); err != nil {
				errs = append(errs, err)
			} else {
				started = true
				m.mu.RLock()
				created := m.sessions[st.HostType]
				m.mu.RUnlock()
				if created != nil && created.isAlive() {
					created.startManualRetry()
				}
			}
			changed = true
		}
		if withStatus && changed {
			statuses[i] = m.probeSingleHost(ctx, st.HostType, st.IsRunning)
		}
	}
	if !withStatus {
		return started, nil, errors.Join(errs...)
	}
	return started, statuses, errors.Join(errs...)
}
