package host

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

var (
	cliLauncherMu          sync.RWMutex
	cliLauncherDirOverride string
)

// SetCliLauncherDirOverride 设置 CLI 启动器目录覆盖（主要供测试隔离使用）
func SetCliLauncherDirOverride(dir string) {
	cliLauncherMu.Lock()
	defer cliLauncherMu.Unlock()
	cliLauncherDirOverride = dir
}

// GetDefaultCliLauncherPath 获取推荐的 agy-studio 启动器脚本路径
func GetDefaultCliLauncherPath() string {
	cliLauncherMu.RLock()
	override := cliLauncherDirOverride
	cliLauncherMu.RUnlock()

	if override != "" {
		if runtime.GOOS == "windows" {
			return filepath.Join(override, "agy-studio.cmd")
		}
		return filepath.Join(override, "agy-studio")
	}

	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(localAppData, "agy", "bin", "agy-studio.cmd")
	}

	return filepath.Join(home, ".local", "bin", "agy-studio")
}

// UninstallCliLauncher 安全卸载 agy-studio 启动脚本
func UninstallCliLauncher() error {
	path := GetDefaultCliLauncherPath()
	paths := cliLauncherFiles(path)
	for _, file := range paths {
		data, existed, err := readOwnedCliLauncher(file)
		if err != nil {
			return err
		}
		// 卸载 CMP 旧版脚本前同样留档，避免升级用户失去唯一的启动入口。
		if existed && !ownedCliLauncher(data) && legacyCmpCliLauncher(data) {
			if err := backupLegacyCmpLauncher(file, data); err != nil {
				return err
			}
		}
	}
	// Remove the entry first so a partially uninstalled launcher cannot run.
	for i := len(paths) - 1; i >= 0; i-- {
		if err := os.Remove(paths[i]); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("删除启动器脚本失败: %w", err)
		}
	}
	return nil
}

// IsCliLauncherInstalled 检查启动器脚本是否已安装且可执行
func IsCliLauncherInstalled() bool {
	path := GetDefaultCliLauncherPath()
	_, exists, err := readOwnedCliLauncher(path)
	if err != nil || !exists {
		return false
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" {
		return fi.Mode()&0111 != 0
	}
	_, exists, err = readOwnedCliLauncher(path + ".ps1")
	return err == nil && exists
}

const cliLauncherMarker = "ANTIGRAVITY_STUDIO_CLI_LAUNCHER_V2"

// CMP（Kotlin / Compose）版启动器的模板头与收据文件名。
// 三个模板头取自 archive/cmp 分支 CliHostManager 的 generatePosixLauncherScript /
// generateWindowsLauncherScript / generateWindowsPowerShellScript，逐字匹配而非子串匹配，
// 避免把用户自建的同名脚本误判为可接管。
const (
	legacyCmpLauncherHeader   = "# Antigravity Studio CLI Launcher"
	legacyCmpPowerShellHeader = "# Antigravity Studio CLI Launcher (PowerShell)"
	legacyCmpCmdHeader        = "rem Antigravity Studio CLI Launcher (CMD)"
	legacyCmpLauncherReceipt  = "host-launch-ownership.json"
	legacyCmpLauncherMaxSize  = 16 * 1024
)

func shellLiteral(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }

func buildCliLauncher(goos, executable, receipt string, port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid CLI proxy port")
	}
	if !filepath.IsAbs(executable) || !filepath.IsAbs(receipt) || strings.ContainsAny(executable+receipt, "\r\n\x00") {
		return "", fmt.Errorf("CLI launcher requires absolute, single-line paths")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", port)
	if goos == "windows" {
		if strings.ContainsAny(executable, `"`) {
			return "", fmt.Errorf("invalid Windows CLI path")
		}
		return buildWindowsCliLauncherEntry(), nil
	}
	return fmt.Sprintf("#!/bin/sh\n# %s\nif ! awk -v expected=%s %s %s; then\n  echo '[Studio] CLI integration disabled or receipt unreadable.' >&2\n  exit 1\nfi\nunset ANTIGRAVITY_LS_ADDRESS ANTIGRAVITY_CSRF_TOKEN ANTIGRAVITY_AGENT ANTIGRAVITY_AGENTAPI_EXE\nexport CLOUD_CODE_URL=%s\nexec %s \"$@\"\n", cliLauncherMarker, shellLiteral(endpoint), shellLiteral(cliReceiptAwk), shellLiteral(receipt), shellLiteral(endpoint), shellLiteral(executable)), nil
}

// Validate the complete flat launch-receipt schema, not a matching substring.
// The schema contains only an integer and unescaped loopback URL strings; unknown
// fields/escapes/duplicates fail closed instead of requiring Python/jq on Linux.
const cliReceiptAwk = `{
 for (i=1; i<=length($0); i++) {
  c=substr($0,i,1)
  if (c=="\\" || length(text)>65536) { bad=1; exit }
  if (c=="\"") quoted=!quoted
  if (quoted || c !~ /[[:space:]]/) text=text c
 }
}
END {
 if (bad || quoted || text !~ /^\{.*\}$/) exit 1
 text=substr(text,2,length(text)-2)
 n=split(text,fields,",")
 for (i=1; i<=n; i++) {
  field=fields[i]
  if (field !~ /^"schema_version":1$/ && field !~ /^"(appEndpoint|cliEndpoint|ideEndpoint)":"(http:\/\/127[.]0[.]0[.]1:[0-9]+)?"$/) exit 1
  split(field,parts,"\"")
  key=parts[2]
  if (seen[key]++) exit 1
  if (key=="cliEndpoint" && parts[4]==expected) enabled=1
 }
 if (!seen["schema_version"] || !enabled) exit 1
}`

var legacyCliPort = regexp.MustCompile(`http://127\.0\.0\.1:[0-9]{1,5}`)

func ownedCliLauncher(data []byte) bool {
	text := string(data)
	if strings.HasPrefix(text, "#!/bin/sh\n# "+cliLauncherMarker+"\n") || strings.HasPrefix(text, "@echo off\r\nrem "+cliLauncherMarker+"\r\n") || strings.HasPrefix(text, "\ufeff# "+cliLauncherMarker+"\n") {
		return true
	}
	// Earlier Go launchers had no marker. Recognize the complete template, never
	// a substring in an unrelated user script.
	normalized := legacyCliPort.ReplaceAllString(text, "ENDPOINT")
	return normalized == "#!/usr/bin/env sh\nunset ANTIGRAVITY_LS_ADDRESS\nexport CLOUD_CODE_URL=\"ENDPOINT\"\nexec agy \"$@\"\n" || normalized == "@echo off\r\nset \"ANTIGRAVITY_LS_ADDRESS=\"\r\nset \"CLOUD_CODE_URL=ENDPOINT\"\r\nagy %*\r\n"
}

// legacyCmpCliLauncher 识别 CMP（Kotlin / Compose）版遗留的 agy-studio 启动脚本。
// CMP 版是 bash / CMD / PowerShell 模板、直接解析收据 JSON；Go 版改为 /bin/sh + awk 严格校验，
// 两者格式互不兼容。升级用户若不接管该文件，会被归属校验挡住而无法开启 CLI 接入。
// 判定依据是「模板头逐字匹配 + 收据文件名 + 解释器形状」三项同时成立。
func legacyCmpCliLauncher(data []byte) bool {
	if len(data) == 0 || len(data) > legacyCmpLauncherMaxSize {
		return false
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	if !strings.Contains(text, legacyCmpLauncherReceipt) {
		return false
	}
	lines := strings.SplitN(text, "\n", 3)
	if len(lines) < 2 {
		return false
	}
	first := strings.TrimSpace(strings.TrimSuffix(lines[0], "\r"))
	if first == legacyCmpPowerShellHeader {
		return true
	}
	switch strings.TrimSpace(strings.TrimSuffix(lines[1], "\r")) {
	case legacyCmpLauncherHeader:
		return strings.HasPrefix(first, "#!") &&
			(strings.Contains(first, "bash") || strings.HasSuffix(first, "/sh"))
	case legacyCmpCmdHeader:
		return strings.HasPrefix(strings.ToLower(first), "@echo off")
	}
	return false
}

// readOwnedCliLauncher 读取目标路径上的启动器并判定是否可接管。
// 可接管包括 Go 版自身（V2 标记或早期模板）与 CMP 旧版模板；后者在覆盖前会被单独备份。
func readOwnedCliLauncher(path string) ([]byte, bool, error) {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 128*1024 {
		return nil, true, fmt.Errorf("refusing to replace non-regular CLI launcher %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, true, err
	}
	return data, true, nil
}

// backupLegacyCmpLauncher 在接管前把 CMP 旧版启动器原样留存，便于用户回滚。
// 已存在备份时不覆盖，保留最早的一份，避免反复接入把原始脚本冲掉。
func backupLegacyCmpLauncher(path string, data []byte) error {
	backup := path + ".cmp.bak"
	file, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	log.Printf("[CLI] 已备份 CMP 旧版启动器: %s", backup)
	return nil
}

func writeCliLauncher(path string, data []byte) error {
	if err := store.WriteFileAtomically(path, data, true); err != nil {
		return err
	}
	return os.Chmod(path, 0700)
}

func cliTargetsLauncher(executable, launcher string) bool {
	if executable == launcher {
		return true
	}
	target, targetErr := os.Stat(executable)
	entry, entryErr := os.Stat(launcher)
	return targetErr == nil && entryErr == nil && os.SameFile(target, entry)
}

func enableCliLauncher(ownership *HostOwnershipStore, port int, custom string) error {
	installation, err := resolveHostInstallation(context.Background(), model.HostTypeCLI, custom)
	if err != nil {
		return err
	}
	path := GetDefaultCliLauncherPath()
	if cliTargetsLauncher(installation.Executable, path) {
		return fmt.Errorf("CLI launcher cannot target itself")
	}
	content, err := buildCliLauncher(runtime.GOOS, installation.Executable, ownership.LaunchFile(), port)
	if err != nil {
		return err
	}
	rollback, err := replaceCliLauncherFiles(path, content, installation.Executable, ownership.LaunchFile(), port)
	if err != nil {
		return err
	}
	// Migrate only our historical CLI environment owner; never establish a new one.
	if err := ownership.DisableEnvironment(model.HostTypeCLI); err != nil {
		return errors.Join(err, rollback())
	}
	if err := ownership.EnableLaunchIntegration(model.HostTypeCLI, port); err != nil {
		return errors.Join(err, rollback())
	}
	return nil
}

func cliLauncherFiles(path string) []string {
	if runtime.GOOS == "windows" {
		return []string{path + ".ps1", path}
	}
	return []string{path}
}

func replaceCliLauncherFiles(path, content, executable, receipt string, port int) (func() error, error) {
	paths := cliLauncherFiles(path)
	previous := make(map[string][]byte, len(paths))
	for _, file := range paths {
		data, existed, err := readOwnedCliLauncher(file)
		if err != nil {
			return nil, err
		}
		if existed {
			previous[file] = data
			if !ownedCliLauncher(data) {
				_ = backupLegacyCmpLauncher(file, data)
			}
		}
	}
	attempted := 0
	rollback := func() error {
		var failures []error
		for _, file := range paths[:attempted] {
			var err error
			if data, existed := previous[file]; existed {
				err = writeCliLauncher(file, data)
			} else {
				err = os.Remove(file)
				if os.IsNotExist(err) {
					err = nil
				}
			}
			failures = append(failures, err)
		}
		return errors.Join(failures...)
	}
	for _, file := range paths {
		data := content
		if file != path {
			data = buildWindowsCliLauncherHelper(executable, receipt, port)
		}
		attempted++
		if err := writeCliLauncher(file, []byte(data)); err != nil {
			return nil, errors.Join(err, rollback())
		}
	}
	return rollback, nil
}
