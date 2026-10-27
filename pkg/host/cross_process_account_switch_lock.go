package host

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// 跨进程账号切换排他锁，兼容 Cockpit 插件规范。
//
// 保留 Kotlin `host/.../lifecycle/CrossProcessAccountSwitchLock.kt` 的 JSON 协议：
//   - 锁文件路径：~/.gemini/antigravity/.antigravity-ide-cockpit-account-switch.lock
//   - CREATE_NEW 语义的排他创建 + 0600 权限；
//   - 确认持锁进程已退出才接管；restartPending 还须等待心跳超时；
//   - 仅释放自己持有的锁（按 sessionId 比对）。
//
// 该锁解决"外部 VSCode 插件切号会与 Studio 冲突"的并发竞态。

// LockFileName 跨进程切号锁文件名。
const LockFileName = ".antigravity-ide-cockpit-account-switch.lock"

// AccountSwitchLockException 获取锁失败。
type AccountSwitchLockException struct {
	Path string
	Err  error
}

func (e *AccountSwitchLockException) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("跨进程账号切换锁已被其他进程持有: %s (%v)", e.Path, e.Err)
	}
	return fmt.Sprintf("跨进程账号切换锁已被其他进程持有: %s", e.Path)
}

func (e *AccountSwitchLockException) Unwrap() error { return e.Err }

// lockPayload 锁文件内容（1:1 对齐 Kotlin LockPayload）。
type lockPayload struct {
	PID            int64  `json:"pid"`
	Owner          string `json:"owner"`
	SessionID      string `json:"sessionId"`
	InstanceID     string `json:"instanceId,omitempty"`
	AcquiredAt     int64  `json:"acquiredAt"`
	LastHeartbeat  int64  `json:"lastHeartbeat"`
	RestartPending bool   `json:"restartPending"`
}

func (p lockPayload) effectiveSessionID() string {
	if p.SessionID != "" {
		return p.SessionID
	}
	return p.InstanceID
}

func (p lockPayload) effectiveHeartbeat() int64 {
	if p.LastHeartbeat > 0 {
		return p.LastHeartbeat
	}
	return p.AcquiredAt
}

// CrossProcessAccountSwitchLock 跨进程排他锁。
type CrossProcessAccountSwitchLock struct {
	lockDir           string
	lockTimeout       time.Duration
	heartbeatInterval time.Duration

	inProcess      sync.Mutex
	lastReleaseErr error
}

// 只登记 block 已结束且心跳已退出的 session；跨实例共享，绝不按 PID 回收活锁。
// 成功释放或确认原 session 已不存在后删除，不启动后台重试任务。
var completedAccountSwitchSessions sync.Map // absolute lock path -> sessionID

func (l *CrossProcessAccountSwitchLock) completedSessionKey() string {
	path, err := filepath.Abs(l.LockFile())
	if err != nil {
		return l.LockFile()
	}
	return path
}

// LastReleaseError 返回本实例最近一次已执行 block 的释放错误，与 block 的结果独立。
// 获取锁失败不会覆盖此值；首次执行前为 nil，后续其他实例的补偿不改写此历史结果。
// 在 WithLock 返回后查询，不要在 block 内调用。
func (l *CrossProcessAccountSwitchLock) LastReleaseError() error {
	l.inProcess.Lock()
	defer l.inProcess.Unlock()
	return l.lastReleaseErr
}

// NewCrossProcessAccountSwitchLock 创建跨进程锁。
//
// lockDir 为空时使用 ~/.gemini/antigravity。
func NewCrossProcessAccountSwitchLock(lockDir string) *CrossProcessAccountSwitchLock {
	if lockDir == "" {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			lockDir = filepath.Join(home, ".gemini", "antigravity")
		} else {
			lockDir = ".gemini/antigravity"
		}
	}
	return &CrossProcessAccountSwitchLock{
		lockDir:           lockDir,
		lockTimeout:       120 * time.Second,
		heartbeatInterval: 5 * time.Second,
	}
}

// LockFile 返回锁文件路径。
func (l *CrossProcessAccountSwitchLock) LockFile() string {
	return filepath.Join(l.lockDir, LockFileName)
}

// WithLock 在跨进程排他锁保护下执行 block。
//
// 进程内互斥 + 跨进程文件锁 + 心跳续约。
// 返回获取锁错误或原 block 错误；释放失败仅告警并由 LastReleaseError 暴露，
// 避免把已提交的切号误报为未执行而触发回滚。下次同路径获取时按原 session 补偿。
func (l *CrossProcessAccountSwitchLock) WithLock(owner string, block func() error) error {
	return l.WithLockContext(context.Background(), owner, block)
}

// WithLockContext 支持取消进程内及 guard 等待；取消后不再进入 block。
// 已执行的 block 仍须自行响应上下文；心跳和释放跟随 block 生命周期，不因取消提前解锁。
func (l *CrossProcessAccountSwitchLock) WithLockContext(ctx context.Context, owner string, block func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for !l.inProcess.TryLock() {
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	defer l.inProcess.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	sessionID := uuid.NewString()
	pid := int64(os.Getpid())

	if err := l.acquireContext(ctx, owner, sessionID, pid); err != nil {
		return err
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(l.heartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				select {
				case <-stop:
					return
				default:
				}
				l.updateHeartbeat(owner, sessionID, pid)
			}
		}
	}()

	defer func() {
		close(stop)
		<-done
		key := l.completedSessionKey()
		completedAccountSwitchSessions.Store(key, sessionID)
		l.lastReleaseErr = l.release(sessionID)
		if l.lastReleaseErr != nil {
			l.lastReleaseErr = fmt.Errorf("切号事务已结束但锁释放失败 (path=%s session=%s): %w", l.LockFile(), sessionID, l.lastReleaseErr)
			slog.Warn("切号锁待补偿释放，原事务结果保持不变；下次同路径获取时重试", "error", l.lastReleaseErr)
		} else {
			completedAccountSwitchSessions.CompareAndDelete(key, sessionID)
		}
	}()

	if err := ctx.Err(); err != nil {
		return err
	}
	return block()
}

// acquire 排他创建锁文件（CREATE_NEW 语义）。
func (l *CrossProcessAccountSwitchLock) acquire(owner, sessionID string, pid int64) error {
	return l.acquireContext(context.Background(), owner, sessionID, pid)
}

func (l *CrossProcessAccountSwitchLock) acquireContext(ctx context.Context, owner, sessionID string, pid int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(l.lockDir, 0o700); err != nil {
		return fmt.Errorf("创建锁目录失败: %w", err)
	}

	guard, err := l.acquireGuardContext(ctx)
	if err != nil {
		return &AccountSwitchLockException{Path: l.LockFile(), Err: err}
	}
	defer guard.Close()
	if err := ctx.Err(); err != nil {
		return err
	}

	file := l.LockFile()
	key := l.completedSessionKey()
	if completed, ok := completedAccountSwitchSessions.Load(key); ok {
		if err := l.releaseUnderGuard(completed.(string)); err != nil {
			return &AccountSwitchLockException{Path: file, Err: err}
		}
		completedAccountSwitchSessions.CompareAndDelete(key, completed)
	}
	now := time.Now().UnixMilli()
	payload := lockPayload{
		PID:           pid,
		Owner:         owner,
		SessionID:     sessionID,
		InstanceID:    sessionID,
		AcquiredAt:    now,
		LastHeartbeat: now,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化锁内容失败: %w", err)
	}

	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			if _, werr := f.Write(payloadBytes); werr != nil {
				_ = f.Close()
				_ = os.Remove(file)
				return fmt.Errorf("写入锁内容失败: %w", werr)
			}
			if err := f.Close(); err != nil {
				_ = os.Remove(file)
				return fmt.Errorf("关闭锁文件失败: %w", err)
			}
			return nil
		}

		// 文件已存在：判定是否超时失效
		if !os.IsExist(err) {
			return &AccountSwitchLockException{Path: file, Err: err}
		}
		if l.isStale() {
			if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
				return &AccountSwitchLockException{Path: file, Err: err}
			}
			continue
		}
		return &AccountSwitchLockException{Path: file}
	}
	return &AccountSwitchLockException{Path: file}
}

// isStale 在 guard 内判定锁是否已失效；超时不能撤销存活/未知进程的写入权。
func (l *CrossProcessAccountSwitchLock) isStale() bool {
	info, err := os.Stat(l.LockFile())
	if err != nil {
		return os.IsNotExist(err)
	}
	now := time.Now().UnixMilli()

	data, err := os.ReadFile(l.LockFile())
	if err != nil {
		// 读取失败不能证明持锁者已退出。
		return false
	}
	if len(data) == 0 {
		// 未完成的空锁文件仍按修改时间清理。
		return now-info.ModTime().UnixMilli() > l.lockTimeout.Milliseconds()
	}

	var payload lockPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return now-info.ModTime().UnixMilli() > l.lockTimeout.Milliseconds()
	}

	if accountSwitchProcessStatus(payload.PID) != accountSwitchProcessExited {
		return false
	}
	// 待重启的持锁者退出后仍保留交接窗口；普通退出可立即回收。
	return !payload.RestartPending || now-payload.effectiveHeartbeat() > l.lockTimeout.Milliseconds()
}

// updateHeartbeat 在同一 guard 内校验所有权并原子续约，不能复活已被接管的锁。
func (l *CrossProcessAccountSwitchLock) updateHeartbeat(owner, sessionID string, pid int64) {
	guard, err := l.acquireGuard()
	if err != nil {
		return
	}
	defer guard.Close()

	data, err := os.ReadFile(l.LockFile())
	if err != nil {
		return
	}
	var payload lockPayload
	if json.Unmarshal(data, &payload) != nil || payload.effectiveSessionID() != sessionID ||
		payload.Owner != owner || payload.PID != pid {
		return
	}
	payload.LastHeartbeat = time.Now().UnixMilli()
	data, err = json.Marshal(payload)
	if err != nil {
		return
	}
	_ = store.WriteFileAtomically(l.LockFile(), data, true)
}

// release 有界等待 guard，仅释放原 session，返回失败供调用方登记补偿。
func (l *CrossProcessAccountSwitchLock) release(sessionID string) error {
	guard, err := l.acquireGuard()
	if err != nil {
		return err
	}
	defer guard.Close()
	return l.releaseUnderGuard(sessionID)
}

// releaseUnderGuard 必须持有 guard；文件不存在或已换 session 表示原 session 已释放。
func (l *CrossProcessAccountSwitchLock) releaseUnderGuard(sessionID string) error {
	file := l.LockFile()
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var payload lockPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	if payload.effectiveSessionID() == sessionID {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

type accountSwitchProcessState uint8

const (
	accountSwitchProcessUnknown accountSwitchProcessState = iota
	accountSwitchProcessAlive
	accountSwitchProcessExited
)

// acquireGuard 串行化检查与变更，而非仅在删除前再次检查（仍有 TOCTOU）。
// guard 必须保持同一文件身份，关闭释放 OS 锁，但绝不删除/替换该文件。
// 旧 CMP/插件不使用 guard；共享 JSON 兼容不等于跨版本的原子互斥保证。
func (l *CrossProcessAccountSwitchLock) acquireGuard() (*os.File, error) {
	return l.acquireGuardContext(context.Background())
}

func (l *CrossProcessAccountSwitchLock) acquireGuardContext(ctx context.Context) (*os.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(l.LockFile()+".guard", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	// 临界区仅含本地文件操作；异常挂起的进程不能无限阻塞心跳退出/切号。
	// 超时保守失败，不删除 guard，也不绕过它修改 JSON 锁。
	deadline := time.Now().Add(time.Second)
	for {
		if err := ctx.Err(); err != nil {
			_ = f.Close()
			return nil, err
		}
		locked, err := tryLockAccountSwitchGuard(f)
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		if locked {
			return f, nil
		}
		if time.Now().After(deadline) {
			_ = f.Close()
			return nil, fmt.Errorf("等待切号锁文件操作超时: %s", f.Name())
		}
		timer := time.NewTimer(10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = f.Close()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
