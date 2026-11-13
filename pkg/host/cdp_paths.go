package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// CDPSupportedHosts 定义支持 Browser-Level CDP 注入的三端桌面宿主顺序。
var CDPSupportedHosts = []model.HostType{
	model.HostTypeApp,
	model.HostTypeIDE,
	model.HostTypeExtension,
}

var (
	// ErrArgvDebugUnsupported 表示当前宿主不需要或不支持通过 argv.json 开启 CDP。
	ErrArgvDebugUnsupported = errors.New("该宿主无需通过 argv.json 配置远程调试")

	argvWriteMu sync.Mutex
)

// DevToolsActivePortInfo 描述从宿主 DevToolsActivePort 解析出的 CDP 调试端点。
type DevToolsActivePortInfo struct {
	FilePath     string `json:"file_path"`
	Port         int    `json:"port"`
	BrowserPath  string `json:"browser_path"`
	WebSocketURL string `json:"web_socket_url"`
}

// ArgvDebugStatus 描述宿主 argv.json 中远程调试配置的状态。
type ArgvDebugStatus struct {
	Supported  bool   `json:"supported"`
	FilePath   string `json:"file_path,omitempty"`
	Exists     bool   `json:"exists"`
	Configured bool   `json:"configured"`
	RawValue   string `json:"raw_value,omitempty"`
}

// NormalizeCDPHostType 将外部传入的宿主标识归一化为 CDP 引擎内部标准宿主类型。
// VS Code 扩展别名 "vscode" 与 "extension" 均统一归一化为 model.HostTypeExtension。
func NormalizeCDPHostType(hostType model.HostType) (model.HostType, bool) {
	trimmed := strings.ToLower(strings.TrimSpace(string(hostType)))
	switch model.HostType(trimmed) {
	case model.HostTypeApp:
		return model.HostTypeApp, true
	case model.HostTypeIDE:
		return model.HostTypeIDE, true
	case model.HostTypeExtension, model.HostTypeVSCode:
		return model.HostTypeExtension, true
	default:
		return "", false
	}
}

// CDPHostDisplayName 返回面向用户与日志的宿主展示名称。
func CDPHostDisplayName(hostType model.HostType) string {
	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return string(hostType)
	}
	switch norm {
	case model.HostTypeApp:
		return "Antigravity App"
	case model.HostTypeIDE:
		return "Antigravity IDE"
	case model.HostTypeExtension:
		return "VS Code"
	default:
		return string(norm)
	}
}

// SupportsArgvDebug 判断宿主是否支持通过写入 argv.json 开启 remote-debugging-port。
func SupportsArgvDebug(hostType model.HostType) bool {
	norm, ok := NormalizeCDPHostType(hostType)
	return ok && (norm == model.HostTypeIDE || norm == model.HostTypeExtension)
}

func resolveHostUserDataDirForOS(goos, home, appData, configHome string, hostType model.HostType) (string, error) {
	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return "", fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}

	var dirName string
	switch norm {
	case model.HostTypeApp:
		dirName = "Antigravity"
	case model.HostTypeIDE:
		dirName = "Antigravity IDE"
	case model.HostTypeExtension:
		dirName = "Code"
	}

	switch goos {
	case "darwin":
		if home == "" {
			return "", fmt.Errorf("无法获取用户主目录")
		}
		return filepath.Join(home, "Library", "Application Support", dirName), nil
	case "windows":
		base := strings.TrimSpace(appData)
		if base == "" {
			if home == "" {
				return "", fmt.Errorf("无法获取 APPDATA 或用户主目录")
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(base, dirName), nil
	default:
		base := strings.TrimSpace(configHome)
		if base == "" {
			if home == "" {
				return "", fmt.Errorf("无法获取 XDG_CONFIG_HOME 或用户主目录")
			}
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, dirName), nil
	}
}

// ResolveHostDevToolsActivePortPath 解析指定宿主的 DevToolsActivePort 跨平台路径。
func ResolveHostDevToolsActivePortPath(hostType model.HostType) (string, error) {
	home, _ := os.UserHomeDir()
	userDataDir, err := resolveHostUserDataDirForOS(
		runtime.GOOS,
		home,
		os.Getenv("APPDATA"),
		os.Getenv("XDG_CONFIG_HOME"),
		hostType,
	)
	if err != nil {
		return "", err
	}
	return filepath.Join(userDataDir, "DevToolsActivePort"), nil
}

// ParseDevToolsActivePortFile 读取并校验 DevToolsActivePort 文件（第1行为端口，第2行为 WebSocket 路径）。
func ParseDevToolsActivePortFile(filePath string) (*DevToolsActivePortInfo, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("DevToolsActivePort 不是常规文件: %s", filePath)
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) < 2 {
		return nil, fmt.Errorf("DevToolsActivePort 格式不完整，缺少端口或调试路径: %s", filePath)
	}

	port, err := strconv.Atoi(lines[0])
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("DevToolsActivePort 端口号无效 (%q): %s", lines[0], filePath)
	}

	browserPath := lines[1]
	if !strings.HasPrefix(browserPath, "/") {
		return nil, fmt.Errorf("DevToolsActivePort 浏览器调试路径无效 (%q): %s", browserPath, filePath)
	}

	return &DevToolsActivePortInfo{
		FilePath:     filePath,
		Port:         port,
		BrowserPath:  browserPath,
		WebSocketURL: fmt.Sprintf("ws://127.0.0.1:%d%s", port, browserPath),
	}, nil
}

// ReadHostDevToolsActivePort 解析并读取指定宿主当前的 DevToolsActivePort 信息。
func ReadHostDevToolsActivePort(hostType model.HostType) (*DevToolsActivePortInfo, error) {
	filePath, err := ResolveHostDevToolsActivePortPath(hostType)
	if err != nil {
		return nil, err
	}
	return ParseDevToolsActivePortFile(filePath)
}

func resolveHostArgvPathForHome(home string, hostType model.HostType) (string, error) {
	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return "", fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}
	if !SupportsArgvDebug(norm) {
		return "", ErrArgvDebugUnsupported
	}
	if strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("无法获取用户主目录")
	}
	switch norm {
	case model.HostTypeIDE:
		return filepath.Join(home, ".antigravity-ide", "argv.json"), nil
	case model.HostTypeExtension:
		return filepath.Join(home, ".vscode", "argv.json"), nil
	default:
		return "", ErrArgvDebugUnsupported
	}
}

// ResolveHostArgvPath 解析 Antigravity IDE 或 VS Code 的 argv.json 路径。
func ResolveHostArgvPath(hostType model.HostType) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return resolveHostArgvPathForHome(home, hostType)
}

// InspectHostArgvDebug 检测指定宿主的 argv.json 调试配置状态。
func InspectHostArgvDebug(hostType model.HostType) (ArgvDebugStatus, error) {
	norm, ok := NormalizeCDPHostType(hostType)
	if !ok {
		return ArgvDebugStatus{}, fmt.Errorf("不支持 CDP 的宿主类型: %q", hostType)
	}
	if !SupportsArgvDebug(norm) {
		return ArgvDebugStatus{Supported: false}, nil
	}
	filePath, err := ResolveHostArgvPath(norm)
	if err != nil {
		return ArgvDebugStatus{Supported: true}, err
	}
	return InspectArgvDebugFile(filePath)
}

// InspectArgvDebugFile 读取并检测指定 argv.json 文件中的 remote-debugging-port 状态。
// 注意：VS Code / Antigravity IDE 白名单要求值必须为字符串（例如 "0"），数值型将被忽略。
func InspectArgvDebugFile(filePath string) (ArgvDebugStatus, error) {
	status := ArgvDebugStatus{
		Supported: true,
		FilePath:  filePath,
	}
	info, err := os.Lstat(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return status, nil
	}
	if err != nil {
		return status, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return status, fmt.Errorf("拒绝读取软链接 argv.json: %s", filePath)
	}
	if info.IsDir() {
		return status, fmt.Errorf("argv.json 目标路径是目录: %s", filePath)
	}
	status.Exists = true

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return status, err
	}
	_, body := splitUTF8BOM(string(raw))
	if strings.TrimSpace(string(sanitizeJSONCForOffsets([]byte(body)))) == "" {
		return status, nil
	}

	fields, err := parseOwnershipSettings(body)
	if err != nil {
		return status, fmt.Errorf("解析 argv.json 失败: %w", err)
	}
	field, exists := fields["remote-debugging-port"]
	if !exists {
		return status, nil
	}

	var strVal string
	if err := json.Unmarshal(field.value, &strVal); err != nil {
		// 非字符串类型（如数字 0）在 VS Code 白名单中无效，记录原值但标记未正确配置
		status.RawValue = strings.TrimSpace(string(field.value))
		status.Configured = false
		return status, nil
	}
	strVal = strings.TrimSpace(strVal)
	status.RawValue = strVal
	status.Configured = isValidArgvDebugPortString(strVal)
	return status, nil
}

func isValidArgvDebugPortString(val string) bool {
	if val == "" {
		return false
	}
	port, err := strconv.Atoi(val)
	if err != nil {
		return false
	}
	return port >= 0 && port <= 65535
}

// EnableHostArgvDebug 为 Antigravity IDE 或 VS Code 安全写入 "remote-debugging-port": "0"。
// 保留原文件注释及现有字段，并在首次修改时生成 .studio.bak 备份。
func EnableHostArgvDebug(hostType model.HostType) (bool, string, error) {
	filePath, err := ResolveHostArgvPath(hostType)
	if err != nil {
		return false, "", err
	}
	return EnableArgvRemoteDebugFile(filePath)
}

// EnableArgvRemoteDebugFile 安全修改指定 argv.json 文件以启用 "remote-debugging-port": "0"。
// 返回值：是否实际改动文件、备份文件路径（若有）、以及错误信息。
func EnableArgvRemoteDebugFile(filePath string) (bool, string, error) {
	argvWriteMu.Lock()
	defer argvWriteMu.Unlock()

	if strings.TrimSpace(filePath) == "" {
		return false, "", fmt.Errorf("argv.json 路径不能为空")
	}

	info, statErr := os.Lstat(filePath)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return false, "", statErr
	}
	if statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return false, "", fmt.Errorf("拒绝修改软链接 argv.json: %s", filePath)
		}
		if info.IsDir() {
			return false, "", fmt.Errorf("argv.json 目标路径是目录: %s", filePath)
		}
	}

	const key = "remote-debugging-port"
	const targetVal = "0"

	// 文件尚不存在时直接创建最小配置
	if errors.Is(statErr, os.ErrNotExist) {
		initial := "{\n\t\"remote-debugging-port\": \"0\"\n}\n"
		if err := store.WriteFileAtomically(filePath, []byte(initial), true); err != nil {
			return false, "", fmt.Errorf("写入新 argv.json 失败: %w", err)
		}
		return true, "", nil
	}

	origBytes, err := os.ReadFile(filePath)
	if err != nil {
		return false, "", fmt.Errorf("读取 argv.json 失败: %w", err)
	}

	bom, body := splitUTF8BOM(string(origBytes))
	var updatedBody string

	if strings.TrimSpace(string(sanitizeJSONCForOffsets([]byte(body)))) == "" {
		// 空文件或纯注释文件：保留原有注释并追加空对象或最小配置
		if strings.TrimSpace(body) == "" {
			updatedBody = "{\n\t\"remote-debugging-port\": \"0\"\n}\n"
		} else {
			sep := "\n"
			if strings.HasSuffix(body, "\n") {
				sep = ""
			}
			updatedBody = body + sep + "{\n\t\"remote-debugging-port\": \"0\"\n}\n"
		}
	} else {
		fields, parseErr := parseOwnershipSettings(body)
		if parseErr != nil {
			return false, "", fmt.Errorf("argv.json 格式异常，为保护原有配置已拒绝写入: %w", parseErr)
		}
		if field, exists := fields[key]; exists {
			var existingStr string
			if json.Unmarshal(field.value, &existingStr) == nil && existingStr == targetVal {
				return false, "", nil
			}
		}
		updatedBody, err = upsertJSONCStringField(body, key, targetVal, fields)
		if err != nil {
			return false, "", fmt.Errorf("更新 argv.json 字段失败: %w", err)
		}
	}

	// 二次校验写入前的内容仍然能正确解析且保留有效字段
	verifiedFields, verifyErr := parseOwnershipSettings(updatedBody)
	if verifyErr != nil {
		return false, "", fmt.Errorf("更新后 argv.json 校验失败，已中止写入: %w", verifyErr)
	}
	verifiedField, ok := verifiedFields[key]
	if !ok {
		return false, "", fmt.Errorf("更新后 argv.json 缺少 %s 字段", key)
	}
	var verifiedStr string
	if json.Unmarshal(verifiedField.value, &verifiedStr) != nil || verifiedStr != targetVal {
		return false, "", fmt.Errorf("更新后 %s 字段值校验失败", key)
	}

	// 首次修改前保留原始配置备份
	backupPath := filePath + ".studio.bak"
	backupWritten := ""
	if bInfo, bErr := os.Lstat(backupPath); errors.Is(bErr, os.ErrNotExist) {
		if err := store.WriteFileAtomically(backupPath, origBytes, true); err != nil {
			return false, "", fmt.Errorf("创建 argv.json 备份失败: %w", err)
		}
		backupWritten = backupPath
	} else if bErr != nil {
		return false, "", fmt.Errorf("检查 argv.json 备份失败: %w", bErr)
	} else if bInfo.Mode()&os.ModeSymlink != 0 {
		return false, "", fmt.Errorf("argv.json 备份路径存在异常软链接: %s", backupPath)
	} else {
		backupWritten = backupPath
	}

	finalBytes := []byte(bom + updatedBody)
	if err := store.WriteFileAtomically(filePath, finalBytes, true); err != nil {
		return false, backupWritten, fmt.Errorf("原子写入 argv.json 失败: %w", err)
	}
	return true, backupWritten, nil
}

func splitUTF8BOM(s string) (bom string, body string) {
	const utf8BOM = "\xef\xbb\xbf"
	if strings.HasPrefix(s, utf8BOM) {
		return utf8BOM, strings.TrimPrefix(s, utf8BOM)
	}
	return "", s
}

// upsertJSONCStringField 在保留全部 JSONC 注释、格式和既有字段的前提下，设置或插入字符串类型字段。
func upsertJSONCStringField(content, key, value string, fields map[string]ownershipSetting) (string, error) {
	encodedValue, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if field, exists := fields[key]; exists {
		return content[:field.valueStart] + string(encodedValue) + content[field.end:], nil
	}

	sanitized := string(sanitizeJSONCForOffsets([]byte(content)))
	closingBrace := strings.LastIndex(sanitized, "}")
	if closingBrace < 0 {
		return "", fmt.Errorf("argv.json 缺少结束大括号")
	}

	encodedKey, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	indent := detectJSONCIndent(content, sanitized, fields)
	lineBreak := "\n"
	if strings.Contains(content, "\r\n") {
		lineBreak = "\r\n"
	}

	if len(fields) == 0 {
		// 空对象，例如 {} 或仅含注释的 { // ... }
		openingBrace := strings.Index(sanitized, "{")
		if openingBrace >= 0 && closingBrace > openingBrace {
			between := content[openingBrace+1 : closingBrace]
			if strings.TrimSpace(between) == "" {
				return content[:openingBrace+1] + lineBreak + indent + string(encodedKey) + ": " + string(encodedValue) + lineBreak + content[closingBrace:], nil
			}
		}
		prefix := ""
		if closingBrace > 0 && content[closingBrace-1] != '\n' {
			prefix = lineBreak
		}
		return content[:closingBrace] + prefix + indent + string(encodedKey) + ": " + string(encodedValue) + lineBreak + content[closingBrace:], nil
	}

	// 定位最后一个字段的结束位置，确保逗号严格落在字段值之后、任何行尾注释之前
	lastEnd := 0
	for _, field := range fields {
		if field.end > lastEnd {
			lastEnd = field.end
		}
	}
	if lastEnd <= 0 || lastEnd > closingBrace {
		return "", fmt.Errorf("argv.json 末字段偏移越界")
	}

	hasTrailingComma := hasNonCommentComma(content[lastEnd:closingBrace])

	var b strings.Builder
	b.Grow(len(content) + len(encodedKey) + len(encodedValue) + 16)
	b.WriteString(content[:lastEnd])
	if !hasTrailingComma {
		b.WriteByte(',')
	}
	tail := content[lastEnd:closingBrace]
	b.WriteString(tail)
	if len(tail) > 0 && !strings.HasSuffix(tail, "\n") {
		b.WriteString(lineBreak)
	}
	b.WriteString(indent)
	b.Write(encodedKey)
	b.WriteString(": ")
	b.Write(encodedValue)
	b.WriteString(lineBreak)
	b.WriteString(content[closingBrace:])
	return b.String(), nil
}

// hasNonCommentComma 判断 JSONC 片段中（忽略 // 与 /* */ 注释后）是否已包含逗号。
func hasNonCommentComma(segment string) bool {
	for i := 0; i < len(segment); i++ {
		if segment[i] == '/' && i+1 < len(segment) {
			if segment[i+1] == '/' {
				i += 2
				for i < len(segment) && segment[i] != '\n' {
					i++
				}
				continue
			}
			if segment[i+1] == '*' {
				i += 2
				for i+1 < len(segment) && !(segment[i] == '*' && segment[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		if segment[i] == ',' {
			return true
		}
	}
	return false
}

// detectJSONCIndent 探测已有 JSONC 对象中的字段行首缩进风格（如 \t 或空格）。
func detectJSONCIndent(content, sanitized string, fields map[string]ownershipSetting) string {
	for _, field := range fields {
		pos := field.start
		if pos > len(sanitized) {
			continue
		}
		// 向后跳过前导空白/逗号直到遇到键名引号
		for pos < len(sanitized) && (sanitized[pos] == ' ' || sanitized[pos] == '\t' || sanitized[pos] == '\r' || sanitized[pos] == '\n' || sanitized[pos] == ',') {
			pos++
		}
		lineStart := strings.LastIndexByte(content[:pos], '\n')
		if lineStart >= 0 {
			indent := content[lineStart+1 : pos]
			if indent != "" && strings.Trim(indent, " \t") == "" {
				return indent
			}
		}
	}
	return "\t"
}
