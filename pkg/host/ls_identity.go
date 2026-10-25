package host

import (
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ps 的未加引号路径可能含空格；只识别进程入口，不使用工作区等参数中的路径。
var lsExecutablePattern = regexp.MustCompile(`(?i)^((?:.*?[/\\])?(?:language_server[a-z0-9_.-]*|agy(?:\.exe)?))(?:\s|$)`)
var windowsExecutablePattern = regexp.MustCompile(`(?i)^(.+?\.exe)(?:\s|$)`)
var macExecutablePattern = regexp.MustCompile(`(?i)^(.+?\.app/Contents/MacOS/[^\s]+(?: IDE| App)?)(?:\s|$)`)
var argumentPathPattern = regexp.MustCompile(`\s+(?:/|[a-zA-Z]:[/\\])`)
var languageServerNamePattern = regexp.MustCompile(`^language_server(?:_(?:macos|darwin|linux|windows)_(?:x64|arm|arm64))?(?:\.exe)?$`)
var antigravityExtensionDirPattern = regexp.MustCompile(`^google\.google-antigravity(?:-[0-9]+(?:\.[0-9]+)*(?:-(?:darwin|linux|win32)-(?:x64|arm64|armhf))?)?$`)

func commandExecutable(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if command[0] == '"' || command[0] == '\'' {
		if end := strings.IndexByte(command[1:], command[0]); end >= 0 {
			return command[1 : end+1]
		}
		return ""
	}
	// 不允许从参数中寻找另一个可执行文件。
	prefix := strings.TrimSpace(strings.SplitN(command, " --", 2)[0])
	first := strings.Fields(command)[0]
	if prefix == first {
		return first
	}
	if argumentPathPattern.MatchString(prefix) {
		return first
	}
	lowerPrefix := strings.ToLower(prefix)
	if !strings.ContainsAny(first, `/\`) && !strings.HasSuffix(lowerPrefix, ".app") {
		return first
	}
	if strings.HasSuffix(lowerPrefix, ".app") {
		return prefix
	}
	if strings.Contains(lowerPrefix, ".app/contents/macos/") {
		if m := macExecutablePattern.FindStringSubmatch(prefix); len(m) > 1 {
			return m[1]
		}
	}
	if strings.Contains(lowerPrefix, "language_server") || strings.Contains(lowerPrefix, "agy") {
		if m := lsExecutablePattern.FindStringSubmatch(prefix); len(m) > 1 {
			return m[1]
		}
	}
	if strings.Contains(lowerPrefix, ".exe") {
		if m := windowsExecutablePattern.FindStringSubmatch(prefix); len(m) > 1 {
			return m[1]
		}
	}
	// 未识别的带空格应用包路径不能截成 /Applications/Antigravity，
	// 否则包内无关工具会被当成宿主主程序。
	if strings.Contains(prefix, ".app/") && !strings.Contains(first, ".app/") {
		return ""
	}
	return first
}

func processExecutable(s ProcessSnapshot) string {
	executable := s.executablePath
	if executable == "" {
		executable = commandExecutable(s.CommandLine)
	}
	if executable == "" {
		executable = s.Executable
	}
	return strings.ToLower(strings.ReplaceAll(executable, `\`, "/"))
}

func isLanguageServerProcess(s ProcessSnapshot) bool {
	name := path.Base(processExecutable(s))
	return (strings.HasPrefix(name, "language_server") && languageServerNamePattern.MatchString(name)) ||
		((name == "agy" || name == "agy.exe") &&
			(hasCommandFlag(s.CommandLine, "--hub") || hasCommandFlag(s.CommandLine, "--hub-port") || hasCommandFlag(s.CommandLine, "--app_data_dir")))
}

// languageServerHost 是进程、邮箱及 RPC 的唯一归属规则。没有明确证据就不投递；
// antigravity 数据目录可由 App/CLI/扩展共享，不能单独证明归属。
func languageServerHost(s ProcessSnapshot) (model.HostType, bool) {
	executable := processExecutable(s)
	if isStudioProcess(executable) || !isLanguageServerProcess(s) {
		return "", false
	}
	name := path.Base(executable)
	dataDir := strings.ToLower(extractCommandFlag(s.CommandLine, "--app_data_dir"))
	subclient := strings.ToLower(extractCommandFlag(s.CommandLine, "--subclient_type"))
	binDir := path.Dir(executable)
	embeddedIDE := strings.HasSuffix(binDir, "/extensions/antigravity/bin")
	product := ""
	if root, ok := strings.CutSuffix(binDir, "/resources/bin"); ok {
		// macOS 应用包与 Windows 更新暂存目录的明确布局。
		root = strings.TrimSuffix(strings.TrimSuffix(root, "/contents"), "/_")
		product = strings.TrimSuffix(path.Base(root), ".app")
	}
	ide := embeddedIDE || product == "antigravity ide" || product == "antigravity-ide" || product == "antigravity_ide" ||
		dataDir == "antigravity-ide" || subclient == "ide"
	app := product == "antigravity" || product == "antigravity app"
	extensionDir := path.Dir(binDir)
	extension := path.Base(binDir) == "bin" && path.Base(path.Dir(extensionDir)) == "extensions" &&
		antigravityExtensionDirPattern.MatchString(path.Base(extensionDir))
	// CMP 已确认 agy --hub 是扩展后端，而非 CLI 独占的进程。
	isAgy := name == "agy" || name == "agy.exe"
	if isAgy && (hasCommandFlag(s.CommandLine, "--hub") || hasCommandFlag(s.CommandLine, "--hub-port")) {
		extension = true
	}
	// IDE 的内置 extensions/antigravity/bin 位于同名产品目录下，优先视作 IDE。
	if embeddedIDE {
		app = false
	}
	var owner model.HostType
	for host, matches := range map[model.HostType]bool{
		model.HostTypeIDE: ide, model.HostTypeApp: app, model.HostTypeExtension: extension,
	} {
		if matches {
			if owner != "" {
				return "", false
			}
			owner = host
		}
	}
	if owner != "" {
		return owner, true
	}
	if isAgy {
		return model.HostTypeCLI, true
	}
	return "", false
}

func isStudioProcess(executable string) bool {
	return strings.Contains(executable, "antigravity-studio") ||
		strings.Contains(executable, "antigravity studio") || strings.Contains(executable, "antigravity_studio")
}

var (
	flagValuePatternCache    sync.Map
	flagPresencePatternCache sync.Map
)

func commandFlagPattern(flag string) *regexp.Regexp {
	if cached, ok := flagValuePatternCache.Load(flag); ok {
		return cached.(*regexp.Regexp)
	}
	compiled := regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(flag) + `(?:=|\s+)(?:"([^"]*)"|'([^']*)'|([^\s]+))`)
	flagValuePatternCache.Store(flag, compiled)
	return compiled
}

func hasCommandFlag(command, flag string) bool {
	if !strings.Contains(command, flag) {
		return false
	}
	var pattern *regexp.Regexp
	if cached, ok := flagPresencePatternCache.Load(flag); ok {
		pattern = cached.(*regexp.Regexp)
	} else {
		pattern = regexp.MustCompile(`(?:^|\s)` + regexp.QuoteMeta(flag) + `(?:=|\s|$)`)
		flagPresencePatternCache.Store(flag, pattern)
	}
	return pattern.MatchString(command)
}

// extractCommandFlag 接受 --flag value / --flag=value 及带空格的引号值，拒绝前缀匹配。
func extractCommandFlag(command, flag string) string {
	if !strings.Contains(command, flag) {
		return ""
	}
	match := commandFlagPattern(flag).FindStringSubmatch(command)
	if len(match) == 0 {
		return ""
	}
	for _, value := range match[1:] {
		if value != "" && !strings.HasPrefix(value, "--") {
			return value
		}
	}
	return ""
}
