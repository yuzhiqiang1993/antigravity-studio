package main

import (
	_ "embed"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"

	"github.com/egoist/mygo"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/privatefs"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/redact"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	QuitWatchdogTimeoutMs = 2000
	MinWindowWidth        = 1360
	MinWindowHeight       = 760
	DefaultWindowWidth    = 1400
	DefaultWindowHeight   = 860
)

// 桌面架构与托盘生命周期契约：
// • 标题栏规范: mygo.TitleBarHiddenInset (支持 macOS 无缝一体化毛玻璃)
// • 系统托盘: mygo.NewTray() (支持状态栏常驻、唤起/隐藏主窗口与安全退出)

// 内嵌系统托盘 Template 图标
//
//go:embed assets/tray-icon-solid.png
var trayIconSolidMac []byte

//go:embed CHANGELOG.md
var embeddedChangelogMD string

func init() {
	model.RegisterEmbeddedChangelog(embeddedChangelogMD)
	// 启动和窗口显隐切换沿用同一内存软上限。
	debug.SetMemoryLimit(service.MemoryLimitNormal)
	debug.SetGCPercent(service.GCPercentForeground)
}

const maxAppLogFileBytes = 5 << 20

type rotatingLogWriter struct {
	mirror io.Writer
	mu     sync.Mutex
	path   string
	file   *os.File
	size   int64
}

func (w *rotatingLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	inputLen := len(p)
	p = redact.Bytes(p)
	if w.mirror != nil {
		// Windows GUI 进程可能没有可写的 stderr，仍要把日志写入文件。
		if _, err := w.mirror.Write(p); err != nil && w.file == nil {
			return 0, err
		}
	}
	if w.file == nil {
		return inputLen, nil
	}
	if w.size+int64(len(p)) > maxAppLogFileBytes {
		_ = w.file.Close()
		w.file = nil
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			// 重命名失败（如 Windows 上旧备份被占用）时仍尽量重开当前日志文件，避免进程剩余生命周期永久静默丢日志。
			if reopened, openErr := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); openErr == nil {
				w.file = reopened
			}
			return 0, err
		}
		next, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
		if err != nil {
			if reopened, openErr := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); openErr == nil {
				w.file = reopened
			}
			return 0, err
		}
		w.file = next
		w.size = 0
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if err != nil {
		return 0, err
	}
	return inputLen, nil
}

func (w *rotatingLogWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// initFileLogging 把日志同时写入数据目录，便于 GUI 启动（open）时排查问题。
//
// 路径：<数据目录>/logs/app.log；超过 5MB 时自动滚动为 app.log.1（含长周期运行期间）。
func initFileLogging(rootDir string) func() {
	logDir := filepath.Join(rootDir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return func() {}
	}
	if fi, err := os.Lstat(logDir); err != nil || !fi.IsDir() || privatefs.RestrictDir(logDir) != nil {
		return func() {}
	}
	logPath := filepath.Join(logDir, "app.log")
	// 覆盖升级时同时收紧旧日志与轮转副本。仅修改当前目录中的普通文件。
	for _, path := range []string{logPath + ".1", logPath} {
		fi, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !fi.Mode().IsRegular() || privatefs.RestrictFile(path) != nil {
			return func() {}
		}
		if path == logPath && fi.Size() > maxAppLogFileBytes {
			_ = os.Rename(logPath, logPath+".1")
		}
	}
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return func() {}
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return func() {}
	}
	writer := &rotatingLogWriter{path: logPath, file: file, size: info.Size(), mirror: os.Stderr}
	prevDefault := slog.Default()
	slog.SetDefault(slog.New(redact.NewSlogHandler(writer, nil)))
	log.SetOutput(writer)
	return func() {
		log.SetOutput(os.Stderr)
		slog.SetDefault(prevDefault)
		_ = writer.Close()
	}
}

func main() {
	// 旧版开发进程可能仍请求生成绑定。只退出，不启动第二个实例或访问用户数据。
	if os.Getenv("MYGO_GENERATE") != "" {
		return
	}
	if service.RunNodeCheckSupervisor() {
		return
	}
	if handled, exitCode := control.MaybeRunCLI(os.Args); handled {
		os.Exit(exitCode)
	}

	// 0. 桌面级单实例锁（先于存储目录与文件锁探测，转发唤醒命令）
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("⚠️ 已有 Antigravity Studio 实例正在运行，已请求唤醒现有窗口")
		return
	}

	// 应用单实例排他文件锁（第二道防线）
	paths := store.NewAppDataPaths()
	closeLogFile := initFileLogging(paths.RootDir())
	defer closeLogFile()

	instanceLock := &host.AppInstanceLock{}
	if !instanceLock.TryAcquire(paths.GoAppLockFile(), 600) {
		log.Println("⚠️ 已有 Antigravity Studio (Go) 实例正在运行，拒绝重复启动以避免端口冲突与配置踩踏")
		os.Exit(0)
	}
	defer instanceLock.Release()

	// 1. 装配桌面组合根与后台服务
	app, err := newDesktopApp(paths)
	if err != nil {
		log.Fatalf("初始化应用依赖失败: %v", err)
	}
	defer app.Close()
	applyGraphicsRenderMode(app.configStore.Get().GraphicsRenderMode, runtime.GOOS)
	if hasBackgroundLaunchFlag(os.Args[1:]) {
		app.startInBackground = true
		app.isWindowVisible.Store(false)
	}

	app.startBackgroundServices()
	app.bindDesktopHooks()

	// 2. 启动 MyGo 桌面事件循环
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func hasBackgroundLaunchFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--background" {
			return true
		}
	}
	return false
}

// applyGraphicsRenderMode 在启动 MyGo 事件循环前将持久化的渲染兼容模式写入进程环境。
// 若外部启动环境已显式设置 MYGO_GPU 或 MYGO_PARTIAL，保留外部启动参数优先级。
func applyGraphicsRenderMode(mode, goos string) {
	switch model.EffectiveGraphicsRenderModeForOS(mode, goos) {
	case model.GraphicsRenderModeSoftware:
		if _, exists := os.LookupEnv("MYGO_GPU"); !exists {
			_ = os.Setenv("MYGO_GPU", "0")
			log.Println("🖥️ 图形渲染模式：软件渲染（MYGO_GPU=0）")
		}
	case model.GraphicsRenderModeNoPartial:
		if _, exists := os.LookupEnv("MYGO_PARTIAL"); !exists {
			_ = os.Setenv("MYGO_PARTIAL", "0")
			log.Println("🖥️ 图形渲染模式：兼容模式，关闭局部刷新（MYGO_PARTIAL=0）")
		}
	}
}
