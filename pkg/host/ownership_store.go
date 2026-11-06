package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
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
// 沿用 CMP 的历史路径与文件名，使 Go 能接续旧版接管记录而不丢失恢复依据。
// CMP 已退役，仅支持向 Go 单向迁移；保留路径不表示允许两代程序并行读写。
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
	if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.ManagedEndpoint == "" {
		return nil, fmt.Errorf("invalid environment ownership receipt")
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableEnvironment(owner model.HostType, proxyPort int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	if proxyPort < 1 || proxyPort > 65535 || !validEnvironmentOwner(owner) {
		return fmt.Errorf("invalid environment owner or proxy port")
	}
	prev, _ := s.readEnvUnlocked()
	current, exists, err := readSystemEnvironmentState()
	if err != nil {
		return err
	}
	var originalEndpoint *string
	if exists {
		originalEndpoint = &current
	}
	if prev != nil && exists && (current == prev.ManagedEndpoint || (prev.PreviousManagedEndpoint != "" && current == prev.PreviousManagedEndpoint)) {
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

	if prev != nil && prev.ManagedEndpoint != endpoint {
		receipt.PreviousManagedEndpoint = prev.ManagedEndpoint
	}
	if err := s.atomicWriteJSON(s.envFile, receipt); err != nil {
		return err
	}

	if err := writeSystemEnvironmentUrl(endpoint); err != nil {
		// 系统调用可能在写入后报错或超时，保留写前收据供重试恢复。
		return fmt.Errorf("设置系统环境变量 %s 失败（已保留恢复收据）: %w", EnvironmentKey, err)
	}
	if receipt.PreviousManagedEndpoint != "" {
		receipt.PreviousManagedEndpoint = ""
		return s.atomicWriteJSON(s.envFile, receipt)
	}
	return nil
}

func (s *HostOwnershipStore) DisableEnvironment(owner model.HostType) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !validEnvironmentOwner(owner) {
		return fmt.Errorf("unsupported environment owner %q", owner)
	}
	prev, err := s.readEnvUnlocked()
	if err != nil {
		return removeOwnershipReceipt(s.envFile)
	}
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

	return s.restoreEnvironmentUnlocked(prev)
}

// MigrateLegacyEnvironment 只恢复收据仍拥有的系统环境变量。
func (s *HostOwnershipStore) MigrateLegacyEnvironment() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	receipt, err := s.readEnvUnlocked()
	if err != nil {
		return err
	}
	return s.restoreEnvironmentUnlocked(receipt)
}

func validEnvironmentOwner(owner model.HostType) bool {
	return owner == model.HostTypeApp || owner == model.HostTypeCLI || owner == model.HostTypeIDE || owner == model.HostTypeExtension || owner == model.HostTypeVSCode
}

func (s *HostOwnershipStore) restoreEnvironmentUnlocked(receipt *model.EnvironmentReceipt) error {
	if receipt == nil {
		return nil
	}
	current, exists, err := readSystemEnvironmentState()
	if err != nil {
		return err
	}
	if exists && (current == receipt.ManagedEndpoint || (receipt.PreviousManagedEndpoint != "" && current == receipt.PreviousManagedEndpoint)) {
		if receipt.OriginalEndpoint != nil {
			err = writeSystemEnvironmentUrl(*receipt.OriginalEndpoint)
		} else {
			err = unsetSystemEnvironmentUrl()
		}
		if err != nil {
			return fmt.Errorf("恢复 %s 失败（已保留收据）: %w", EnvironmentKey, err)
		}
	}
	return removeOwnershipReceipt(s.envFile)
}

// ReadExternalSystemUrl 读取系统全局环境变量 CLOUD_CODE_URL 当前实际值
func (s *HostOwnershipStore) ReadExternalSystemUrl() string {
	value, _, _ := s.ReadExternalSystemUrlChecked()
	return value
}

// ReadExternalSystemUrlChecked 区分不存在、空值与平台读取失败。
func (s *HostOwnershipStore) ReadExternalSystemUrlChecked() (string, bool, error) {
	return s.ReadExternalSystemUrlCheckedContext(context.Background())
}

// ReadExternalSystemUrlCheckedContext 保留不存在、空值与错误的区别，并传递调用方的取消信号。
func (s *HostOwnershipStore) ReadExternalSystemUrlCheckedContext(ctx context.Context) (string, bool, error) {
	return readSystemEnvironmentStateContext(ctx)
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

	receipt, err := s.readLaunchUnlocked()
	if err != nil {
		return removeOwnershipReceipt(s.launchFile)
	}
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
		return removeOwnershipReceipt(s.launchFile)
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
	if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.SettingsPath == "" || receipt.ManagedEndpoint == "" || receipt.OriginalContent == "" {
		return nil, fmt.Errorf("invalid extension ownership receipt")
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableExtension(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	prev, _ := s.readExtUnlocked()
	if prev != nil && (prev.SettingsPath != settingsPath || prev.RemovedFields == nil) {
		prev = nil
	}
	content, err := readOwnershipSettings(settingsPath)
	if err != nil {
		return err
	}
	fields, err := parseOwnershipSettings(content)
	if err != nil {
		return err
	}
	receipt := &model.ExtensionReceipt{
		SchemaVersion: ReceiptSchemaVersion, SettingsPath: settingsPath,
		ManagedEndpoint: fmt.Sprintf("http://127.0.0.1:%d", proxyPort),
		OriginalContent: content, RemovedFields: make(map[string]json.RawMessage),
	}
	if prev != nil {
		receipt.OriginalContent = prev.OriginalContent
		for key, value := range prev.RemovedFields {
			receipt.RemovedFields[key] = value
		}
	}
	updated := content
	for _, key := range []string{"http.proxy", ExtensionStudioKey} {
		field, exists := fields[key]
		if !exists {
			continue
		}
		// 再次接管不夺回用户后来设置的字段。
		if prev != nil {
			if _, owned := prev.RemovedFields[key]; owned {
				continue
			}
		}
		if key == "http.proxy" {
			var value string
			if json.Unmarshal(field.value, &value) != nil ||
				(value != receipt.ManagedEndpoint && value != fmt.Sprintf("http://localhost:%d", proxyPort) && value != fmt.Sprintf("http://[::1]:%d", proxyPort)) {
				continue
			}
		}
		receipt.RemovedFields[key] = field.value
		updated, err = editOwnershipSetting(updated, key, nil)
		if err != nil {
			return err
		}
	}
	if err := s.atomicWriteJSON(s.extFile, receipt); err != nil {
		return err
	}
	if updated != content {
		return store.WriteFileAtomically(settingsPath, []byte(updated), true)
	}
	return nil
}

func (s *HostOwnershipStore) DisableExtension(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableExtensionUnlocked(settingsPath)
}

func (s *HostOwnershipStore) disableExtensionUnlocked(settingsPath string) error {
	receipt, err := s.readExtUnlocked()
	if err != nil {
		return removeOwnershipReceipt(s.extFile)
	}
	if receipt == nil {
		return nil
	}
	targetPath := receipt.SettingsPath
	if targetPath == "" {
		targetPath = settingsPath
	}
	if len(receipt.RemovedFields) > 0 && targetPath != "" {
		if data, readErr := os.ReadFile(targetPath); readErr == nil {
			content := string(data)
			if fields, parseErr := parseOwnershipSettings(content); parseErr == nil {
				updated := content
				for _, key := range []string{"http.proxy", ExtensionStudioKey} {
					original, owned := receipt.RemovedFields[key]
					if _, exists := fields[key]; !owned || exists {
						continue
					}
					if next, editErr := editOwnershipSetting(updated, key, original); editErr == nil {
						updated = next
					}
				}
				if updated != content {
					_ = store.WriteFileAtomically(targetPath, []byte(updated), true)
				}
			}
		}
	}
	return removeOwnershipReceipt(s.extFile)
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
	if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.SettingsPath == "" || receipt.ManagedEndpoint == "" || receipt.OriginalContent == "" {
		return nil, fmt.Errorf("invalid IDE ownership receipt")
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableIde(proxyPort int, settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	endpoint := fmt.Sprintf("http://127.0.0.1:%d", proxyPort)
	currentContent, err := readOwnershipSettings(settingsPath)
	if err != nil {
		return err
	}
	if _, err := parseOwnershipSettings(currentContent); err != nil {
		return err
	}
	prev, _ := s.readIdeUnlocked()
	originalContent := currentContent
	if prev != nil && prev.SettingsPath == settingsPath {
		if current, ok := extractJetskiEndpoint(currentContent); ok && (current == prev.ManagedEndpoint || (prev.PreviousManagedEndpoint != "" && current == prev.PreviousManagedEndpoint)) {
			if _, parseErr := parseOwnershipSettings(prev.OriginalContent); parseErr == nil {
				originalContent = prev.OriginalContent
			}
		}
	}

	receipt := &model.IdeReceipt{
		SchemaVersion:   ReceiptSchemaVersion,
		SettingsPath:    settingsPath,
		ManagedEndpoint: endpoint,
		OriginalContent: originalContent,
	}

	if prev != nil && prev.SettingsPath == settingsPath {
		if current, ok := extractJetskiEndpoint(currentContent); ok && current != endpoint &&
			(current == prev.ManagedEndpoint || (prev.PreviousManagedEndpoint != "" && current == prev.PreviousManagedEndpoint)) {
			receipt.PreviousManagedEndpoint = current
		} else if prev.ManagedEndpoint != endpoint {
			receipt.PreviousManagedEndpoint = prev.ManagedEndpoint
		}
	}
	if err := s.atomicWriteJSON(s.ideFile, receipt); err != nil {
		return err
	}

	injected := updateJetskiEndpoint(currentContent, endpoint)
	if _, err := parseOwnershipSettings(injected); err != nil {
		return err
	}
	if err := store.WriteFileAtomically(settingsPath, []byte(injected), true); err != nil {
		return err
	}
	if receipt.PreviousManagedEndpoint != "" {
		receipt.PreviousManagedEndpoint = ""
		return s.atomicWriteJSON(s.ideFile, receipt)
	}
	return nil
}

func (s *HostOwnershipStore) DisableIde(settingsPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableIdeUnlocked(settingsPath, 0)
}

// DisconnectIde 在恢复收据后清理仍指向本网关的残留。
func (s *HostOwnershipStore) DisconnectIde(settingsPath string, proxyPort int) error {
	if proxyPort < 1 || proxyPort > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.disableIdeUnlocked(settingsPath, proxyPort)
}

func (s *HostOwnershipStore) disableIdeUnlocked(settingsPath string, proxyPort int) error {
	receipt, _ := s.readIdeUnlocked()
	if receipt == nil && proxyPort == 0 && settingsPath == "" {
		return removeOwnershipReceipt(s.ideFile)
	}
	var targets []string
	if receipt != nil && receipt.SettingsPath != "" {
		targets = append(targets, receipt.SettingsPath)
	}
	if settingsPath != "" && (len(targets) == 0 || targets[0] != settingsPath) {
		targets = append(targets, settingsPath)
	}
	for _, targetPath := range targets {
		content, err := os.ReadFile(targetPath)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			continue
		}
		if _, err := parseOwnershipSettings(string(content)); err != nil {
			continue
		}
		updated := string(content)
		if receipt != nil && targetPath == receipt.SettingsPath {
			if _, err := parseOwnershipSettings(receipt.OriginalContent); err == nil {
				updated = restoreManagedJetskiEndpoint(updated, receipt)
			}
		}
		if proxyPort > 0 {
			endpoint, ok := extractJetskiEndpoint(updated)
			isGateway := endpoint == fmt.Sprintf("http://127.0.0.1:%d", proxyPort) ||
				(receipt != nil && (endpoint == receipt.ManagedEndpoint ||
					(receipt.PreviousManagedEndpoint != "" && endpoint == receipt.PreviousManagedEndpoint)))
			if ok && isGateway {
				if next, editErr := editOwnershipSetting(updated, IdeSettingKey, nil); editErr == nil {
					updated = next
				}
			}
		}
		if updated != string(content) {
			if _, err := parseOwnershipSettings(updated); err == nil {
				_ = store.WriteFileAtomically(targetPath, []byte(updated), true)
			}
		}
	}
	return removeOwnershipReceipt(s.ideFile)
}

// --------------------------------------------------------------------------
// 全量原子回滚
// --------------------------------------------------------------------------

func (s *HostOwnershipStore) RollbackAll() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	envReceipt, envErr := s.readEnvUnlocked()
	if envErr == nil {
		envErr = s.restoreEnvironmentUnlocked(envReceipt)
	}
	// 与单宿主恢复共用定向逻辑；一个失败不掩盖其余恢复结果。
	_, launchErr := s.readLaunchUnlocked()
	if launchErr == nil {
		launchErr = removeOwnershipReceipt(s.launchFile)
	}
	return errors.Join(envErr, launchErr,
		s.disableExtensionUnlocked(""), s.disableIdeUnlocked("", 0), UninstallCliLauncher())
}

// --------------------------------------------------------------------------
// 底层系统工具与文件原子写入辅助
// --------------------------------------------------------------------------

func removeOwnershipReceipt(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func readOwnershipSettings(path string) (string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "{}", nil
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "{}", nil
	}
	return string(data), nil
}

type ownershipSetting struct {
	start, valueStart, end int
	value                  json.RawMessage
}

// sanitizeJSONCForOffsets 将 JSONC 中的注释（//、/* */）与尾随逗号替换成等长空格，
// 保持每个字段与原文本字节偏移 1:1 对应，从而在不破坏用户注释的前提下安全编辑。
func sanitizeJSONCForOffsets(raw []byte) []byte {
	out := make([]byte, len(raw))
	copy(out, raw)
	inString := false
	for i := 0; i < len(out); i++ {
		if inString {
			if out[i] == '\\' && i+1 < len(out) {
				i++
				continue
			}
			if out[i] == '"' {
				inString = false
			}
			continue
		}
		if out[i] == '"' {
			inString = true
			continue
		}
		if out[i] == '/' && i+1 < len(out) {
			if out[i+1] == '/' {
				for i < len(out) && out[i] != '\n' {
					if out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
			if out[i+1] == '*' {
				out[i] = ' '
				out[i+1] = ' '
				i += 2
				for i < len(out) {
					if out[i] == '*' && i+1 < len(out) && out[i+1] == '/' {
						out[i] = ' '
						out[i+1] = ' '
						i++
						break
					}
					if out[i] != '\n' && out[i] != '\r' {
						out[i] = ' '
					}
					i++
				}
				continue
			}
		}
	}
	// 消除尾随逗号（如 {"a": 1, } 或 [1, ]）
	inString = false
	for i := 0; i < len(out); i++ {
		if inString {
			if out[i] == '\\' && i+1 < len(out) {
				i++
				continue
			}
			if out[i] == '"' {
				inString = false
			}
			continue
		}
		if out[i] == '"' {
			inString = true
			continue
		}
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && (out[j] == ' ' || out[j] == '\t' || out[j] == '\r' || out[j] == '\n') {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
	return out
}

// 支持标准 JSON 与带注释/尾逗号的 JSONC 对象，不删除注释或重排用户配置。
func parseOwnershipSettings(content string) (map[string]ownershipSetting, error) {
	data := sanitizeJSONCForOffsets([]byte(content))
	if !json.Valid(data) {
		return nil, fmt.Errorf("配置不是有效的 JSON 对象，未覆盖文件")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("settings must be a JSON object")
	}
	fields := make(map[string]ownershipSetting)
	for decoder.More() {
		start := int(decoder.InputOffset())
		for start < len(data) && (strings.ContainsRune(" \t\r\n,", rune(data[start]))) {
			start++
		}
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("invalid settings key")
		}
		valueStart := int(decoder.InputOffset())
		for valueStart < len(data) && strings.ContainsRune(" \t\r\n:", rune(data[valueStart])) {
			valueStart++
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = ownershipSetting{start, valueStart, int(decoder.InputOffset()), value}
	}
	return fields, nil
}

// value == nil 删除字段，否则仅替换原值或在对象尾部插入，不重新序列化其他字段。
func editOwnershipSetting(content, key string, value json.RawMessage) (string, error) {
	fields, err := parseOwnershipSettings(content)
	if err != nil {
		return "", err
	}
	if value != nil && !json.Valid(sanitizeJSONCForOffsets(value)) {
		return "", fmt.Errorf("invalid original settings value for %q", key)
	}
	field, exists := fields[key]
	if exists {
		if value != nil {
			return content[:field.valueStart] + string(value) + content[field.end:], nil
		}
		start, end := field.start, field.end
		previousEnd, nextStart := 0, len(content)
		for _, other := range fields {
			if other.end < start && other.end > previousEnd {
				previousEnd = other.end
			}
			if other.start > end && other.start < nextStart {
				nextStart = other.start
			}
		}
		if previousEnd > 0 {
			start = previousEnd
		} else if nextStart < len(content) {
			end = nextStart
		}
		return content[:start] + content[end:], nil
	}
	if value == nil {
		return content, nil
	}
	sanitized := string(sanitizeJSONCForOffsets([]byte(content)))
	end := strings.LastIndex(sanitized, "}")
	if end < 0 {
		end = strings.LastIndex(content, "}")
	}
	separator := ""
	if len(fields) > 0 {
		prevIdx := end - 1
		for prevIdx >= 0 && strings.ContainsRune(" \t\r\n", rune(sanitized[prevIdx])) {
			prevIdx--
		}
		if prevIdx >= 0 && content[prevIdx] != ',' && content[prevIdx] != '{' {
			separator = ","
		}
	}
	encodedKey, _ := json.Marshal(key)
	return content[:end] + separator + "\n  " + string(encodedKey) + ": " + string(value) + "\n" + content[end:], nil
}

func (s *HostOwnershipStore) atomicWriteJSON(target string, v any) error {
	bytes, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(target, bytes, true)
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
		systemEnvReader = func(context.Context) (string, bool, error) {
			value := reader()
			return value, value != "", nil
		}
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

func readSystemEnvironmentState() (string, bool, error) {
	return readSystemEnvironmentStateContext(context.Background())
}

func readSystemEnvironmentStateContext(ctx context.Context) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	systemEnvMu.RLock()
	fn := systemEnvReader
	systemEnvMu.RUnlock()
	return fn(ctx)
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

// SetSystemEnvironmentHooksForTest 支持不存在、空值、读取失败的隔离测试。
func SetSystemEnvironmentHooksForTest(reader func() (string, bool, error), writer func(string) error, unsetter func() error) {
	SetSystemEnvHooksForTest(nil, writer, unsetter)
	if reader != nil {
		systemEnvMu.Lock()
		systemEnvReader = func(context.Context) (string, bool, error) { return reader() }
		systemEnvMu.Unlock()
	}
}

// extractJetskiEndpoint 只读取顶层端点，避免误命中嵌套对象或字符串内容。
func extractJetskiEndpoint(content string) (string, bool) {
	fields, err := parseOwnershipSettings(content)
	if err != nil {
		return "", false
	}
	field, ok := fields[IdeSettingKey]
	var endpoint *string
	if !ok || json.Unmarshal(field.value, &endpoint) != nil || endpoint == nil {
		return "", false
	}
	return *endpoint, true
}

// updateJetskiEndpoint 仅改端点，不重新序列化整个配置；调用方先验证 JSON。
func updateJetskiEndpoint(content string, endpoint string) string {
	value, _ := json.Marshal(endpoint)
	updated, err := editOwnershipSetting(content, IdeSettingKey, value)
	if err != nil {
		return content
	}
	return updated
}

// restoreManagedJetskiEndpoint 把收据对应的托管端点回滚到接管前的值。
// 若端点已被外部改掉则保持文件原样；若除托管端点外没有其他改动，直接恢复原始内容，
// 避免重新序列化带来的格式漂移（对齐 CMP `restoreManagedIdeEndpoint`）。
func restoreManagedJetskiEndpoint(content string, receipt *model.IdeReceipt) string {
	if receipt == nil {
		return content
	}
	current, ok := extractJetskiEndpoint(content)
	if !ok || (current != receipt.ManagedEndpoint && (receipt.PreviousManagedEndpoint == "" || current != receipt.PreviousManagedEndpoint)) {
		return content
	}
	if content == updateJetskiEndpoint(receipt.OriginalContent, current) {
		return receipt.OriginalContent
	}
	fields, err := parseOwnershipSettings(receipt.OriginalContent)
	if err != nil {
		return content
	}
	// RawMessage 保留原 null/空串/缺失区别，且不会对引号做字符串拼接。
	updated, err := editOwnershipSetting(content, IdeSettingKey, fields[IdeSettingKey].value)
	if err != nil {
		return content
	}
	return updated
}
