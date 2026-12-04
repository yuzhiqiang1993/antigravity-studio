package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// VerifyDownloadedArtifact revalidates manifest metadata and the on-disk digest.
func VerifyDownloadedArtifact(artifact model.DownloadedUpdateArtifact) error {
	return verifyDownloadedArtifact(artifact, releaseSigningPublicKeyPEM)
}

func verifyDownloadedArtifact(artifact model.DownloadedUpdateArtifact, publicKey string) error {
	if artifact.FilePath == "" {
		return errors.New("更新包路径为空")
	}
	info, err := os.Stat(artifact.FilePath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	if artifact.Manifest == nil || len(artifact.ManifestBytes) == 0 || len(artifact.Signature) == 0 {
		return errors.New("更新签名材料不完整")
	}
	digest, err := fileSHA256(artifact.FilePath)
	if err != nil {
		return err
	}
	if artifact.DownloadSHA != "" && !strings.EqualFold(digest, artifact.DownloadSHA) {
		return errors.New("更新包内容已发生变化")
	}
	if err := verifyManifestSignature(artifact.ManifestBytes, artifact.Signature, publicKey); err != nil {
		return err
	}
	manifest, err := resolveSignedManifestEntry(artifact.ManifestBytes, artifact.Manifest.AssetName)
	if err != nil || manifest != *artifact.Manifest {
		return errors.New("更新清单与已签名内容不一致")
	}
	return verifyArtifactWithDigest(artifact.FilePath, digest, manifest, manifest.AssetName, false)
}

// LaunchInstaller requests opening an installer, not successful installation.
// Linux archives, debs and AppImages are never executed here.
func LaunchInstaller(path string) error {
	return launchInstaller(path, runtime.GOOS, runtime.GOARCH, func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		if runtime.GOOS == "darwin" {
			// Wait for the opener, not the application, so open failures reach the UI.
			return cmd.Run()
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		// Windows Setup must outlive this app; release its handle without waiting.
		return cmd.Process.Release()
	})
}

func launchInstaller(path, goos, goarch string, start func(string, ...string) error) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	if !canLaunchInstaller(goos, goarch, filepath.Base(path)) {
		return fmt.Errorf("更新包 %s 不支持自动安装，请手动安装", filepath.Base(path))
	}
	if goos == "darwin" {
		return start("open", path)
	}
	// Execute the Setup binary directly: cmd /c start would reinterpret path data.
	return start(path)
}

var installerNamePattern = regexp.MustCompile(`^Antigravity Studio (?:Setup )?(` + releaseVersionExpression + `)(?: (amd64|arm64))?\.(?:dmg|exe)$`)
var publishedInstallerNamePattern = regexp.MustCompile(`^Antigravity-Studio-(` + releaseVersionExpression + `)-(?:macos|windows)-(?:arm64|x64)\.(?:dmg|exe)$`)

// MyGo 0.7 起的打包产物命名：架构后缀可省略（universal）。
var (
	mygoInstallerNamePattern = regexp.MustCompile(`^antigravity-studio(?:-setup)?-(` + releaseVersionExpression + `)-(amd64|arm64)\.(?:dmg|exe)$`)
	mygoUniversalNamePattern = regexp.MustCompile(`^antigravity-studio(?:-setup)?-(` + releaseVersionExpression + `)\.(?:dmg|exe)$`)
)

// mygoInstallerVersion 解析 MyGo 0.7 产物名中的版本号。
// 版本本身可能带连字符后缀，所以先试带架构的形式，再回退到无架构形式。
func mygoInstallerVersion(name string) (string, bool) {
	if match := mygoInstallerNamePattern.FindStringSubmatch(name); match != nil {
		return match[1], true
	}
	if match := mygoUniversalNamePattern.FindStringSubmatch(name); match != nil &&
		!strings.HasSuffix(match[1], "-amd64") && !strings.HasSuffix(match[1], "-arm64") {
		return match[1], true
	}
	return "", false
}

func canLaunchInstaller(goos, goarch, name string) bool {
	if goos != "darwin" && goos != "windows" {
		return false
	}
	match := installerNamePattern.FindStringSubmatch(name)
	if match == nil {
		match = publishedInstallerNamePattern.FindStringSubmatch(name)
	}
	if match != nil {
		return slices.Contains(platformAssetNames(match[1], goos, goarch), name)
	}
	version, ok := mygoInstallerVersion(name)
	if !ok {
		return false
	}
	return slices.Contains(platformAssetNames(version, goos, goarch), name)
}

// CanAutoInstall 判断当前平台是否支持静默覆盖安装。
func CanAutoInstall(assetName string) bool {
	return canAutoInstall(runtime.GOOS, runtime.GOARCH, assetName)
}

func canAutoInstall(goos, goarch, name string) bool {
	if !canLaunchInstaller(goos, goarch, name) {
		return false
	}
	switch goos {
	case "darwin":
		return strings.HasSuffix(strings.ToLower(name), ".dmg")
	case "windows":
		return strings.HasSuffix(strings.ToLower(name), ".exe")
	}
	return false
}

// AutoInstall 静默覆盖安装并准备重启。
//
// macOS：写接力脚本（等当前进程退出后挂载 DMG → ditto 覆盖 → 重启应用）→ 启动脚本。
// Windows：写接力脚本（等当前进程退出后 NSIS /S 静默安装 → 重启应用）→ 启动脚本。
// 调用方应在此函数成功后立即退出当前应用。
func AutoInstall(artifactPath string) error {
	return autoInstall(artifactPath, runtime.GOOS, os.Getpid())
}

func autoInstall(artifactPath, goos string, pid int) error {
	info, err := os.Stat(artifactPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("更新包不存在或为空")
	}
	switch goos {
	case "darwin":
		return autoInstallDarwin(artifactPath, pid)
	case "windows":
		return autoInstallWindows(artifactPath, pid)
	default:
		return fmt.Errorf("当前平台 %s 不支持自动安装", goos)
	}
}

func buildDarwinUpdateScript() string {
	return `#!/bin/bash
set -euo pipefail

LOG_FILE="${TMPDIR:-/tmp}/antigravity_update.log"
MOUNT_POINT=""
STAGING_APP=""
FAIL_REASON=""
log_msg() {
  printf '[%s] %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$1" >> "$LOG_FILE" 2>/dev/null || true
}
cleanup() {
  local rc=$?
  if [ -n "${STAGING_APP:-}" ] && [ -e "$STAGING_APP" ]; then
    rm -rf "$STAGING_APP" 2>/dev/null || true
  fi
  if [ -n "${MOUNT_POINT:-}" ]; then
    hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true
  fi
  if [ "$rc" -ne 0 ]; then
    log_msg "自动安装失败 (code=$rc): ${FAIL_REASON:-未知错误}"
    osascript -e 'on run argv' \
      -e 'display dialog ("Antigravity Studio 自动更新失败，请手动打开安装包完成升级。" & return & return & "安装包：" & (item 1 of argv) & return & "日志：" & (item 2 of argv)) with title "更新失败" buttons {"好"} default button "好" with icon caution' \
      -e 'end run' "${ANTIGRAVITY_DMG_PATH:-}" "$LOG_FILE" >/dev/null 2>&1 || true
  fi
  rm -f "$0" 2>/dev/null || true
}
trap cleanup EXIT

if [ -z "${ANTIGRAVITY_UPDATE_PID:-}" ] || [ -z "${ANTIGRAVITY_DMG_PATH:-}" ] || \
   [ -z "${ANTIGRAVITY_INSTALL_DIR:-}" ] || [ -z "${ANTIGRAVITY_APP_NAME:-}" ]; then
  FAIL_REASON="环境变量不完整"
  exit 1
fi
log_msg "=== macOS 更新接力开始 pid=${ANTIGRAVITY_UPDATE_PID} ==="

for _ in $(seq 1 60); do
  kill -0 "$ANTIGRAVITY_UPDATE_PID" 2>/dev/null || break
  sleep 0.5
done
if kill -0 "$ANTIGRAVITY_UPDATE_PID" 2>/dev/null; then
  FAIL_REASON="等待旧进程退出超时"
  exit 1
fi

FAIL_REASON="挂载更新镜像失败"
MOUNT_POINT=$(hdiutil attach -nobrowse -readonly -noverify "$ANTIGRAVITY_DMG_PATH" -plist 2>/dev/null | \
  grep -A1 '<key>mount-point</key>' | grep '<string>' | sed 's/.*<string>\(.*\)<\/string>/\1/' | head -n 1)
if [ -z "$MOUNT_POINT" ]; then
  exit 1
fi

SRC_APP=""
for app in "$MOUNT_POINT"/*.app; do
  if [ -d "$app" ]; then
    SRC_APP="$app"
    break
  fi
done
if [ -z "$SRC_APP" ]; then
  FAIL_REASON="镜像内未找到 .app 应用包"
  exit 1
fi

TARGET_APP="${ANTIGRAVITY_INSTALL_DIR}/${ANTIGRAVITY_APP_NAME}"
STAGING_APP="${ANTIGRAVITY_INSTALL_DIR}/.${ANTIGRAVITY_APP_NAME}.staging.$$"
rm -rf "$STAGING_APP" 2>/dev/null || true

# 先完整拷贝至同目录临时包，确认写入权限与磁盘空间充足后再替换旧版本
FAIL_REASON="拷贝新版本至安装目录失败"
ditto "$SRC_APP" "$STAGING_APP"

BACKUP_APP=""
if [ -d "$TARGET_APP" ]; then
  TRASH_APP="${HOME}/.Trash/${ANTIGRAVITY_APP_NAME}_$(date +%s)_$$"
  if mv "$TARGET_APP" "$TRASH_APP" 2>/dev/null; then
    BACKUP_APP="$TRASH_APP"
  else
    BACKUP_APP="${ANTIGRAVITY_INSTALL_DIR}/.${ANTIGRAVITY_APP_NAME}.backup.$$"
    rm -rf "$BACKUP_APP" 2>/dev/null || true
    mv "$TARGET_APP" "$BACKUP_APP"
  fi
fi

FAIL_REASON="替换旧版本应用失败"
if ! mv "$STAGING_APP" "$TARGET_APP"; then
  if [ -n "$BACKUP_APP" ] && [ -d "$BACKUP_APP" ] && [ ! -e "$TARGET_APP" ]; then
    mv "$BACKUP_APP" "$TARGET_APP" 2>/dev/null || true
  fi
  exit 1
fi
STAGING_APP=""
if [[ "${BACKUP_APP:-}" == "${ANTIGRAVITY_INSTALL_DIR}/."* ]]; then
  rm -rf "$BACKUP_APP" 2>/dev/null || true
fi

hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true
MOUNT_POINT=""
FAIL_REASON=""
log_msg "安装成功，正在重启 ${TARGET_APP}"
open "$TARGET_APP"
`
}

// checkDarwinInstallDirWritable 在退出当前进程前验证安装目录可写，避免只读 DMG 或 AppTranslocation 导致退出后安装失败。
func checkDarwinInstallDirWritable(appBundlePath, installDir string) error {
	if strings.Contains(appBundlePath, "/AppTranslocation/") || strings.HasPrefix(installDir, "/Volumes/") {
		return errors.New("应用正从只读镜像或临时目录运行，无法直接覆盖")
	}
	probe, err := os.CreateTemp(installDir, ".antigravity_update_write_probe_*")
	if err != nil {
		return fmt.Errorf("应用所在目录（%s）没有写入权限", installDir)
	}
	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)
	return nil
}

// autoInstallDarwin 挂载 DMG、查找 .app、写接力脚本并以 detached 进程启动。
func autoInstallDarwin(dmgPath string, pid int) error {
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前应用路径失败: %w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(execPath); evalErr == nil && resolved != "" {
		execPath = resolved
	}
	appBundlePath := execPath
	for i := 0; i < 4; i++ {
		appBundlePath = filepath.Dir(appBundlePath)
		if strings.HasSuffix(appBundlePath, ".app") {
			break
		}
	}
	if !strings.HasSuffix(appBundlePath, ".app") {
		return errors.New("未找到当前应用的 .app 安装路径")
	}
	installDir := filepath.Dir(appBundlePath)
	if err := checkDarwinInstallDirWritable(appBundlePath, installDir); err != nil {
		return err
	}
	appBundleName := filepath.Base(appBundlePath)

	tmpFile, err := os.CreateTemp("", "antigravity_update_install_*.sh")
	if err != nil {
		return fmt.Errorf("创建安装脚本失败: %w", err)
	}
	scriptPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(buildDarwinUpdateScript()); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(scriptPath)
		return fmt.Errorf("写入安装脚本失败: %w", err)
	}
	if err := tmpFile.Chmod(0o755); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(scriptPath)
		return fmt.Errorf("设置安装脚本权限失败: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("关闭安装脚本失败: %w", err)
	}

	cmd := exec.Command("/bin/bash", scriptPath)
	cmd.Env = append(
		os.Environ(),
		fmt.Sprintf("ANTIGRAVITY_UPDATE_PID=%d", pid),
		"ANTIGRAVITY_DMG_PATH="+dmgPath,
		"ANTIGRAVITY_INSTALL_DIR="+installDir,
		"ANTIGRAVITY_APP_NAME="+appBundleName,
	)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("启动安装脚本失败: %w", err)
	}
	return cmd.Process.Release()
}

// escapePowerShellSingleQuote 转义 PowerShell 单引号字符串内的单引号。
func escapePowerShellSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func windowsDir(p string) string {
	idx := strings.LastIndex(p, `\`)
	if idx >= 0 {
		return p[:idx]
	}
	return filepath.Dir(p)
}

// buildWindowsUpdateScript 构造 Windows 下 NSIS 静默更新接力 PowerShell 脚本。
//
// 核心设计：
// 1. 等待主进程退出（最多 30 秒），超时强杀；
// 2. 缓冲等待 1000ms 避开 Windows 内核句柄释放与防病毒软件后置扫描的死锁窗口；
// 3. 严格遵循 NSIS 规范传入 /S /D=<installDir>，确保覆盖当前应用运行目录；
// 4. 严格校验安装器退出码 $setup.ExitCode：仅在成功（0）时拉起新版本；
// 5. 若安装失败，记录日志至 %TEMP%\antigravity_update.log 并弹窗提示，坚决阻断重启旧程序以避免误导。
func buildWindowsUpdateScript(pid int, exePath, appExe string) string {
	installDir := windowsDir(appExe)
	escExePath := escapePowerShellSingleQuote(exePath)
	escAppExe := escapePowerShellSingleQuote(appExe)
	escInstallDir := escapePowerShellSingleQuote(installDir)

	script := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$logFile = Join-Path $env:TEMP 'antigravity_update.log'

function Write-UpdateLog($msg) {
    $timestamp = Get-Date -Format 'yyyy-MM-dd HH:mm:ss'
    Add-Content -Path $logFile -Value "[$timestamp] $msg" -Encoding UTF8 -ErrorAction SilentlyContinue
}

Write-UpdateLog "=== Antigravity Studio 更新接力开始 ==="
Write-UpdateLog "目标进程 PID: %d"
Write-UpdateLog "安装包路径: '%s'"
Write-UpdateLog "目标安装目录: '%s'"
Write-UpdateLog "目标应用可执行文件: '%s'"

# 1. 等待目标进程退出（最多 30 秒，超时强杀）
$proc = $null
try { $proc = Get-Process -Id %d -ErrorAction SilentlyContinue } catch {}
if ($proc) {
    try {
        if (-not $proc.WaitForExit(30000)) {
            Write-UpdateLog "等待进程退出超时(30s)，尝试强制终止"
            Stop-Process -Id %d -Force -ErrorAction SilentlyContinue
        }
    } catch {}
}

# 2. 缓冲等待内核释放文件写句柄与安全软件退出扫描
Start-Sleep -Milliseconds 1000

# 3. 启动 NSIS 静默安装，并通过 /D= 显式指定安装目录（注：NSIS 规范要求 /D 为末尾参数且不可加引号）
$installerPath = '%s'
$installDir = '%s'
$appExe = '%s'
$setupArgs = "/S /D=$installDir"

function Show-UpdateError($reason) {
    try {
        $wshell = New-Object -ComObject Wscript.Shell
        $msg = @(
            "Antigravity Studio 自动更新失败 ($reason)。"
            ""
            "安装包路径:"
            $installerPath
            ""
            "日志路径:"
            $logFile
            ""
            "您可以手动运行安装包完成升级。"
        ) -join [Environment]::NewLine
        [void]$wshell.Popup($msg, 0, "更新失败", 0x10)
    } catch {}
}

try {
    Write-UpdateLog "执行安装器: $installerPath $setupArgs"
    $setup = Start-Process -FilePath $installerPath -ArgumentList $setupArgs -PassThru -Wait
    $exitCode = $setup.ExitCode
    Write-UpdateLog "安装器执行完毕，退出码: $exitCode"

    # 4. 根据退出码决定重启或报错
    if ($exitCode -eq 0) {
        Write-UpdateLog "安装成功，重启应用: $appExe"
        if (Test-Path $appExe) {
            Start-Process -FilePath $appExe
        } else {
            Write-UpdateLog "警告: 安装完成后未找到可执行文件: $appExe"
        }
    } else {
        Write-UpdateLog "安装失败，退出码: $exitCode，阻断自动重启"
        Show-UpdateError "退出码: $exitCode"
    }
} catch {
    $errMsg = $_.Exception.Message
    Write-UpdateLog "启动或执行安装器异常: $errMsg"
    Show-UpdateError $errMsg
} finally {
    # 5. 清理脚本自身
    Remove-Item -Path $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue
}
`,
		pid,
		escExePath,
		escInstallDir,
		escAppExe,
		pid,
		pid,
		escExePath,
		escInstallDir,
		escAppExe,
	)
	// Windows PowerShell 5.1 读取无 BOM 的 .ps1 会按系统 ANSI 代码页（如简体中文 CP936/GBK）解码，
	// 必须写入 UTF-8 BOM 并使用 CRLF 换行，防止中文字符吞掉换行符引发解析中止或弹窗乱码。
	return "\ufeff" + strings.ReplaceAll(script, "\n", "\r\n")
}

// autoInstallWindows 写 PowerShell 接力脚本：等待当前进程退出 → NSIS /S 静默安装 → 重启应用。
func autoInstallWindows(exePath string, pid int) error {
	// 获取当前可执行文件路径，安装完成后用于重启
	appExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前应用路径失败: %w", err)
	}

	scriptContent := buildWindowsUpdateScript(pid, exePath, appExe)

	tmpFile, err := os.CreateTemp("", "antigravity_update_install_*.ps1")
	if err != nil {
		return fmt.Errorf("创建安装脚本失败: %w", err)
	}
	scriptPath := tmpFile.Name()
	if _, err := tmpFile.WriteString(scriptContent); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(scriptPath)
		return fmt.Errorf("写入安装脚本失败: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("关闭安装脚本失败: %w", err)
	}

	cmd := exec.Command("powershell", "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("启动安装脚本失败: %w", err)
	}
	// 脚本以 detached 进程运行，不等待
	return cmd.Process.Release()
}
