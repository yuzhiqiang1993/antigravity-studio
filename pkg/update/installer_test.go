package update

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestBuildDarwinUpdateScript_StagingBeforeRemoveAndNoPathInterpolation(t *testing.T) {
	script := buildDarwinUpdateScript()
	if !strings.Contains(script, `ditto "$SRC_APP" "$STAGING_APP"`) {
		t.Fatalf("expected staging ditto before removing existing app: %s", script)
	}
	stageIdx := strings.Index(script, `ditto "$SRC_APP" "$STAGING_APP"`)
	trashIdx := strings.Index(script, `mv "$TARGET_APP" "$TRASH_APP"`)
	if stageIdx < 0 || trashIdx < 0 || stageIdx > trashIdx {
		t.Fatalf("expected ditto to staging before moving existing app to Trash")
	}
	if !strings.Contains(script, `hdiutil detach "$MOUNT_POINT"`) || !strings.Contains(script, `trap cleanup EXIT`) {
		t.Fatalf("expected EXIT trap to detach mounted DMG")
	}
	if !strings.Contains(script, `"$ANTIGRAVITY_DMG_PATH"`) || !strings.Contains(script, `"${ANTIGRAVITY_INSTALL_DIR}/${ANTIGRAVITY_APP_NAME}"`) {
		t.Fatalf("expected static darwin script reading paths from env vars: %s", script)
	}
	if !strings.Contains(script, "antigravity_update.log") || !strings.Contains(script, "osascript") {
		t.Fatalf("expected darwin update script to log and notify on failure: %s", script)
	}
}

func TestCheckDarwinInstallDirWritable(t *testing.T) {
	if err := checkDarwinInstallDirWritable("/private/var/folders/xx/AppTranslocation/ABC/d/Antigravity Studio.app", "/private/var/folders/xx/AppTranslocation/ABC/d"); err == nil {
		t.Fatal("expected AppTranslocation bundle to be rejected before quitting")
	}
	if err := checkDarwinInstallDirWritable("/Volumes/Antigravity Studio/Antigravity Studio.app", "/Volumes/Antigravity Studio"); err == nil {
		t.Fatal("expected /Volumes mounted DMG bundle to be rejected before quitting")
	}
	dir := t.TempDir()
	if err := checkDarwinInstallDirWritable(filepath.Join(dir, "Antigravity Studio.app"), dir); err != nil {
		t.Fatalf("expected writable install dir to pass preflight, got: %v", err)
	}
}

func TestVerifyDownloadedArtifactRejectsNilManifestAndPreservesCacheOnOfflineError(t *testing.T) {
	dir := t.TempDir()
	asset := releaseAsset("Antigravity Studio 1.2.0 arm64.dmg")
	cachedPath := filepath.Join(dir, asset.Name)
	original := []byte("intact-cached-installer")
	if err := os.WriteFile(cachedPath, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyDownloadedArtifact(model.DownloadedUpdateArtifact{FilePath: cachedPath}); err == nil {
		t.Fatal("expected VerifyDownloadedArtifact to reject nil Manifest")
	}
	asset.SizeBytes = int64(len(original)) + 8
	rel := signEmbeddedRelease("1.2.0", testSigningPrivKey, model.ReleaseManifest{
		Version: "1.2.0",
		Assets:  []model.ReleaseManifestAsset{{AssetName: asset.Name, SHA256: strings.Repeat("ab", sha256.Size), Size: asset.SizeBytes}},
	}, asset)
	d := NewDownloaderWithTransport(dir, nil)
	d.signingKey = testSigningPubPEM
	d.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, 429, nil), nil
	})
	if _, err := d.Download(t.Context(), rel, asset, nil); err == nil {
		t.Fatal("expected Download to fail on upstream 429")
	}
	got, err := os.ReadFile(cachedPath)
	if err != nil || string(got) != string(original) {
		t.Fatalf("expected cached installer to survive transient manifest failure, err=%v", err)
	}
}

func TestBuildWindowsUpdateScript_Contract(t *testing.T) {
	pid := 12345
	exePath := `C:\Users\Developer\Downloads\Antigravity-Studio-1.15.0-windows-x64.exe`
	appExe := `C:\Users\Developer\AppData\Local\Programs\Antigravity Studio\Antigravity Studio.exe`
	expectedInstallDir := windowsDir(appExe)

	script := buildWindowsUpdateScript(pid, exePath, appExe)

	// 1. 验证目标进程退出与等待
	if !strings.Contains(script, "Get-Process -Id 12345") {
		t.Fatalf("脚本缺少等待目标进程退出的逻辑: %s", script)
	}
	if !strings.Contains(script, "WaitForExit(30000)") {
		t.Fatalf("脚本缺少超时等待: %s", script)
	}
	if !strings.Contains(script, "Stop-Process -Id 12345 -Force") {
		t.Fatalf("脚本缺少超时强杀保护: %s", script)
	}

	// 2. 验证缓冲等待内核句柄与防病毒扫描释放
	if !strings.Contains(script, "Start-Sleep -Milliseconds 1000") {
		t.Fatalf("脚本缺少句柄释放缓冲: %s", script)
	}

	// 3. 验证 NSIS /S 与 /D= 目录注入（严格无引号）
	if !strings.Contains(script, "$setupArgs = \"/S /D=$installDir\"") {
		t.Fatalf("脚本缺少正确的 NSIS /D= 参数规范: %s", script)
	}
	if !strings.Contains(script, "$installDir = '"+expectedInstallDir+"'") {
		t.Fatalf("脚本未正确绑定当前运行目录为安装目标目录: %s", script)
	}

	// 4. 验证严格的 ExitCode 校验与错误阻断
	if !strings.Contains(script, "if ($exitCode -eq 0)") {
		t.Fatalf("脚本缺少退出码判断: %s", script)
	}
	if !strings.Contains(script, "Wscript.Shell") {
		t.Fatalf("脚本缺少失败时的弹窗提示: %s", script)
	}
	if !strings.Contains(script, "antigravity_update.log") {
		t.Fatalf("脚本缺少排查日志记录: %s", script)
	}

	// 5. 验证 UTF-8 BOM、UTF-8 日志编码及避免含中文 here-string（防简体中文 CP936 PowerShell 5.1 解析吞换行）
	if !bytes.HasPrefix([]byte(script), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("Windows 更新脚本必须以 UTF-8 BOM (EF BB BF) 开头，实际前字节: %x", []byte(script[:min(len(script), 6)]))
	}
	if strings.Contains(script, "@\"") || strings.Contains(script, "\"@") {
		t.Fatalf("Windows 更新脚本不应包含 here-string，避免旧版 PowerShell 编码边界解析异常")
	}
	if !strings.Contains(script, "-Encoding UTF8") {
		t.Fatalf("脚本日志写入缺少 -Encoding UTF8: %s", script)
	}
}

func TestBuildWindowsUpdateScript_EscapeSingleQuote(t *testing.T) {
	pid := 8888
	exePath := `C:\Users\O'Connor\Downloads\Antigravity's-Update.exe`
	appExe := `C:\Program Files (x86)\O'Connor's Studio\Studio.exe`

	script := buildWindowsUpdateScript(pid, exePath, appExe)

	// 单引号转义为双单引号 ''
	if !strings.Contains(script, `C:\Users\O''Connor\Downloads\Antigravity''s-Update.exe`) {
		t.Fatalf("安装包路径中的单引号未正确转义: %s", script)
	}
	if !strings.Contains(script, `C:\Program Files (x86)\O''Connor''s Studio\Studio.exe`) {
		t.Fatalf("应用路径中的单引号未正确转义: %s", script)
	}
	if !strings.Contains(script, `C:\Program Files (x86)\O''Connor''s Studio`) {
		t.Fatalf("安装目录路径中的单引号未正确转义: %s", script)
	}
}

func TestInstallScriptPrivateFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", dir)
	path, err := prepareInstallScript("install.sh", buildDarwinUpdateScript())
	if err != nil {
		t.Fatal(err)
	}
	defer discardInstallScript(path)
	folder := filepath.Dir(path)
	if filepath.Clean(folder) == filepath.Clean(os.TempDir()) {
		t.Fatal("installer has no private directory")
	}
	for name, mode := range map[string]os.FileMode{path: 0600, folder: 0700, filepath.Join(folder, installerLogName): 0600} {
		fi, err := os.Stat(name)
		if err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != mode {
			t.Fatalf("unexpected installer permissions for %s: %v", filepath.Base(name), err)
		}
	}
	script := buildWindowsUpdateScript(1, "test-path", "app-path")
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Write-UpdateLog ") && (strings.Contains(line, "-path") || strings.Contains(line, "$installerPath") || strings.Contains(line, "$appExe") || strings.Contains(line, "$errMsg")) {
			t.Fatal("installer logs include file paths")
		}
	}
}
