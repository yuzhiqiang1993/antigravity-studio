package hud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	fileActionMaxPathBytes     = 4096
	fileActionMaxBatchPaths    = 64
	fileActionMaxTextCopyBytes = 5 << 20
	fileActionAppsCacheTTL     = 10 * time.Minute
	fileActionAppsCacheLimit   = 128
	fileActionMaxCopyEntries   = 4096
	fileActionMaxCopyDepth     = 32
)

// Windows 剪贴板操作还需启动 PowerShell，沿用较长的系统调用超时。
func clipboardContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := 5 * time.Second
	if runtime.GOOS == "windows" {
		timeout = 8 * time.Second
	}
	return context.WithTimeout(ctx, timeout)
}

type fileActionOpenApp struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsDefault bool   `json:"is_default,omitempty"`
}

type fileActionInspectResult struct {
	OK                bool                `json:"ok"`
	Path              string              `json:"path"`
	Name              string              `json:"name"`
	Dir               string              `json:"dir"`
	Ext               string              `json:"ext"`
	Exists            bool                `json:"exists"`
	IsDirectory       bool                `json:"is_directory"`
	Size              int64               `json:"size"`
	SizeFormatted     string              `json:"size_formatted"`
	IsText            bool                `json:"is_text"`
	OpenBlocked       bool                `json:"open_blocked,omitempty"`
	OpenBlockedReason string              `json:"open_blocked_reason,omitempty"`
	Platform          string              `json:"platform"`
	DefaultApp        *fileActionOpenApp  `json:"default_app,omitempty"`
	Apps              []fileActionOpenApp `json:"apps,omitempty"`
}

type fileActionRunResult struct {
	OK             bool   `json:"ok"`
	Cancelled      bool   `json:"cancelled,omitempty"`
	FallbackReveal bool   `json:"fallback_reveal,omitempty"`
	Message        string `json:"message"`
	DestPath       string `json:"dest_path,omitempty"`
}

type openWithAppsCacheEntry struct {
	ts         time.Time
	defaultApp *fileActionOpenApp
	apps       []fileActionOpenApp
}

type openWithAppsInFlight struct {
	done       chan struct{}
	defaultApp *fileActionOpenApp
	apps       []fileActionOpenApp
}

var (
	openWithAppsMu       sync.Mutex
	openWithAppsCache    = make(map[string]openWithAppsCacheEntry)
	openWithAppsPending  = make(map[string]*openWithAppsInFlight)
	fileActionSaveAsBusy atomic.Bool
)

func isFileActionsEnabled(cfgStore *store.ConfigStore) bool {
	if cfgStore == nil {
		return true
	}
	return !cfgStore.GetComposerConfig().HideFileActions
}

func handleFileActionInspect(
	ctx context.Context,
	cfgStore *store.ConfigStore,
	rawPath string,
	includeApps bool,
) (string, error) {
	lang := CurrentLanguage(cfgStore)
	if !isFileActionsEnabled(cfgStore) {
		return "", errors.New(msgFileActionsDisabled.Text(lang))
	}
	resolved, err := resolveLocalFilePath(rawPath)
	if err != nil {
		return "", errors.New(msgInvalidFilePath.Text(lang))
	}
	res := inspectLocalFile(ctx, resolved, includeApps, lang)
	raw, err := json.Marshal(res)
	if err != nil {
		return "", fmt.Errorf("序列化文件元信息失败: %w", err)
	}
	return string(raw), nil
}

func handleFileActionRun(
	ctx context.Context,
	cfgStore *store.ConfigStore,
	op, rawPath string,
	rawPaths []string,
	appPath string,
) (string, error) {
	lang := CurrentLanguage(cfgStore)
	if !isFileActionsEnabled(cfgStore) {
		return "", errors.New(msgFileActionsDisabled.Text(lang))
	}
	var res fileActionRunResult
	switch strings.TrimSpace(op) {
	case "copy_files":
		res = executeCopyFilesAction(ctx, rawPath, rawPaths, lang)
	default:
		res = executeSingleFileAction(ctx, strings.TrimSpace(op), rawPath, strings.TrimSpace(appPath), lang)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return "", fmt.Errorf("序列化文件操作结果失败: %w", err)
	}
	return string(raw), nil
}

func inspectLocalFile(ctx context.Context, resolved string, includeApps bool, lang string) fileActionInspectResult {
	base := fileActionInspectResult{
		OK:       true,
		Path:     resolved,
		Name:     filepath.Base(resolved),
		Dir:      filepath.Dir(resolved),
		Ext:      strings.ToLower(filepath.Ext(resolved)),
		Platform: runtime.GOOS,
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return base
	}
	isDir := info.IsDir()
	ext := ""
	if !isDir {
		ext = strings.ToLower(filepath.Ext(resolved))
	}
	blocked := isBlockedOpenTarget(resolved, info)
	base.Exists = true
	base.IsDirectory = isDir
	base.Ext = ext
	base.Size = info.Size()
	if isDir {
		base.SizeFormatted = msgFolder.Text(lang)
	} else {
		base.SizeFormatted = formatFileActionSize(info.Size())
		base.IsText = !isSensitiveCopyContentTarget(resolved) && isInspectableTextFile(resolved, info.Size())
	}
	if blocked {
		base.OpenBlocked = true
		base.OpenBlockedReason = msgOpenExecutableManually.Text(lang)
	}
	if includeApps && !isDir && !blocked {
		defApp, apps := getCachedOpenWithApps(ctx, resolved)
		base.DefaultApp = defApp
		base.Apps = apps
	}
	return base
}

func executeCopyFilesAction(ctx context.Context, rawPath string, rawPaths []string, lang string) fileActionRunResult {
	candidates := make([]string, 0, len(rawPaths)+1)
	if strings.TrimSpace(rawPath) != "" {
		candidates = append(candidates, rawPath)
	}
	candidates = append(candidates, rawPaths...)
	valid := make([]string, 0, min(len(candidates), fileActionMaxBatchPaths))
	seen := make(map[string]struct{}, len(candidates))
	for _, item := range candidates {
		if len(valid) >= fileActionMaxBatchPaths {
			break
		}
		p, err := resolveLocalFilePath(item)
		if err != nil {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		seen[p] = struct{}{}
		valid = append(valid, p)
	}
	if len(valid) == 0 {
		return fileActionRunResult{OK: false, Message: msgNoFilesToCopy.Text(lang)}
	}
	if err := platformCopyFilesToClipboard(ctx, valid); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgCopyFilesFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{
		OK:      true,
		Message: fmt.Sprintf(msgFilesCopied.Text(lang, len(valid)), len(valid)),
	}
}

func executeSingleFileAction(ctx context.Context, op, rawPath, appPath, lang string) fileActionRunResult {
	target, err := resolveLocalFilePath(rawPath)
	if err != nil {
		return fileActionRunResult{OK: false, Message: msgInvalidFilePath.Text(lang)}
	}
	if op == "copy_path" {
		if err := platformCopyTextToClipboard(ctx, target); err != nil {
			return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgCopyPathFailed.Text(lang), err.Error())}
		}
		return fileActionRunResult{OK: true, Message: msgPathCopied.Text(lang)}
	}
	info, err := os.Stat(target)
	if err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgFileNotFound.Text(lang), filepath.Base(target))}
	}
	switch op {
	case "reveal":
		return runRevealAction(ctx, target, lang)
	case "open":
		return runOpenAction(ctx, target, info, "", lang)
	case "open_with":
		return runOpenAction(ctx, target, info, appPath, lang)
	case "copy_file":
		return runCopyFileAction(ctx, target, lang)
	case "copy_content":
		return runCopyContentAction(ctx, target, info, lang)
	case "save_as":
		return runSaveAsAction(ctx, target, info, lang)
	default:
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgUnsupportedFileAction.Text(lang), op)}
	}
}

func runRevealAction(ctx context.Context, target, lang string) fileActionRunResult {
	if err := platformRevealFile(ctx, target); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgRevealFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{
		OK:      true,
		Message: fmt.Sprintf(msgFileRevealed.Text(lang), platformFileManagerLabel(lang)),
	}
}

func runOpenAction(ctx context.Context, target string, info os.FileInfo, appPath, lang string) fileActionRunResult {
	if isBlockedOpenTarget(target, info) {
		if err := platformRevealFile(ctx, target); err != nil {
			return fileActionRunResult{OK: false, Message: msgExecutionBlocked.Text(lang)}
		}
		return fileActionRunResult{
			OK:             true,
			FallbackReveal: true,
			Message:        fmt.Sprintf(msgRevealedInstead.Text(lang), platformFileManagerLabel(lang)),
		}
	}
	if appPath != "" {
		app, ok := validateAllowedOpenWithApp(ctx, target, appPath)
		if !ok {
			return fileActionRunResult{OK: false, Message: msgAppNotAllowed.Text(lang)}
		}
		if err := platformOpenFileWithApp(ctx, target, app.Path); err != nil {
			return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgOpenFailed.Text(lang), err.Error())}
		}
		return fileActionRunResult{
			OK:      true,
			Message: fmt.Sprintf(msgOpenedInApp.Text(lang), app.Name),
		}
	}
	if err := platformOpenFile(ctx, target); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgOpenFileFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{OK: true, Message: fmt.Sprintf(msgFileOpened.Text(lang), filepath.Base(target))}
}

func runCopyFileAction(ctx context.Context, target, lang string) fileActionRunResult {
	if err := platformCopyFilesToClipboard(ctx, []string{target}); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgCopyFileFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{
		OK:      true,
		Message: msgFileCopied.Text(lang),
	}
}

func runCopyContentAction(ctx context.Context, target string, info os.FileInfo, lang string) fileActionRunResult {
	if info.IsDir() || isSensitiveCopyContentTarget(target) || !isInspectableTextFile(target, info.Size()) {
		return runCopyFileAction(ctx, target, lang)
	}
	data, exceeded, err := limitio.ReadFile(target, fileActionMaxTextCopyBytes)
	if err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgReadContentFailed.Text(lang), err.Error())}
	}
	if exceeded {
		return runCopyFileAction(ctx, target, lang)
	}
	if err := platformCopyTextToClipboard(ctx, string(data)); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgCopyContentFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{
		OK:      true,
		Message: msgContentCopied.Text(lang),
	}
}

func runSaveAsAction(ctx context.Context, target string, info os.FileInfo, lang string) fileActionRunResult {
	if !fileActionSaveAsBusy.CompareAndSwap(false, true) {
		return fileActionRunResult{OK: false, Message: msgSaveAsBusy.Text(lang)}
	}
	defer fileActionSaveAsBusy.Store(false)

	dest, cancelled, err := platformPromptSaveAs(ctx, target, lang)
	if err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgSaveAsFailed.Text(lang), err.Error())}
	}
	if cancelled || strings.TrimSpace(dest) == "" {
		return fileActionRunResult{OK: true, Cancelled: true, Message: msgSaveAsCanceled.Text(lang)}
	}
	destClean := filepath.Clean(dest)
	if sameLocalPath(target, destClean) {
		return fileActionRunResult{OK: true, DestPath: destClean, Message: msgSameDestination.Text(lang)}
	}
	if err := copyLocalTargetSafely(target, destClean, info); err != nil {
		return fileActionRunResult{OK: false, Message: fmt.Sprintf(msgSaveFileFailed.Text(lang), err.Error())}
	}
	return fileActionRunResult{
		OK:       true,
		DestPath: destClean,
		Message:  fmt.Sprintf(msgSavedAs.Text(lang), filepath.Base(destClean)),
	}
}

func getCachedOpenWithApps(ctx context.Context, resolved string) (*fileActionOpenApp, []fileActionOpenApp) {
	ext := strings.ToLower(filepath.Ext(resolved))
	cacheKey := "file:" + resolved
	if ext != "" {
		cacheKey = "ext:" + ext
	}
	now := time.Now()
	openWithAppsMu.Lock()
	if entry, ok := openWithAppsCache[cacheKey]; ok && now.Sub(entry.ts) < fileActionAppsCacheTTL {
		openWithAppsMu.Unlock()
		return cloneOpenApp(entry.defaultApp), append([]fileActionOpenApp(nil), entry.apps...)
	}
	if pending, ok := openWithAppsPending[cacheKey]; ok {
		openWithAppsMu.Unlock()
		select {
		case <-pending.done:
			return cloneOpenApp(pending.defaultApp), append([]fileActionOpenApp(nil), pending.apps...)
		case <-ctx.Done():
			return nil, nil
		}
	}
	pending := &openWithAppsInFlight{done: make(chan struct{})}
	openWithAppsPending[cacheKey] = pending
	openWithAppsMu.Unlock()

	defApp, apps := platformListOpenWithApps(ctx, resolved)

	openWithAppsMu.Lock()
	pending.defaultApp = cloneOpenApp(defApp)
	pending.apps = append([]fileActionOpenApp(nil), apps...)
	close(pending.done)
	delete(openWithAppsPending, cacheKey)
	if len(apps) > 0 || defApp != nil {
		if len(openWithAppsCache) >= fileActionAppsCacheLimit {
			clear(openWithAppsCache)
		}
		openWithAppsCache[cacheKey] = openWithAppsCacheEntry{
			ts:         time.Now(),
			defaultApp: cloneOpenApp(defApp),
			apps:       append([]fileActionOpenApp(nil), apps...),
		}
	}
	openWithAppsMu.Unlock()
	return cloneOpenApp(defApp), append([]fileActionOpenApp(nil), apps...)
}

func validateAllowedOpenWithApp(ctx context.Context, target, appPath string) (fileActionOpenApp, bool) {
	cleanApp := filepath.Clean(strings.TrimSpace(appPath))
	if cleanApp == "" || !filepath.IsAbs(cleanApp) {
		return fileActionOpenApp{}, false
	}
	_, apps := getCachedOpenWithApps(ctx, target)
	for _, app := range apps {
		if filepath.Clean(app.Path) == cleanApp {
			if _, err := os.Stat(cleanApp); err == nil {
				return app, true
			}
			return fileActionOpenApp{}, false
		}
	}
	return fileActionOpenApp{}, false
}
