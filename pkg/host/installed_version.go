package host

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/update"
)

// cliVersionCacheTTL CLI 版本探测结果缓存时长。
//
// 宿主监视器每 3s 采样一次，若每次都 fork `agy --version` 会持续产生子进程；
// 版本号在运行期不会变化，缓存 10 分钟足以覆盖升级场景。
const cliVersionCacheTTL = 10 * time.Minute

type cliVersionEntry struct {
	version string
	fileSig string
	at      time.Time
}

var (
	cliVersionMu    sync.Mutex
	cliVersionCache = make(map[string]cliVersionEntry)
)

func clearCliVersionCache() {
	cliVersionMu.Lock()
	clear(cliVersionCache)
	cliVersionMu.Unlock()
}

func statCliSignature(cliPath string) (string, bool) {
	linfo, err := os.Lstat(cliPath)
	if err != nil {
		return "", false
	}
	sig := fmt.Sprintf("%d:%d", linfo.ModTime().UnixNano(), linfo.Size())
	if linfo.Mode()&os.ModeSymlink != 0 {
		if resolved, err := filepath.EvalSymlinks(cliPath); err == nil {
			if tinfo, err := os.Stat(resolved); err == nil {
				sig += fmt.Sprintf("|%s:%d:%d", resolved, tinfo.ModTime().UnixNano(), tinfo.Size())
			}
		}
	}
	return sig, true
}

// readCliVersion 读取 CLI 可执行文件的真实版本号。
//
// 解析失败或命令超时返回空串，由前端隐藏版本徽章；
// 严禁回退硬编码版本（历史上曾固定为 1.3.3）。
func readCliVersion(cliPath string) string {
	return readCliVersionContext(context.Background(), cliPath)
}

func readCliVersionContext(ctx context.Context, cliPath string) string {
	cliPath = strings.TrimSpace(cliPath)
	if cliPath == "" {
		return ""
	}

	sig, sigOK := statCliSignature(cliPath)
	cliVersionMu.Lock()
	if entry, ok := cliVersionCache[cliPath]; ok && sigOK && entry.fileSig == sig && time.Since(entry.at) < cliVersionCacheTTL {
		version := entry.version
		cliVersionMu.Unlock()
		return version
	}
	cliVersionMu.Unlock()

	version := probeCliVersionContext(ctx, cliPath)
	if ctx.Err() != nil {
		return ""
	}

	if version != "" && sigOK {
		cliVersionMu.Lock()
		cliVersionCache[cliPath] = cliVersionEntry{version: version, fileSig: sig, at: time.Now()}
		cliVersionMu.Unlock()
	}
	return version
}

// probeCliVersion 执行 `<cli> --version` 并提取首个语义化版本号。
func probeCliVersion(cliPath string) string {
	return probeCliVersionContext(context.Background(), cliPath)
}

func probeCliVersionContext(parent context.Context, cliPath string) string {
	// Batch entries require a shell; detection never executes their source through CMD.
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(cliPath), ".cmd") {
		return ""
	}
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, cliPath, "--version")
	hideWindow(cmd)
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return extractSemver(string(out))
}

// semverPattern 匹配 1.3 / 1.3.3 形态的版本号。
var semverPattern = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

// extractSemver 从命令输出中提取首个版本号（如 "agy version 1.3.3" -> "1.3.3"）。
func extractSemver(text string) string {
	return semverPattern.FindString(text)
}

func readInstalledAppVersion(appPath string) string {
	if appPath == "" {
		return ""
	}

	if fi, err := os.Stat(appPath); err == nil && !fi.IsDir() {
		appPath = filepath.Dir(appPath)
		for dir := appPath; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if strings.HasSuffix(strings.ToLower(dir), ".app") {
				appPath = dir
				break
			}
		}
	}
	// 1. macOS Contents/Info.plist 优先
	if ver := readMacAppVersion(appPath); ver != "" {
		return ver
	}

	// 2. 解包 Electron 应用：resources/app/package.json
	packageJsonCandidates := []string{
		filepath.Join(appPath, "resources/app/package.json"),
		filepath.Join(appPath, "_/resources/app/package.json"),
		filepath.Join(appPath, "Contents/Resources/app/package.json"),
	}
	if filepath.Base(appPath) == "_" {
		packageJsonCandidates = append(packageJsonCandidates, filepath.Join(filepath.Dir(appPath), "resources/app/package.json"))
	}
	for _, p := range packageJsonCandidates {
		if data, err := os.ReadFile(p); err == nil {
			var pkg struct {
				Version string `json:"version"`
			}
			if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
				return strings.TrimSpace(pkg.Version)
			}
		}
	}

	// Windows 的 Electron 安装把 App 清单打在 app.asar 里，没有解包的
	// resources/app/package.json。这里的版本号是界面版本栏与更新检查
	// （HostVersionChecker 的当前版本）的唯一来源，取不到就只剩空串。
	asarCandidates := []string{
		filepath.Join(appPath, "resources/app.asar"),
		filepath.Join(appPath, "_/resources/app.asar"),
		filepath.Join(appPath, "Contents/Resources/app.asar"),
	}
	for _, p := range asarCandidates {
		if version := readASARPackageVersion(p); version != "" {
			return version
		}
	}
	return ""
}

func readASARPackageVersion(asarPath string) string {
	file, err := os.Open(asarPath)
	if err != nil {
		return ""
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.Size() < 16 {
		return ""
	}
	var prefix [16]byte
	if _, err := file.ReadAt(prefix[:], 0); err != nil {
		return ""
	}
	// 头部是 Chromium Pickle 嵌套结构：
	//
	//	[0:4]   外层 pickle 载荷长度（恒为 4）
	//	[4:8]   头部 pickle 总长度，含自身 4 字节长度字段、字符串长度字段与 4 字节对齐填充
	//	[8:12]  头部 pickle 载荷长度
	//	[12:16] JSON 长度
	//	[16:..] JSON
	//
	// JSON 长度不是 4 的倍数时尾部会补 NUL 对齐，因此数据段起点必须由
	// “8 + 头部 pickle 总长度”推算，不能用 16 + JSON 长度。Windows 版
	// Antigravity 的头部 JSON 长度为 285058（%4 == 2，补 2 字节），用后者会让
	// dataOffset 提前 2 字节，JSON 解析失败并静默返回空版本号。
	headerSize := int64(binary.LittleEndian.Uint32(prefix[12:16]))
	pickleSize := int64(binary.LittleEndian.Uint32(prefix[4:8]))
	const maxASARHeaderSize = 32 << 20
	if headerSize <= 0 || headerSize > maxASARHeaderSize {
		return ""
	}
	dataStart := 8 + pickleSize
	if dataStart < 16+headerSize || dataStart > info.Size() {
		return ""
	}

	headerData := make([]byte, headerSize)
	if _, err := file.ReadAt(headerData, 16); err != nil {
		return ""
	}
	var header struct {
		Files map[string]struct {
			Size   int64  `json:"size"`
			Offset string `json:"offset"`
		} `json:"files"`
	}
	if err := json.Unmarshal(headerData, &header); err != nil {
		return ""
	}
	entry, ok := header.Files["package.json"]
	if !ok || entry.Size <= 0 || entry.Size > 1<<20 {
		return ""
	}
	offset, err := strconv.ParseInt(entry.Offset, 10, 64)
	if err != nil || offset < 0 {
		return ""
	}
	dataOffset := dataStart + offset
	if offset > info.Size()-dataStart || entry.Size > info.Size()-dataOffset {
		return ""
	}
	packageData := make([]byte, entry.Size)
	if _, err := file.ReadAt(packageData, dataOffset); err != nil {
		return ""
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(packageData, &pkg); err != nil {
		return ""
	}
	return strings.TrimSpace(pkg.Version)
}

// readVsCodeExtensionVersion 探测官方 Antigravity VS Code 扩展插件的版本号。
//
// 遍历 VS Code Stable / Insiders 扩展目录及显式自定义路径，匹配 google.google-antigravity*
// 目录并读取其 package.json 的 version 字段；缺失时从目录名中提取版本号。
func readVsCodeExtensionVersion(customPath string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("HOME")
	}

	var candidateDirs []string
	if customPath != "" {
		candidateDirs = append(candidateDirs, customPath)
	}

	if home != "" {
		candidateDirs = append(candidateDirs,
			filepath.Join(home, ".vscode/extensions"),
			filepath.Join(home, ".vscode-insiders/extensions"),
		)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" && userProfile != home {
		candidateDirs = append(candidateDirs,
			filepath.Join(userProfile, ".vscode/extensions"),
			filepath.Join(userProfile, ".vscode-insiders/extensions"),
		)
	}

	for _, baseDir := range candidateDirs {
		// 若 customPath 直接指向了插件目录本身
		if fi, err := os.Stat(baseDir); err == nil && fi.IsDir() {
			pkgPath := filepath.Join(baseDir, "package.json")
			if data, err := os.ReadFile(pkgPath); err == nil {
				var pkg struct {
					Name    string `json:"name"`
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
					if strings.Contains(pkg.Name, "antigravity") || strings.Contains(baseDir, "antigravity") {
						return strings.TrimSpace(pkg.Version)
					}
				}
			}
		}

		entries, err := os.ReadDir(baseDir)
		if err != nil {
			continue
		}
		var matched []string
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if name == "google.google-antigravity" || strings.HasPrefix(name, "google.google-antigravity-") {
				matched = append(matched, filepath.Join(baseDir, name))
			}
		}
		if len(matched) == 0 {
			continue
		}
		// 倒序排列以优先读取最新版本
		sort.Slice(matched, func(i, j int) bool {
			return matched[i] > matched[j]
		})

		bestVersion := ""
		for _, extDir := range matched {
			ver := ""
			pkgPath := filepath.Join(extDir, "package.json")
			if data, err := os.ReadFile(pkgPath); err == nil {
				var pkg struct {
					Version string `json:"version"`
				}
				if err := json.Unmarshal(data, &pkg); err == nil && pkg.Version != "" {
					ver = strings.TrimSpace(pkg.Version)
				}
			}
			// 回退：从目录名提取 (e.g. google.google-antigravity-1.8.0)
			if ver == "" {
				base := filepath.Base(extDir)
				if strings.HasPrefix(base, "google.google-antigravity-") {
					ver = strings.TrimSpace(strings.TrimPrefix(base, "google.google-antigravity-"))
				}
			}
			if ver != "" && (bestVersion == "" || update.IsNewer(ver, bestVersion)) {
				bestVersion = ver
			}
		}
		if bestVersion != "" {
			return bestVersion
		}
	}
	return ""
}

func readMacAppVersion(appPath string) string {
	if appPath == "" {
		return ""
	}
	infoPlist := filepath.Join(appPath, "Contents/Info.plist")
	data, err := os.ReadFile(infoPlist)
	if err != nil {
		return ""
	}
	str := string(data)
	if idx := strings.Index(str, "<key>CFBundleShortVersionString</key>"); idx != -1 {
		sub := str[idx:]
		if valStart := strings.Index(sub, "<string>"); valStart != -1 {
			if valEnd := strings.Index(sub[valStart:], "</string>"); valEnd != -1 {
				return sub[valStart+8 : valStart+valEnd]
			}
		}
	}
	return ""
}
