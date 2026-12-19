package ownership

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const (
	ReceiptSchemaVersion = 1
	EnvironmentKey       = model.CloudCodeURLEnv
	IdeSettingKey        = "jetski.cloudCodeUrl"
	ExtensionStudioKey   = "antigravity.studioProxyUrl"
)

// HostOwnershipStore 宿主接管收据与事务性回滚中心
type HostOwnershipStore struct {
	readEnv    func(context.Context) (string, bool, error)
	writeEnv   func(string) error
	unsetEnv   func() error
	mu         sync.Mutex
	baseDir    string
	launchFile string
	envFile    string
	ideFile    string
	extFile    string
}

// NewHostOwnershipStore 创建宿主接管收据仓储。
//
// 沿用旧收据路径，以便迁移已有 owner 并恢复宿主配置；单向迁移不支持新旧程序并行写入。
func NewHostOwnershipStore(appDataDir string) *HostOwnershipStore {
	return &HostOwnershipStore{
		readEnv:    readSystemEnvironmentUrlDefault,
		writeEnv:   writeSystemEnvironmentUrlDefault,
		unsetEnv:   unsetSystemEnvironmentUrlDefault,
		baseDir:    appDataDir,
		launchFile: filepath.Join(appDataDir, "host-launch-ownership.json"),
		envFile:    filepath.Join(appDataDir, "environment-ownership.json"),
		ideFile:    filepath.Join(appDataDir, "ide-settings-ownership.json"),
		extFile:    filepath.Join(appDataDir, "extension-settings-ownership.json"),
	}
}

// LaunchFile 返回宿主启动收据文件路径。
func (s *HostOwnershipStore) LaunchFile() string {
	return s.launchFile
}

// IdeFile 返回 IDE 配置收据文件路径。
func (s *HostOwnershipStore) IdeFile() string {
	return s.ideFile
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
	return readJSONReceipt(s.envFile, func(receipt *model.EnvironmentReceipt) error {
		if receipt.SchemaVersion != ReceiptSchemaVersion || receipt.ManagedEndpoint == "" {
			return fmt.Errorf("invalid environment ownership receipt")
		}
		return nil
	})
}

func (s *HostOwnershipStore) EnableEnvironment(owner model.HostType, proxyPort int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := model.LoopbackHTTPURL(proxyPort)
	if !model.ValidTCPPort(proxyPort) || !validEnvironmentOwner(owner) {
		return fmt.Errorf("invalid environment owner or proxy port")
	}
	prev, _ := s.readEnvUnlocked()
	current, exists, err := s.ReadExternalSystemUrlChecked()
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
	if err := writeJSONReceipt(s.envFile, receipt); err != nil {
		return err
	}

	if err := s.writeEnv(endpoint); err != nil {
		// 系统调用可能在写入后报错或超时，保留写前收据供重试恢复。
		return fmt.Errorf("设置系统环境变量 %s 失败（已保留恢复收据）: %w", EnvironmentKey, err)
	}
	if receipt.PreviousManagedEndpoint != "" {
		receipt.PreviousManagedEndpoint = ""
		return writeJSONReceipt(s.envFile, receipt)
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
		return writeJSONReceipt(s.envFile, prev)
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
	current, exists, err := s.ReadExternalSystemUrlChecked()
	if err != nil {
		return err
	}
	if exists && (current == receipt.ManagedEndpoint || (receipt.PreviousManagedEndpoint != "" && current == receipt.PreviousManagedEndpoint)) {
		if receipt.OriginalEndpoint != nil {
			err = s.writeEnv(*receipt.OriginalEndpoint)
		} else {
			err = s.unsetEnv()
		}
		if err != nil {
			return fmt.Errorf("恢复 %s 失败（已保留收据）: %w", EnvironmentKey, err)
		}
	}
	return removeOwnershipReceipt(s.envFile)
}

// SetEnvironment 在启动监视器前注入本实例使用的环境变量读写实现。
func (s *HostOwnershipStore) SetEnvironment(read func() (string, bool, error), write func(string) error, unset func() error) {
	if read != nil {
		s.readEnv = func(context.Context) (string, bool, error) { return read() }
	}
	if write != nil {
		s.writeEnv = write
	}
	if unset != nil {
		s.unsetEnv = unset
	}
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
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	return s.readEnv(ctx)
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
	return readJSONReceipt[model.LaunchReceipt](s.launchFile, nil)
}

type receipt interface {
	model.EnvironmentReceipt | model.LaunchReceipt | model.ExtensionReceipt | model.IdeReceipt
}

func writeJSONReceipt[T receipt](target string, v *T) error {
	bytes, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return store.WriteFileAtomically(target, bytes, true)
}

// readJSONReceipt 读取收据文件。文件不存在时返回 nil，校验失败时保留调用方原来的错误文案。
func readJSONReceipt[T receipt](path string, valid func(*T) error) (*T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var receipt T
	if err := json.Unmarshal(data, &receipt); err != nil {
		return nil, err
	}
	if valid != nil {
		if err := valid(&receipt); err != nil {
			return nil, err
		}
	}
	return &receipt, nil
}

func (s *HostOwnershipStore) EnableLaunchIntegration(owner model.HostType, proxyPort int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	endpoint := model.LoopbackHTTPURL(proxyPort)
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

	return writeJSONReceipt(s.launchFile, receipt)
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

	return writeJSONReceipt(s.launchFile, receipt)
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
