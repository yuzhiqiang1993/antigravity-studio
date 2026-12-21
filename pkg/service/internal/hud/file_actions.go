package hud

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	if !isFileActionsEnabled(cfgStore) {
		return "", hudLocalizedError(cfgStore, "聊天文件快捷菜单已关闭", "Chat file actions are disabled")
	}
	lang := CurrentLanguage(cfgStore)
	resolved, err := resolveLocalFilePath(rawPath)
	if err != nil {
		return "", hudLocalizedError(cfgStore, "无效的本地文件路径", "Invalid local file path")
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
	if !isFileActionsEnabled(cfgStore) {
		return "", hudLocalizedError(cfgStore, "聊天文件快捷菜单已关闭", "Chat file actions are disabled")
	}
	lang := CurrentLanguage(cfgStore)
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
		base.SizeFormatted = model.LocalizedText(lang, "文件夹", "Folder")
	} else {
		base.SizeFormatted = formatFileActionSize(info.Size())
		base.IsText = isInspectableTextFile(resolved, info.Size())
	}
	if blocked {
		base.OpenBlocked = true
		base.OpenBlockedReason = model.LocalizedText(
			lang,
			"安全保护：可执行文件请通过文件管理器手动打开",
			"Protected: open executable files manually from your file manager",
		)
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
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "没有可复制的本地文件", "No valid local files to copy")}
	}
	if err := platformCopyFilesToClipboard(ctx, valid); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "批量复制文件失败: ", "Failed to copy files: ") + err.Error()}
	}
	return fileActionRunResult{
		OK: true,
		Message: model.LocalizedText(
			lang,
			fmt.Sprintf("已复制 %d 个文件，可直接粘贴", len(valid)),
			fmt.Sprintf("Copied %d files to clipboard", len(valid)),
		),
	}
}

func executeSingleFileAction(ctx context.Context, op, rawPath, appPath, lang string) fileActionRunResult {
	target, err := resolveLocalFilePath(rawPath)
	if err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "无效的本地文件路径", "Invalid local file path")}
	}
	if op == "copy_path" {
		if err := platformCopyTextToClipboard(ctx, target); err != nil {
			return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "复制路径失败: ", "Failed to copy path: ") + err.Error()}
		}
		return fileActionRunResult{OK: true, Message: model.LocalizedText(lang, "已复制路径", "Copied path")}
	}
	info, err := os.Stat(target)
	if err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "找不到本地文件: ", "File not found: ") + filepath.Base(target)}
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
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "不支持的文件操作: ", "Unsupported file action: ") + op}
	}
}

func runRevealAction(ctx context.Context, target, lang string) fileActionRunResult {
	if err := platformRevealFile(ctx, target); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "打开文件管理器失败: ", "Failed to reveal file: ") + err.Error()}
	}
	return fileActionRunResult{
		OK:      true,
		Message: model.LocalizedText(lang, fmt.Sprintf("已在%s中显示", platformFileManagerLabel(lang)), fmt.Sprintf("Revealed in %s", platformFileManagerLabel(lang))),
	}
}

func runOpenAction(ctx context.Context, target string, info os.FileInfo, appPath, lang string) fileActionRunResult {
	if isBlockedOpenTarget(target, info) {
		if err := platformRevealFile(ctx, target); err != nil {
			return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "出于安全考虑已拦截直接运行", "Blocked direct execution for safety")}
		}
		return fileActionRunResult{
			OK:             true,
			FallbackReveal: true,
			Message: model.LocalizedText(
				lang,
				fmt.Sprintf("安全保护：未直接运行，已在%s中定位", platformFileManagerLabel(lang)),
				fmt.Sprintf("Safety guard: revealed in %s instead of executing", platformFileManagerLabel(lang)),
			),
		}
	}
	if appPath != "" {
		app, ok := validateAllowedOpenWithApp(ctx, target, appPath)
		if !ok {
			return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "所选打开方式不在本机关联应用列表中", "Selected app is not an authorized handler for this file")}
		}
		if err := platformOpenFileWithApp(ctx, target, app.Path); err != nil {
			return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "打开失败: ", "Failed to open: ") + err.Error()}
		}
		return fileActionRunResult{
			OK:      true,
			Message: model.LocalizedText(lang, fmt.Sprintf("已在 %s 中打开", app.Name), fmt.Sprintf("Opened in %s", app.Name)),
		}
	}
	if err := platformOpenFile(ctx, target); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "打开文件失败: ", "Failed to open file: ") + err.Error()}
	}
	return fileActionRunResult{OK: true, Message: model.LocalizedText(lang, "已打开: ", "Opened: ") + filepath.Base(target)}
}

func runCopyFileAction(ctx context.Context, target, lang string) fileActionRunResult {
	if err := platformCopyFilesToClipboard(ctx, []string{target}); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "复制文件失败: ", "Failed to copy file: ") + err.Error()}
	}
	return fileActionRunResult{
		OK:      true,
		Message: model.LocalizedText(lang, "已复制文件，可直接粘贴", "Copied file to clipboard"),
	}
}

func runCopyContentAction(ctx context.Context, target string, info os.FileInfo, lang string) fileActionRunResult {
	if info.IsDir() || !isInspectableTextFile(target, info.Size()) {
		return runCopyFileAction(ctx, target, lang)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "读取文件内容失败: ", "Failed to read file: ") + err.Error()}
	}
	if err := platformCopyTextToClipboard(ctx, string(data)); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "复制文件内容失败: ", "Failed to copy content: ") + err.Error()}
	}
	return fileActionRunResult{
		OK:      true,
		Message: model.LocalizedText(lang, "已复制文件内容", "Copied file content"),
	}
}

func runSaveAsAction(ctx context.Context, target string, info os.FileInfo, lang string) fileActionRunResult {
	if !fileActionSaveAsBusy.CompareAndSwap(false, true) {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "已有另存为窗口正在打开", "A Save As dialog is already open")}
	}
	defer fileActionSaveAsBusy.Store(false)

	dest, cancelled, err := platformPromptSaveAs(ctx, target, lang)
	if err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "另存为失败: ", "Save As failed: ") + err.Error()}
	}
	if cancelled || strings.TrimSpace(dest) == "" {
		return fileActionRunResult{OK: true, Cancelled: true, Message: model.LocalizedText(lang, "已取消另存为", "Save As cancelled")}
	}
	destClean := filepath.Clean(dest)
	if sameLocalPath(target, destClean) {
		return fileActionRunResult{OK: true, DestPath: destClean, Message: model.LocalizedText(lang, "目标与原文件相同，无需重复保存", "Destination matches source file")}
	}
	if err := copyLocalTargetSafely(target, destClean, info); err != nil {
		return fileActionRunResult{OK: false, Message: model.LocalizedText(lang, "保存文件失败: ", "Failed to save file: ") + err.Error()}
	}
	return fileActionRunResult{
		OK:       true,
		DestPath: destClean,
		Message:  model.LocalizedText(lang, "已另存为: ", "Saved as: ") + filepath.Base(destClean),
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
