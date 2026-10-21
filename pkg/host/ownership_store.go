package host

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	ReceiptSchemaVersion     = 1
	EnvironmentKey           = "CLOUD_CODE_URL"
	IdeSettingKey            = "jetski.cloudCodeUrl"
	ExtensionStudioKey       = "antigravity.studioProxyUrl"
	ExtensionProxySupportKey = "http.proxySupport"
)

// HostOwnershipStore 宿主接管收据与事务性回滚中心
type HostOwnershipStore struct {
	mu         sync.Mutex
	baseDir    string
	launchFile string
	envFile    string
	ideFile    string
	extFile    string
}

// NewHostOwnershipStore 创建宿主接管收据仓储。
//
// 路径与文件名必须与 CMP `HostOwnershipStore` 完全一致：收据直接放在应用数据根目录
// （不是 `ownership/` 子目录），否则两个版本互相读不到对方写入的接管状态，
// 会出现「CMP 已接管 IDE，Go 版仍显示直连」这类状态漂移。
func NewHostOwnershipStore(appDataDir string) *HostOwnershipStore {
	return &HostOwnershipStore{
		baseDir:    appDataDir,
		launchFile: filepath.Join(appDataDir, "host-launch-ownership.json"),
		envFile:    filepath.Join(appDataDir, "environment-ownership.json"),
		ideFile:    filepath.Join(appDataDir, "ide-settings-ownership.json"),
		extFile:    filepath.Join(appDataDir, "extension-settings-ownership.json"),
	}
}

// DefaultOwnershipStore 单例工厂
var (
	defaultOwnershipStore *HostOwnershipStore
	ownershipOnce         sync.Once
)

func GetDefaultOwnershipStore() *HostOwnershipStore {
	ownershipOnce.Do(func() {
		defaultOwnershipStore = NewHostOwnershipStore(model.GetAppDataDir())
	})
	return defaultOwnershipStore
}

// SetDefaultOwnershipStoreForTest 替换默认收据仓储，供测试隔离磁盘副作用。
func SetDefaultOwnershipStoreForTest(store *HostOwnershipStore) {
	ownershipOnce.Do(func() {})
	defaultOwnershipStore = store
}

// --------------------------------------------------------------------------
// 环境变量 (CLOUD_CODE_URL) 软引用计数管理
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadEnvironmentReceipt() (*model.EnvironmentReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readEnvUnlocked()
}

func (s *HostOwnershipStore) readEnvUnlocked() (*model.EnvironmentReceipt, error) {
	data, err := os.ReadFile(s.envFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.EnvironmentReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableEnvironment(owner model.HostType, proxyPort int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	prev, _ := s.readEnvUnlocked()

	currentSystemUrl := readSystemEnvironmentUrl()
	var originalEndpoint string
	if currentSystemUrl != "" && !isLocalLoopback(currentSystemUrl) {
		originalEndpoint = currentSystemUrl
	} else if prev != nil && prev.OriginalEndpoint != "" && !isLocalLoopback(prev.OriginalEndpoint) {
		originalEndpoint = prev.OriginalEndpoint
	}

	receipt := &model.EnvironmentReceipt{
		SchemaVersion:    ReceiptSchemaVersion,
		ManagedEndpoint:  endpoint,
		OriginalEndpoint: originalEndpoint,
		AppOwner:         owner == model.HostTypeApp || (prev != nil && prev.AppOwner),
		CliOwner:         owner == model.HostTypeCLI || (prev != nil && prev.CliOwner),
		ExtensionOwner:   owner == model.HostTypeExtension || owner == model.HostTypeVSCode || (prev != nil && prev.ExtensionOwner),
		IdeOwner:         owner == model.HostTypeIDE || (prev != nil && prev.IdeOwner),
	}

	if err := s.atomicWriteJSON(s.envFile, receipt); err != nil {
		return err
	}

	if err := writeSystemEnvironmentUrl(endpoint); err != nil {
		// 回滚收据
		if prev != nil {
			_ = s.atomicWriteJSON(s.envFile, prev)
		} else {
			_ = os.Remove(s.envFile)
		}
		return fmt.Errorf("设置系统环境变量 %s 失败: %w", EnvironmentKey, err)
	}

	return nil
}

func (s *HostOwnershipStore) DisableEnvironment(owner model.HostType) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev, _ := s.readEnvUnlocked()
	if prev == nil {
		return nil
	}

	switch owner {
	case model.HostTypeApp:
		prev.AppOwner = false
	case model.HostTypeCLI:
		prev.CliOwner = false
	case model.HostTypeExtension, model.HostTypeVSCode:
		prev.ExtensionOwner = false
	case model.HostTypeIDE:
		prev.IdeOwner = false
	}

	if !prev.HasNoOwner() {
		// 还有其他宿主在托管，更新收据并保留全局环境
		return s.atomicWriteJSON(s.envFile, prev)
	}

	// 所有 Owner 已全部注销，恢复原始环境变量或彻底删除
	if prev.OriginalEndpoint != "" && !isLocalLoopback(prev.OriginalEndpoint) {
		_ = writeSystemEnvironmentUrl(prev.OriginalEndpoint)
	} else {
		_ = unsetSystemEnvironmentUrl()
	}

	_ = os.Remove(s.envFile)
	return nil
}

// MigrateLegacyEnvironment 迁移并恢复系统全局残留环境变量（1:1 对齐 CMP HostOwnershipStore.migrateLegacyEnvironment）
func (s *HostOwnershipStore) MigrateLegacyEnvironment() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	receipt, err := s.readEnvUnlocked()
	if err != nil {
		return err
	}
	current := readSystemEnvironmentUrl()
	if receipt != nil && current == receipt.ManagedEndpoint {
		if receipt.OriginalEndpoint != "" && !isLocalLoopback(receipt.OriginalEndpoint) {
			_ = writeSystemEnvironmentUrl(receipt.OriginalEndpoint)
		} else {
			_ = unsetSystemEnvironmentUrl()
		}
	} else if current != "" {
		_ = unsetSystemEnvironmentUrl()
	}
	_ = os.Remove(s.envFile)
	return nil
}

// ReadExternalSystemUrl 读取系统全局环境变量 CLOUD_CODE_URL 当前实际值
func (s *HostOwnershipStore) ReadExternalSystemUrl() string {
	return readSystemEnvironmentUrl()
}

// --------------------------------------------------------------------------
// 独立启动端点 (Launch Receipts)
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadLaunchReceipt() (*model.LaunchReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readLaunchUnlocked()
}

func (s *HostOwnershipStore) readLaunchUnlocked() (*model.LaunchReceipt, error) {
	data, err := os.ReadFile(s.launchFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.LaunchReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableLaunchIntegration(owner model.HostType, proxyPort int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	receipt, _ := s.readLaunchUnlocked()
	if receipt == nil {
		receipt = &model.LaunchReceipt{SchemaVersion: ReceiptSchemaVersion}
	}

	switch owner {
	case model.HostTypeApp:
		receipt.AppEndpoint = endpoint
	case model.HostTypeCLI:
		receipt.CliEndpoint = endpoint
	case model.HostTypeIDE:
		receipt.IdeEndpoint = endpoint
	}

	return s.atomicWriteJSON(s.launchFile, receipt)
}

func (s *HostOwnershipStore) DisableLaunchIntegration(owner model.HostType) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	receipt, _ := s.readLaunchUnlocked()
	if receipt == nil {
		return nil
	}

	switch owner {
	case model.HostTypeApp:
		receipt.AppEndpoint = ""
	case model.HostTypeCLI:
		receipt.CliEndpoint = ""
	case model.HostTypeIDE:
		receipt.IdeEndpoint = ""
	}

	if receipt.AppEndpoint == "" && receipt.CliEndpoint == "" && receipt.IdeEndpoint == "" {
		_ = os.Remove(s.launchFile)
		return nil
	}

	return s.atomicWriteJSON(s.launchFile, receipt)
}

// --------------------------------------------------------------------------
// VS Code 扩展配置收据 (ExtensionReceipt)
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadExtensionReceipt() (*model.ExtensionReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readExtUnlocked()
}

func (s *HostOwnershipStore) readExtUnlocked() (*model.ExtensionReceipt, error) {
	data, err := os.ReadFile(s.extFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.ExtensionReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableExtension(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	originalContent := "{}"
	if data, err := os.ReadFile(settingsPath); err == nil {
		originalContent = string(data)
	}

	receipt := &model.ExtensionReceipt{
		SchemaVersion:   ReceiptSchemaVersion,
		SettingsPath:    settingsPath,
		ManagedEndpoint: endpoint,
		OriginalContent: originalContent,
	}

	if err := s.atomicWriteJSON(s.extFile, receipt); err != nil {
		return err
	}

	// 仅定向清理针对当前 Studio 端口的 http.proxy，绝对保留用户的上游科学上网代理
	_ = os.MkdirAll(filepath.Dir(settingsPath), 0755)
	var settingsMap map[string]any
	if err := json.Unmarshal([]byte(originalContent), &settingsMap); err == nil && settingsMap != nil {
		if proxyVal, ok := settingsMap["http.proxy"].(string); ok {
			if strings.Contains(proxyVal, fmt.Sprintf(":%d", proxyPort)) {
				delete(settingsMap, "http.proxy")
			}
		}
		delete(settingsMap, "antigravity.studioProxyUrl")
		if updated, err := json.MarshalIndent(settingsMap, "", "    "); err == nil {
			_ = os.WriteFile(settingsPath, updated, 0644)
		}
	}

	return nil
}

func (s *HostOwnershipStore) DisableExtension(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.extFile)
	if err == nil {
		var receipt model.ExtensionReceipt
		if json.Unmarshal(data, &receipt) == nil && receipt.OriginalContent != "" {
			targetPath := settingsPath
			if targetPath == "" {
				targetPath = receipt.SettingsPath
			}
			if targetPath != "" {
				if _, statErr := os.Stat(targetPath); statErr == nil {
					_ = os.WriteFile(targetPath, []byte(receipt.OriginalContent), 0644)
				}
			}
		}
	}

	_ = os.Remove(s.extFile)
	return nil
}

// --------------------------------------------------------------------------
// IDE 配置收据 (IdeReceipt)
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) ReadIdeReceipt() (*model.IdeReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readIdeUnlocked()
}

func (s *HostOwnershipStore) readIdeUnlocked() (*model.IdeReceipt, error) {
	data, err := os.ReadFile(s.ideFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt model.IdeReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableIde(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	originalContent := "{}"
	if data, err := os.ReadFile(settingsPath); err == nil && len(data) > 0 {
		originalContent = string(data)
	}

	prev, _ := s.readIdeUnlocked()
	if prev != nil && prev.OriginalContent != "" && prev.SettingsPath == settingsPath {
		originalContent = prev.OriginalContent
	}

	receipt := &model.IdeReceipt{
		SchemaVersion:   ReceiptSchemaVersion,
		SettingsPath:    settingsPath,
		ManagedEndpoint: endpoint,
		OriginalContent: originalContent,
	}

	if err := s.atomicWriteJSON(s.ideFile, receipt); err != nil {
		return err
	}

	currentContent := "{}"
	if data, err := os.ReadFile(settingsPath); err == nil && len(data) > 0 {
		currentContent = string(data)
	}
	injected := updateJetskiEndpoint(currentContent, endpoint)
	_ = os.MkdirAll(filepath.Dir(settingsPath), 0755)
	return os.WriteFile(settingsPath, []byte(injected), 0644)
}

func (s *HostOwnershipStore) DisableIde(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	receipt, _ := s.readIdeUnlocked()
	targetPath := settingsPath
	if targetPath == "" && receipt != nil {
		targetPath = receipt.SettingsPath
	}
	if targetPath == "" {
		_ = os.Remove(s.ideFile)
		return nil
	}

	content, err := os.ReadFile(targetPath)
	if err == nil {
		updated := string(content)
		if receipt != nil && receipt.SettingsPath == targetPath {
			updated = restoreManagedJetskiEndpoint(updated, receipt)
		} else if endpoint, ok := extractJetskiEndpoint(updated); ok && isLocalLoopback(endpoint) {
			// 非收据文件只清理 Studio 写入的本机回环端点，保留用户配置的外部地址。
			updated = removeJetskiEndpoint(updated)
		}
		if updated != string(content) {
			_ = os.WriteFile(targetPath, []byte(updated), 0644)
		}
	}

	_ = os.Remove(s.ideFile)
	return nil
}

// --------------------------------------------------------------------------
// 全量原子回滚
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) RollbackAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. 回滚环境变量
	if envReceipt, _ := s.readEnvUnlocked(); envReceipt != nil {
		if envReceipt.OriginalEndpoint != "" && !isLocalLoopback(envReceipt.OriginalEndpoint) {
			_ = writeSystemEnvironmentUrl(envReceipt.OriginalEndpoint)
		} else {
			_ = unsetSystemEnvironmentUrl()
		}
		_ = os.Remove(s.envFile)
	}

	// 2. 清理启动端点
	_ = os.Remove(s.launchFile)

	// 3. 回滚 VS Code 扩展设置
	if data, err := os.ReadFile(s.extFile); err == nil {
		var extReceipt model.ExtensionReceipt
		if json.Unmarshal(data, &extReceipt) == nil && extReceipt.OriginalContent != "" {
			if _, statErr := os.Stat(extReceipt.SettingsPath); statErr == nil {
				_ = os.WriteFile(extReceipt.SettingsPath, []byte(extReceipt.OriginalContent), 0644)
			}
		}
		_ = os.Remove(s.extFile)
	}

	// 4. 回滚 IDE 设置
	if data, err := os.ReadFile(s.ideFile); err == nil {
		var ideReceipt model.IdeReceipt
		if json.Unmarshal(data, &ideReceipt) == nil && ideReceipt.OriginalContent != "" {
			if _, statErr := os.Stat(ideReceipt.SettingsPath); statErr == nil {
				_ = os.WriteFile(ideReceipt.SettingsPath, []byte(ideReceipt.OriginalContent), 0644)
			}
		}
		_ = os.Remove(s.ideFile)
	}

	// 5. 清理 CLI 启动器脚本
	_ = UninstallCliLauncher()

	return nil
}

// --------------------------------------------------------------------------
// 底层系统工具与文件原子写入辅助
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) atomicWriteJSON(target string, v any) error {
	bytes, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(target)
	_ = os.MkdirAll(dir, 0700)
	tmp := fmt.Sprintf("%s.tmp.%d.%d", target, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmp, bytes, 0600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0600)
	return os.Rename(tmp, target)
}

func isLocalLoopback(endpoint string) bool {
	ep := strings.ToLower(endpoint)
	return strings.Contains(ep, "127.0.0.1") || strings.Contains(ep, "localhost") || strings.Contains(ep, "::1")
}

var (
	systemEnvMu       sync.RWMutex
	systemEnvReader   = readSystemEnvironmentUrlDefault
	systemEnvWriter   = writeSystemEnvironmentUrlDefault
	systemEnvUnsetter = unsetSystemEnvironmentUrlDefault
)

// SetSystemEnvHooksForTest 允许单元测试注入模拟的环境变量读写钩子
func SetSystemEnvHooksForTest(
	reader func() string,
	writer func(string) error,
	unsetter func() error,
) {
	systemEnvMu.Lock()
	defer systemEnvMu.Unlock()
	if reader == nil {
		systemEnvReader = readSystemEnvironmentUrlDefault
	} else {
		systemEnvReader = reader
	}
	if writer == nil {
		systemEnvWriter = writeSystemEnvironmentUrlDefault
	} else {
		systemEnvWriter = writer
	}
	if unsetter == nil {
		systemEnvUnsetter = unsetSystemEnvironmentUrlDefault
	} else {
		systemEnvUnsetter = unsetter
	}
}

func readSystemEnvironmentUrl() string {
	systemEnvMu.RLock()
	fn := systemEnvReader
	systemEnvMu.RUnlock()
	return fn()
}

func writeSystemEnvironmentUrl(endpoint string) error {
	systemEnvMu.RLock()
	fn := systemEnvWriter
	systemEnvMu.RUnlock()
	return fn(endpoint)
}

func unsetSystemEnvironmentUrl() error {
	systemEnvMu.RLock()
	fn := systemEnvUnsetter
	systemEnvMu.RUnlock()
	return fn()
}

func readSystemEnvironmentUrlDefault() string {
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("launchctl", "getenv", EnvironmentKey).Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	} else if runtime.GOOS == "windows" {
		out, err := exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf("[Environment]::GetEnvironmentVariable('%s', 'User')", EnvironmentKey)).Output()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	return os.Getenv(EnvironmentKey)
}

func writeSystemEnvironmentUrlDefault(endpoint string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("launchctl", "setenv", EnvironmentKey, endpoint).Run()
	} else if runtime.GOOS == "windows" {
		cmd := fmt.Sprintf("[Environment]::SetEnvironmentVariable('%s', '%s', 'User')", EnvironmentKey, endpoint)
		return exec.Command("powershell", "-NoProfile", "-Command", cmd).Run()
	}
	return os.Setenv(EnvironmentKey, endpoint)
}

func unsetSystemEnvironmentUrlDefault() error {
	if runtime.GOOS == "darwin" {
		return exec.Command("launchctl", "unsetenv", EnvironmentKey).Run()
	} else if runtime.GOOS == "windows" {
		cmd := fmt.Sprintf("[Environment]::SetEnvironmentVariable('%s', $null, 'User')", EnvironmentKey)
		return exec.Command("powershell", "-NoProfile", "-Command", cmd).Run()
	}
	return os.Unsetenv(EnvironmentKey)
}

// cleanStudioHttpProxy 仅清理指向 Studio 回环端口的 http.proxy，保留用户外部科学上网代理
func cleanStudioHttpProxy(content string, proxyPort int) string {
	target := fmt.Sprintf("127.0.0.1:%d", proxyPort)
	if !strings.Contains(content, target) {
		return content
	}
	// 简单安全的逐行或关键字替换
	lines := strings.Split(content, "\n")
	var result []string
	for _, line := range lines {
		if strings.Contains(line, "http.proxy") && strings.Contains(line, target) {
			continue // 剔除针对 studio 端口的代理行
		}
		result = append(result, line)
	}
	return strings.Join(result, "\n")
}

// IDE 端点相关的行内/整行正则（1:1 对齐 CMP `HostOwnershipStore.IDE_ENDPOINT_REGEX` / `IDE_LINE_REGEX`）。
var (
	ideEndpointRegex = regexp.MustCompile(`"` + regexp.QuoteMeta(IdeSettingKey) + `"\s*:\s*"([^"]*)"`)
	ideLineRegex     = regexp.MustCompile(`(?m)^[ \t]*"` + regexp.QuoteMeta(IdeSettingKey) + `"\s*:\s*"[^"]*"\s*,?[ \t]*\r?\n?`)
)

// extractJetskiEndpoint 读取 settings.json 中当前的 jetski.cloudCodeUrl。
func extractJetskiEndpoint(content string) (string, bool) {
	m := ideEndpointRegex.FindStringSubmatchIndex(content)
	if m == nil {
		return "", false
	}
	return content[m[2]:m[3]], true
}

// updateJetskiEndpoint 仅替换或插入 jetski.cloudCodeUrl 的值，
// 不重新序列化整个文件，完整保留注释、缩进与其他配置（对齐 CMP `updateIdeEndpoint`）。
func updateJetskiEndpoint(content string, endpoint string) string {
	if loc := ideEndpointRegex.FindStringSubmatchIndex(content); loc != nil {
		return content[:loc[2]] + endpoint + content[loc[3]:]
	}
	closingBrace := strings.LastIndex(content, "}")
	if closingBrace < 0 {
		return fmt.Sprintf("{\n  \"%s\": \"%s\"\n}\n", IdeSettingKey, endpoint)
	}
	prefix := content[:closingBrace]
	suffix := content[closingBrace:]
	trimmedPrefix := strings.TrimRight(prefix, " \t\r\n")
	separator := ",\n"
	if strings.HasSuffix(trimmedPrefix, "{") || strings.HasSuffix(trimmedPrefix, ",") {
		separator = "\n"
	}
	return prefix + separator + fmt.Sprintf("  \"%s\": \"%s\"\n", IdeSettingKey, endpoint) + suffix
}

// removeJetskiEndpoint 仅删除 jetski.cloudCodeUrl 这一项，保留其余配置与格式
// （对齐 CMP `removeIdeEndpoint`）。
func removeJetskiEndpoint(content string) string {
	if loc := ideLineRegex.FindStringIndex(content); loc != nil {
		content = content[:loc[0]] + content[loc[1]:]
	} else if loc := ideEndpointRegex.FindStringIndex(content); loc != nil {
		end := loc[1]
		for i := loc[1]; i < len(content); i++ {
			if content[i] != ' ' && content[i] != '\t' && content[i] != '\r' && content[i] != '\n' {
				if content[i] == ',' {
					end = i + 1
				}
				break
			}
		}
		content = content[:loc[0]] + content[end:]
	}
	content = regexp.MustCompile(`,(\s*})`).ReplaceAllString(content, "$1")
	content = regexp.MustCompile(`({\s*),`).ReplaceAllString(content, "$1")
	return content
}

// restoreManagedJetskiEndpoint 把收据对应的托管端点回滚到接管前的值。
// 若端点已被外部改掉则保持文件原样；若除托管端点外没有其他改动，直接恢复原始内容，
// 避免重新序列化带来的格式漂移（对齐 CMP `restoreManagedIdeEndpoint`）。
func restoreManagedJetskiEndpoint(content string, receipt *model.IdeReceipt) string {
	if receipt == nil {
		return content
	}
	current, ok := extractJetskiEndpoint(content)
	if !ok || current != receipt.ManagedEndpoint {
		return content
	}
	if content == updateJetskiEndpoint(receipt.OriginalContent, receipt.ManagedEndpoint) {
		return receipt.OriginalContent
	}
	if original, ok := extractJetskiEndpoint(receipt.OriginalContent); ok {
		return updateJetskiEndpoint(content, original)
	}
	return removeJetskiEndpoint(content)
}
