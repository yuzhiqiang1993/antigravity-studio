package host

import (
	"sync"
	"time"
)

type hostRuntimePolicy struct {
	switchVerifyTimeout      time.Duration
	switchVerifyPollInterval time.Duration
	enableAutoVersionCheck   bool
	enableSystemAdminProbe   bool
}

var (
	runtimePolicyMu sync.RWMutex
	runtimePolicy   = hostRuntimePolicy{
		switchVerifyTimeout:      6 * time.Second,
		switchVerifyPollInterval: 400 * time.Millisecond,
		enableAutoVersionCheck:   true,
		enableSystemAdminProbe:   true,
	}
)

// SwitchVerifyTimeout 返回当前运行策略的切号验证超时。
func SwitchVerifyTimeout() time.Duration {
	return currentRuntimePolicy().switchVerifyTimeout
}

// SwitchVerifyPollInterval 返回当前运行策略的切号验证轮询间隔。
func SwitchVerifyPollInterval() time.Duration {
	return currentRuntimePolicy().switchVerifyPollInterval
}

func currentRuntimePolicy() hostRuntimePolicy {
	runtimePolicyMu.RLock()
	defer runtimePolicyMu.RUnlock()
	return runtimePolicy
}

// EnableTestIsolationPolicy 切换为单元测试隔离策略：缩短切号验证超时并关闭外网版本探测与系统级企业配置读取。
func EnableTestIsolationPolicy() {
	runtimePolicyMu.Lock()
	defer runtimePolicyMu.Unlock()
	runtimePolicy.switchVerifyTimeout = 100 * time.Millisecond
	runtimePolicy.switchVerifyPollInterval = 20 * time.Millisecond
	runtimePolicy.enableAutoVersionCheck = false
	runtimePolicy.enableSystemAdminProbe = false
}
