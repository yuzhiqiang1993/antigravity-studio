package host

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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

func isWindowsVSCodeExecutableName(name string) bool {
	return name == "code.exe" || name == "code-insiders.exe" || name == "code - insiders.exe"
}

func vscodeTrustedExecutable(executable string) bool {
	name := path.Base(executable)
	installDir := path.Dir(executable)
	if path.Base(installDir) == "_" {
		installDir = path.Dir(installDir)
	}
	return strings.HasSuffix(executable, "/visual studio code.app/contents/macos/electron") ||
		strings.HasSuffix(executable, "/visual studio code - insiders.app/contents/macos/electron") ||
		strings.HasSuffix(executable, "/visual studio code.app/contents/macos/code") ||
		strings.HasSuffix(executable, "/visual studio code - insiders.app/contents/macos/code - insiders") ||
		(isWindowsVSCodeExecutableName(name) &&
			(path.Base(installDir) == "microsoft vs code" || path.Base(installDir) == "microsoft vs code insiders")) ||
		((name == "code" || name == "code-insiders") &&
			(path.Dir(executable) == "/usr/share/code" || path.Dir(executable) == "/usr/share/code-insiders" || path.Dir(executable) == "/opt/visual studio code"))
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
			(hubFlag.present(s.CommandLine) || hubPortFlag.present(s.CommandLine) || dataDirFlag.present(s.CommandLine)))
}

// languageServerHost 是进程、邮箱及 RPC 的唯一归属规则。没有明确证据就不投递；
// antigravity 数据目录可由 App/CLI/扩展共享，不能单独证明归属。
func languageServerHost(s ProcessSnapshot) (model.HostType, bool) {
	executable := processExecutable(s)
	if s.executableUnverified || isStudioProcess(executable) || !isLanguageServerProcess(s) {
		return "", false
	}
	name := path.Base(executable)

	binDir := path.Dir(executable)
	embeddedIDE := strings.HasSuffix(binDir, "/extensions/antigravity/bin")
	product := ""
	if root, ok := strings.CutSuffix(binDir, "/resources/bin"); ok {
		// macOS 应用包与 Windows 更新暂存目录的明确布局。
		root = strings.TrimSuffix(strings.TrimSuffix(root, "/contents"), "/_")
		product = strings.TrimSuffix(path.Base(root), ".app")
	}
	isAgy := name == "agy" || name == "agy.exe"
	ide := embeddedIDE || product == "antigravity ide" || product == "antigravity-ide" || product == "antigravity_ide"
	app := product == "antigravity" || product == "antigravity app"
	extensionDir := path.Dir(binDir)
	extension := path.Base(binDir) == "bin" && path.Base(path.Dir(extensionDir)) == "extensions" &&
		antigravityExtensionDirPattern.MatchString(path.Base(extensionDir))
	// IDE 的内置 extensions/antigravity/bin 位于同名产品目录下，优先视作 IDE。
	return languageServerOwner(s, isAgy, ide, app && !embeddedIDE, extension)
}

func languageServerOwner(s ProcessSnapshot, isAgy, ide, app, extension bool) (model.HostType, bool) {
	// Generic language_server binaries need product-specific installation
	// evidence; neither an editor ancestor nor a generic flag proves it.
	if !isAgy {
		if !ide && !app && !extension {
			return "", false
		}

		dataDir := strings.ToLower(dataDirFlag.extract(s.CommandLine))
		subclient := strings.ToLower(subclientFlag.extract(s.CommandLine))
		ide = ide || dataDir == model.IDEDataDirName || subclient == "ide"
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
	if s.ancestryConflict {
		return "", false
	}
	if s.ancestryOwner != "" {
		if owner != "" && owner != s.ancestryOwner {
			return "", false
		}
		return s.ancestryOwner, true
	}
	if owner != "" {
		return owner, true
	}
	if isAgy && !hubFlag.present(s.CommandLine) && !hubPortFlag.present(s.CommandLine) {
		return model.HostTypeCLI, true
	}
	return "", false
}

func ancestryHostBit(hostType model.HostType) uint8 {
	switch hostType {
	case model.HostTypeApp:
		return 1
	case model.HostTypeIDE:
		return 2
	case model.HostTypeExtension, model.HostTypeVSCode:
		return 4
	case model.HostTypeCLI:
		return 8
	default:
		return 0
	}
}

func uncertainLanguageServerTarget(process ProcessSnapshot, hostType model.HostType) bool {
	if process.PID <= 0 || !isLanguageServerProcess(process) {
		return false
	}
	if _, known := languageServerHost(process); known {
		return false
	}
	if hostType == model.HostTypeVSCode {
		hostType = model.HostTypeExtension
	}
	name := path.Base(processExecutable(process))
	sharedHub := (name == "agy" || name == "agy.exe") && (hubFlag.present(process.CommandLine) || hubPortFlag.present(process.CommandLine))
	possible := process
	possible.ancestryOwner, possible.ancestryConflict, possible.executableUnverified = "", false, false
	// An unverified executable path is only a reason to block a relevant
	// operation, never enough to establish ownership or authorize delivery.
	if languageServerNamePattern.MatchString(name) {
		if possible.executablePath == "" {
			possible.executablePath = commandExecutable(possible.CommandLine)
		}
		possible.CommandLine = possible.executablePath
	}
	pathOwner, pathKnown := languageServerHost(possible)
	if (process.executableUnverified && process.ancestryPossible&ancestryHostBit(hostType) != 0) || (pathKnown && pathOwner == hostType) {
		return true
	}
	if languageServerNamePattern.MatchString(name) && !pathKnown {
		return false
	}
	if sharedHub {
		return hostType == model.HostTypeIDE || hostType == model.HostTypeExtension
	}
	return false
}

// ResolveProcessAncestry uses only a single process table; missing or ambiguous links
// cannot establish ownership. Explicit executable layouts still stand on their own.
func ResolveProcessAncestry(snapshots []ProcessSnapshot, configured ...map[model.HostType]string) []ProcessSnapshot {
	return resolveAncestryWith(snapshots, func(parent ProcessSnapshot) (model.HostType, uint8) {
		return installedMainHost(parent, configured...)
	})
}

func resolveAncestryWith(snapshots []ProcessSnapshot, mainOwner func(ProcessSnapshot) (model.HostType, uint8)) []ProcessSnapshot {
	byPID := make(map[int]ProcessSnapshot, len(snapshots))
	duplicates := make(map[int]bool)
	for _, s := range snapshots {
		if _, exists := byPID[s.PID]; exists {
			duplicates[s.PID] = true
		}
		byPID[s.PID] = s
	}
	result := slices.Clone(snapshots)
	for i := range result {
		s := &result[i]
		s.ancestryOwner, s.ancestryPossible, s.ancestryKey, s.ancestryConflict = "", 0, "", false
		if !isLanguageServerProcess(*s) {
			continue
		}
		seen := map[int]bool{s.PID: true}
		pid := s.PPID
		child := *s
		var owner model.HostType
		var evidence strings.Builder
		cacheable := s.startTime != 0 && !s.startTimeUnverified && !s.executableUnverified && s.executablePath != ""
		fmt.Fprintf(&evidence, "%d:%d:%d:%q;", s.PID, s.PPID, s.startTime, s.executablePath)
		complete := !duplicates[s.PID] && !s.startTimeUnverified
		if duplicates[s.PID] {
			s.ancestryConflict = true
		}
		for complete && pid > 1 {
			parent, ok := byPID[pid]
			if !ok || parent.startTimeUnverified {
				complete = owner != ""
				break
			}
			if duplicates[pid] || seen[pid] || invalidParentStart(child, parent) {
				complete = false
				break
			}
			seen[pid] = true
			cacheable = cacheable && parent.startTime != 0 && !parent.startTimeUnverified && !parent.executableUnverified && parent.executablePath != ""
			fmt.Fprintf(&evidence, "%d:%d:%d:%q;", parent.PID, parent.PPID, parent.startTime, parent.executablePath)
			host, possible := mainOwner(parent)
			if possible != ancestryHostBit(host) {
				s.ancestryConflict = true
				s.ancestryPossible |= possible
			}
			// CLI 的可执行文件可以是共享 hub；它不能作为编辑器归属的祖先证据。
			if host != "" && host != model.HostTypeCLI {
				s.ancestryPossible |= ancestryHostBit(host)
				if owner != "" && owner != host {
					s.ancestryConflict = true
				}
				owner = host
			}
			if parent.PPID <= 0 {
				complete = owner != ""
				break
			}
			child = parent
			pid = parent.PPID
		}
		if complete {
			s.ancestryOwner = owner
			if owner != "" && cacheable {
				s.ancestryKey = evidence.String()
			}
		} else if owner != "" {
			// Partial ancestry may not override, or validate, explicit evidence.
			s.ancestryConflict = true
		}
	}
	return result
}

func invalidParentStart(child, parent ProcessSnapshot) bool {
	// Linux start times are clock ticks; a verified parent and child can start in the same tick.
	equalCoarse := child.startTimeCoarse && parent.startTimeCoarse && !child.executableUnverified && !parent.executableUnverified
	return child.startTime != 0 && parent.startTime != 0 && (parent.startTime > child.startTime || (parent.startTime == child.startTime && !equalCoarse))
}

func configuredHostOwner(executable string, owner model.HostType, configured ...map[model.HostType]string) (model.HostType, uint8) {
	possible := ancestryHostBit(owner)
	for _, paths := range configured {
		for host, entry := range paths {
			if sameControlPath(executable, entry) {
				owner = canonicalHostType(host)
				possible |= ancestryHostBit(owner)
			}
		}
	}
	return owner, possible
}

func installedMainHost(s ProcessSnapshot, configured ...map[model.HostType]string) (model.HostType, uint8) {
	if s.executablePath == "" || s.executableUnverified || isStudioProcess(processExecutable(s)) || processTypeFlag.present(s.CommandLine) || isLanguageServerProcess(s) {
		return "", 0
	}
	owner := trustedEditorMain(s)
	if trustedAppMain(s) {
		owner = model.HostTypeApp
	} else if name := path.Base(processExecutable(s)); (name == "agy" || name == "agy.exe") && trustedDefaultControlPath(s, model.HostTypeCLI) {
		owner = model.HostTypeCLI
	}
	return configuredHostOwner(s.executablePath, owner, configured...)
}

func trustedAppMain(s ProcessSnapshot) bool {
	if s.executableUnverified || s.executablePath == "" || processTypeFlag.present(s.CommandLine) {
		return false
	}
	executable := processExecutable(s)
	if !strings.HasPrefix(executable, "/") && !(len(executable) > 2 && executable[1:3] == ":/") {
		return false
	}
	for _, suffix := range []string{
		"/antigravity.app/contents/macos/antigravity", "/antigravity.app/contents/macos/electron",
		"/antigravity app.app/contents/macos/antigravity app", "/antigravity app.app/contents/macos/antigravity", "/antigravity app.app/contents/macos/electron",
		"/antigravity/antigravity.exe", "/antigravity/_/antigravity.exe",
	} {
		if strings.HasSuffix(executable, suffix) {
			return true
		}
	}
	return executable == "/opt/antigravity/antigravity" || executable == "/usr/share/antigravity/antigravity"
}

func trustedEditorMain(s ProcessSnapshot) model.HostType {
	if s.executableUnverified || s.executablePath == "" {
		return ""
	}
	executable := processExecutable(s)
	if !strings.HasPrefix(executable, "/") && !(len(executable) > 2 && executable[1:3] == ":/") {
		return ""
	}
	if processTypeFlag.present(s.CommandLine) {
		return ""
	}
	name := path.Base(executable)
	installDir := path.Dir(executable)
	if path.Base(installDir) == "_" {
		installDir = path.Dir(installDir)
	}
	if strings.HasSuffix(executable, "/antigravity ide.app/contents/macos/antigravity ide") ||
		strings.HasSuffix(executable, "/antigravity ide.app/contents/macos/antigravity-ide") ||
		strings.HasSuffix(executable, "/antigravity ide.app/contents/macos/electron") ||
		strings.HasSuffix(executable, "/antigravity-ide.app/contents/macos/antigravity-ide") ||
		strings.HasSuffix(executable, "/antigravity-ide.app/contents/macos/antigravity ide") ||
		strings.HasSuffix(executable, "/antigravity-ide.app/contents/macos/electron") ||
		((name == "antigravity ide.exe" || name == "antigravity-ide.exe") && (path.Base(installDir) == "antigravity ide" || path.Base(installDir) == "antigravity-ide")) ||
		(name == "antigravity-ide" && path.Base(path.Dir(executable)) == "antigravity-ide") {
		return model.HostTypeIDE
	}
	if isVsCodeMainProcess(s) {
		return model.HostTypeExtension
	}
	return ""
}

func isStudioProcess(executable string) bool {
	for _, component := range strings.Split(executable, "/") {
		name := strings.TrimSuffix(strings.TrimSuffix(component, ".app"), ".exe")
		switch name {
		case "antigravity-studio", "antigravity studio", "antigravity_studio":
			return true
		}
	}
	return false
}

// isThirdPartyAntigravityACP 排除第三方编辑器内置的 antigravity-acp（如 Android Studio 的
// ~/.android/studio/agent/binaries/antigravity-acp/.../antigravity acp ...），避免被误判为 Antigravity App。
func isThirdPartyAntigravityACP(executable, commandLine string) bool {
	for _, component := range strings.Split(executable, "/") {
		if component == "antigravity-acp" {
			return true
		}
	}
	trimmed := strings.TrimSpace(commandLine)
	if execToken := commandExecutable(trimmed); execToken != "" {
		rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(trimmed, `"`+execToken+`"`), `'`+execToken+`'`))
		if rest == trimmed {
			rest = strings.TrimSpace(strings.TrimPrefix(trimmed, execToken))
		}
		if fields := strings.Fields(rest); len(fields) > 0 && strings.EqualFold(fields[0], "acp") {
			return true
		}
	}
	return false
}

// isAppBundleOrphanHelper 识别 macOS 上脱离父进程（PPID=1）的 Antigravity App 同 Bundle Helper 进程
// （如 language_server 独立进程组拉起的 sidecar Helper）。
func isAppBundleOrphanHelper(s ProcessSnapshot) bool {
	if s.PPID != 1 {
		return false
	}
	return isAppBundleHelperExecutable(processExecutable(s))
}

func isAppBundleHelperExecutable(executable string) bool {
	if executable == "" || isStudioProcess(executable) {
		return false
	}
	for _, marker := range []string{
		"/antigravity.app/contents/frameworks/antigravity helper",
		"/antigravity app.app/contents/frameworks/antigravity helper",
	} {
		idx := strings.Index(executable, marker)
		if idx >= 0 && strings.Contains(executable[idx:], ".app/contents/macos/") {
			return true
		}
	}
	return false
}

// 只预编译宿主识别用到的命令行参数，既拒绝前缀匹配，也不缓存进程数据。
type commandFlag struct {
	name            string
	presence, value *regexp.Regexp
}

func matchCommandFlag(name string) commandFlag {
	prefix := `(?:^|\s)` + regexp.QuoteMeta(name)
	return commandFlag{
		name:     name,
		presence: regexp.MustCompile(prefix + `(?:=|\s|$)`),
		value:    regexp.MustCompile(prefix + `(?:=|\s+)(?:"([^"]*)"|'([^']*)'|([^\s]+))`),
	}
}

var (
	hubFlag         = matchCommandFlag("--hub")
	hubPortFlag     = matchCommandFlag("--hub-port")
	dataDirFlag     = matchCommandFlag("--app_data_dir")
	subclientFlag   = matchCommandFlag("--subclient_type")
	processTypeFlag = matchCommandFlag("--type")
	csrfFlag        = matchCommandFlag("--csrf_token")
	httpsPortFlag   = matchCommandFlag("--https_server_port")
	workspaceFlag   = matchCommandFlag("--workspace_id")
)

func (f commandFlag) present(command string) bool {
	return strings.Contains(command, f.name) && f.presence.MatchString(command)
}

func (f commandFlag) extract(command string) string {
	if !strings.Contains(command, f.name) {
		return ""
	}
	match := f.value.FindStringSubmatch(command)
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
