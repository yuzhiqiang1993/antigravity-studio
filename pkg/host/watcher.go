package host

import (
	"context"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// HostWatcher 宿主状态监视器。
//
// 采用固定间隔轮询 + 状态指纹比对（跨平台、零额外依赖）：
// 只有宿主安装/运行/接管状态真正变化时才向上层广播，避免事件风暴。
type HostWatcher struct {
	detect   func(context.Context) []model.HostDetailedStatus
	interval time.Duration
	onChange func(context.Context, []model.HostDetailedStatus)

	mu      sync.Mutex
	last    map[string]model.HostDetailedStatus
	started bool
	stopped bool
	cancel  context.CancelFunc
	doneCh  chan struct{}
}

// NewHostWatcher 创建监视器。
func NewHostWatcher(
	detect func() []model.HostDetailedStatus,
	interval time.Duration,
	onChange func([]model.HostDetailedStatus),
) *HostWatcher {
	return NewHostWatcherWithContext(
		func(context.Context) []model.HostDetailedStatus { return detect() }, interval,
		func(_ context.Context, hosts []model.HostDetailedStatus) {
			if onChange != nil {
				onChange(hosts)
			}
		},
	)
}

// NewHostWatcherWithContext 将生命周期传入探测和广播。旧构造函数仍兼容，
// 但无法中断不接收 context 的调用方；service/detector 应使用本入口完成取消链。
func NewHostWatcherWithContext(
	detect func(context.Context) []model.HostDetailedStatus,
	interval time.Duration,
	onChange func(context.Context, []model.HostDetailedStatus),
) *HostWatcher {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	return &HostWatcher{
		detect:   detect,
		interval: interval,
		onChange: onChange,
		last:     make(map[string]model.HostDetailedStatus),
		doneCh:   make(chan struct{}),
	}
}

// Start 启动轮询。重复调用或 Stop 之后调用均无副作用。
func (w *HostWatcher) Start() {
	w.StartContext(context.Background())
}

// StartContext 启动可随上下文取消的轮询。
func (w *HostWatcher) StartContext(parent context.Context) {
	if parent == nil {
		parent = context.Background()
	}

	w.mu.Lock()
	if w.started || w.stopped {
		w.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	w.started = true
	w.cancel = cancel
	w.mu.Unlock()

	go func() {
		defer close(w.doneCh)
		// 首次立即采样，建立基线（不触发事件）
		w.sampleContext(ctx, false)
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.sampleContext(ctx, true)
			}
		}
	}()
}

// Stop 停止轮询并等待退出；未启动时调用也会立即返回。
func (w *HostWatcher) Stop() {
	w.mu.Lock()
	started := w.started
	if !w.stopped {
		w.stopped = true
		if w.cancel != nil {
			w.cancel()
		}
	}
	done := w.doneCh
	w.mu.Unlock()

	if started {
		<-done
	}
}

func (w *HostWatcher) sampleContext(ctx context.Context, emit bool) {
	if ctx.Err() != nil {
		return
	}
	hosts := w.detect(ctx)
	if ctx.Err() != nil {
		return
	}
	next := make(map[string]model.HostDetailedStatus, len(hosts))
	for _, host := range hosts {
		next[string(host.Type)] = host
	}

	w.mu.Lock()
	changed := DiffHosts(w.last, next)
	w.last = next
	w.mu.Unlock()

	if emit && ctx.Err() == nil && len(changed) > 0 && w.onChange != nil {
		w.onChange(ctx, changed)
	}
}

// DiffHosts 返回状态指纹发生变化的宿主（新增宿主也视为变化）。
func DiffHosts(prev, next map[string]model.HostDetailedStatus) []model.HostDetailedStatus {
	changed := make([]model.HostDetailedStatus, 0, len(next))
	for key, host := range next {
		previous, existed := prev[key]
		if !existed || hostStatusSignature(previous) != hostStatusSignature(host) {
			changed = append(changed, host)
		}
	}
	return changed
}

// hostStatusSignature 状态指纹：只包含会影响 UI 呈现的字段。
func hostStatusSignature(host model.HostDetailedStatus) string {
	configuredEndpoint := ""
	if host.ConfiguredEndpoint != nil {
		configuredEndpoint = *host.ConfiguredEndpoint
	}
	configPath := ""
	if host.ConfigPath != nil {
		configPath = *host.ConfigPath
	}
	return string(host.Type) + "|" +
		boolMark(host.IsInstalled) + "|" +
		boolMark(host.IsRunning) + "|" +
		string(host.IntegrationState) + "|" +
		string(host.ConfigurationState) + "|" +
		string(host.RuntimeRouteState) + "|" +
		boolMark(host.RestartRequired) + "|" +
		boolMark(host.PassthroughActive) + "|" +
		configuredEndpoint + "|" +
		configPath + "|" +
		host.Version + "|" +
		host.LatestVersion + "|" +
		boolMark(host.HasUpdate) + "|" +
		boolMark(host.LocalGeminiApiKeyActive) + "|" +
		host.LocalGeminiApiKeySource
}

func boolMark(value bool) string {
	if value {
		return "1"
	}
	return "0"
}
