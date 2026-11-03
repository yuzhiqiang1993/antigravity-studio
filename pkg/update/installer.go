package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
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
	digest, err := fileSHA256(artifact.FilePath)
	if err != nil {
		return err
	}
	if artifact.DownloadSHA != "" && !equalFold(digest, artifact.DownloadSHA) {
		return errors.New("更新包内容已发生变化")
	}
	if artifact.Manifest != nil {
		if len(artifact.ManifestBytes) == 0 || len(artifact.Signature) == 0 {
			return errors.New("更新签名材料不完整")
		}
		if err := verifyManifestSignature(artifact.ManifestBytes, artifact.Signature, publicKey); err != nil {
			return err
		}
		manifest, err := model.DecodeUpdateManifest(artifact.ManifestBytes)
		if err != nil || manifest != *artifact.Manifest {
			return errors.New("更新清单与已签名内容不一致")
		}
		if err := verifyArtifact(artifact.FilePath, manifest, manifest.AssetName, false); err != nil {
			return err
		}
	}
	return nil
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
		for _, candidate := range platformAssetNames(match[1], goos, goarch) {
			if candidate == name {
				return true
			}
		}
		return false
	}
	version, ok := mygoInstallerVersion(name)
	if !ok {
		return false
	}
	for _, candidate := range platformAssetNames(version, goos, goarch) {
		if candidate == name {
			return true
		}
	}
	return false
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

// autoInstallDarwin 挂载 DMG、查找 .app、写接力脚本并以 detached 进程启动。
func autoInstallDarwin(dmgPath string, pid int) error {
	// 获取当前应用所在目录（通常是 /Applications）
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前应用路径失败: %w", err)
	}
	// MyGo 打包后 executable 位于 Antigravity Studio.app/Contents/MacOS/xxx
	// 需要向上找到 .app 目录
	appBundlePath := execPath
	for i := 0; i < 4; i++ {
		appBundlePath = filepath.Dir(appBundlePath)
		if strings.HasSuffix(appBundlePath, ".app") {
			break
		}
	}
	if !strings.HasSuffix(appBundlePath, ".app") {
		return errors.New("无法定位当前应用 .app 包路径")
	}
	installDir := filepath.Dir(appBundlePath)
	appBundleName := filepath.Base(appBundlePath)

	// 写接力脚本
	scriptContent := fmt.Sprintf(`#!/bin/bash
set -e
# 等待当前进程退出（最多 30 秒）
for i in $(seq 1 60); do
  kill -0 %d 2>/dev/null || break
  sleep 0.5
done

# 挂载 DMG（静默、只读）
MOUNT_POINT=$(hdiutil attach -nobrowse -readonly -noverify "%s" -plist 2>/dev/null | \
  grep -A1 '<key>mount-point</key>' | grep '<string>' | sed 's/.*<string>\(.*\)<\/string>/\1/')

if [ -z "$MOUNT_POINT" ]; then
  exit 1
fi

# 在挂载点查找 .app
SRC_APP=""
for app in "$MOUNT_POINT"/*.app; do
  if [ -d "$app" ]; then
    SRC_APP="$app"
    break
  fi
done

if [ -z "$SRC_APP" ]; then
  hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true
  exit 1
fi

# 旧版本移入回收站（保留回退能力）
if [ -d "%s/%s" ]; then
  mv "%s/%s" "$HOME/.Trash/%s_$(date +%%s)" 2>/dev/null || rm -rf "%s/%s"
fi

# 使用 ditto 拷贝（保留代码签名、扩展属性和权限）
ditto "$SRC_APP" "%s/%s"

# 卸载 DMG
hdiutil detach "$MOUNT_POINT" -quiet 2>/dev/null || true

# 重新启动应用
open "%s/%s"

# 自清理
rm -f "$0"
`,
		pid,
		dmgPath,
		installDir, appBundleName,
		installDir, appBundleName, appBundleName,
		installDir, appBundleName,
		installDir, appBundleName,
		installDir, appBundleName,
	)

	scriptPath := filepath.Join(os.TempDir(), "antigravity_update_install.sh")
	if err := os.WriteFile(scriptPath, []byte(scriptContent), 0o755); err != nil {
		return fmt.Errorf("创建安装脚本失败: %w", err)
	}

	cmd := exec.Command("/bin/bash", scriptPath)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("启动安装脚本失败: %w", err)
	}
	// 脚本以 detached 进程运行，不等待
	return cmd.Process.Release()
}

// autoInstallWindows 写 PowerShell 接力脚本：等待当前进程退出 → NSIS /S 静默安装 → 重启应用。
func autoInstallWindows(exePath string, pid int) error {
	// 获取当前可执行文件路径，安装完成后用于重启
	appExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前应用路径失败: %w", err)
	}

	// PowerShell 接力脚本：
	// 1. 等待当前进程退出（最多 30 秒）
	// 2. 执行 NSIS /S 静默安装并等待安装器完成
	// 3. 重启应用
	// 4. 自删脚本
	scriptContent := fmt.Sprintf(`$ErrorActionPreference = 'Stop'
# 等待当前进程退出（最多 30 秒）
$proc = $null
try { $proc = Get-Process -Id %d -ErrorAction SilentlyContinue } catch {}
if ($proc) {
    try { $proc.WaitForExit(30000) } catch {}
}
# 执行 NSIS 静默安装并等待完成
$setup = Start-Process -FilePath '%s' -ArgumentList '/S' -PassThru -Wait
# 重启应用
if (Test-Path '%s') {
    Start-Process -FilePath '%s'
}
# 自删脚本
Remove-Item -Path $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue
`, pid, exePath, appExe, appExe)

	scriptPath := filepath.Join(os.TempDir(), "antigravity_update_install.ps1")
	if err := os.WriteFile(scriptPath, []byte(scriptContent), 0o644); err != nil {
		return fmt.Errorf("创建安装脚本失败: %w", err)
	}

	cmd := exec.Command("powershell", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return fmt.Errorf("启动安装脚本失败: %w", err)
	}
	// 脚本以 detached 进程运行，不等待
	return cmd.Process.Release()
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'F' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'F' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
