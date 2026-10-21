package host

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
)

// 跨进程账号切换排他锁，兼容 Cockpit 插件规范。
//
// 1:1 对齐 Kotlin `host/.../lifecycle/CrossProcessAccountSwitchLock.kt`：
//   - 锁文件路径：~/.gemini/antigravity/.antigravity-ide-cockpit-account-switch.lock
//   - CREATE_NEW 语义的排他创建 + 0600 权限；
//   - 心跳续约与超时自愈：持锁进程心跳超时或进程已退出即判定 stale 可接管；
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

	inProcess sync.Mutex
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
// 1:1 对齐 Kotlin `withCrossProcessLock`：进程内互斥 + 跨进程文件锁 + 心跳续约。
func (l *CrossProcessAccountSwitchLock) WithLock(owner string, block func() error) error {
	l.inProcess.Lock()
	defer l.inProcess.Unlock()

	sessionID := uuid.NewString()
	pid := int64(os.Getpid())

	if err := l.acquire(owner, sessionID, pid); err != nil {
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
				l.updateHeartbeat(owner, sessionID, pid)
			}
		}
	}()

	defer func() {
		close(stop)
		<-done
		l.release(sessionID)
	}()

	return block()
}

// acquire 排他创建锁文件（CREATE_NEW 语义）。
func (l *CrossProcessAccountSwitchLock) acquire(owner, sessionID string, pid int64) error {
	if err := os.MkdirAll(l.lockDir, 0o700); err != nil {
		return fmt.Errorf("创建锁目录失败: %w", err)
	}

	file := l.LockFile()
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
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			if _, werr := f.Write(payloadBytes); werr != nil {
				_ = f.Close()
				_ = os.Remove(file)
				return fmt.Errorf("写入锁内容失败: %w", werr)
			}
			_ = f.Close()
			_ = os.Chmod(file, 0o600)
			return nil
		}

		// 文件已存在：判定是否超时失效
		if !os.IsExist(err) {
			return &AccountSwitchLockException{Path: file, Err: err}
		}
		if l.isStale() {
			_ = os.Remove(file)
			continue
		}
		return &AccountSwitchLockException{Path: file}
	}
	return &AccountSwitchLockException{Path: file}
}

// isStale 判定锁是否已失效（心跳超时或持锁进程已退出）。
func (l *CrossProcessAccountSwitchLock) isStale() bool {
	info, err := os.Stat(l.LockFile())
	if err != nil {
		return true
	}
	now := time.Now().UnixMilli()

	data, err := os.ReadFile(l.LockFile())
	if err != nil || len(data) == 0 {
		// 内容不可读：退化为按文件修改时间判定
		return now-info.ModTime().UnixMilli() > l.lockTimeout.Milliseconds()
	}

	var payload lockPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return now-info.ModTime().UnixMilli() > l.lockTimeout.Milliseconds()
	}

	if now-payload.effectiveHeartbeat() > l.lockTimeout.Milliseconds() {
		return true
	}

	// 非待重启状态且持锁进程已退出：立即可自愈接管
	if !payload.RestartPending && payload.PID > 0 && !isProcessAlive(payload.PID) {
		return true
	}
	return false
}

// updateHeartbeat 原子续约心跳（写临时文件后 rename，避免读到半行内容）。
func (l *CrossProcessAccountSwitchLock) updateHeartbeat(owner, sessionID string, pid int64) {
	file := l.LockFile()
	if _, err := os.Stat(file); err != nil {
		return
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
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}

	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
	}
}

// release 仅释放自己持有的锁。
func (l *CrossProcessAccountSwitchLock) release(sessionID string) {
	file := l.LockFile()
	if _, err := os.Stat(file); err != nil {
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var payload lockPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return
	}
	if payload.effectiveSessionID() == sessionID {
		_ = os.Remove(file)
	}
}

// isProcessAlive 判定进程是否存活（对齐 Kotlin ProcessHandle.of(pid).isAlive）。
func isProcessAlive(pid int64) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(int(pid))
	if err != nil {
		return false
	}
	if err := proc.Signal(syscall.Signal(0)); err == nil {
		return true
	}
	// ESRCH 表示进程不存在；EPERM 表示存在但无权发信号
	return err == syscall.EPERM
}
