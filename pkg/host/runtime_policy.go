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
		switchVerifyTimeout:      switchVerifyTimeout,
		switchVerifyPollInterval: 400 * time.Millisecond,
		enableAutoVersionCheck:   true,
		enableSystemAdminProbe:   true,
	}
)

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
