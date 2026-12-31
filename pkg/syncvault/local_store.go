package syncvault

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// DefaultSyncFolderName 所有存储介质统一使用的易读顶层备份目录名。
const DefaultSyncFolderName = "Antigravity-Studio-Backup"

// LocalSecrets 保存仅存于本机的敏感凭据（WebDAV 密码 / S3 SecretKey / Vault 口令）。
// 独立于 config.v2.json，绝不上传或写入离线备份。
type LocalSecrets struct {
	Secret     string `json:"secret,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

// LocalStore 管理本机同步目标配置、0600 静态加密凭据、同步水位线与写前回滚备份。
type LocalStore struct {
	mu               sync.Mutex
	configPath       string
	secretsPath      string
	statePath        string
	backupsDir       string
	scopeSeed        string
	legacyScopeSeeds []string
	writeAtomic      func(path string, data []byte, disallowSymlinks bool) error
}

// LocalStorePaths 指定本机同步文件落位路径（由 store.AppDataPaths 提供）。
type LocalStorePaths struct {
	RootDir     string
	ConfigPath  string
	SecretsPath string
	StatePath   string
	BackupsDir  string
}

// NewLocalStore 创建本机同步状态存储。
// 新版凭据封装种子只绑定稳定的 RootDir（不依赖 macOS Wi-Fi/DHCP 期间易漂移的 os.Hostname），
// 并保留旧版 RootDir|Hostname 种子做读取兼容，首次读取命中后自动静默迁移回稳定种子。
func NewLocalStore(paths LocalStorePaths, writeAtomic func(string, []byte, bool) error) *LocalStore {
	rootSeed := strings.TrimSpace(paths.RootDir)
	var legacy []string
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		legacy = append(legacy, rootSeed+"|"+strings.TrimSpace(host))
	}
	return &LocalStore{
		configPath:       paths.ConfigPath,
		secretsPath:      paths.SecretsPath,
		statePath:        paths.StatePath,
		backupsDir:       paths.BackupsDir,
		scopeSeed:        rootSeed,
		legacyScopeSeeds: legacy,
		writeAtomic:      writeAtomic,
	}
}

// LoadTargetConfig 读取本机非敏感同步目标配置；未配置时返回默认配置与 configured=false。
func (s *LocalStore) LoadTargetConfig() (model.SyncTargetConfig, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.configPath)
	if err != nil {
		if os.IsNotExist(err) {
			return defaultSyncTargetConfig(), false, nil
		}
		return defaultSyncTargetConfig(), false, fmt.Errorf("读取同步配置失败: %w", err)
	}
	var cfg model.SyncTargetConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return defaultSyncTargetConfig(), false, fmt.Errorf("解析同步配置失败: %w", err)
	}
	cfg = NormalizeTargetConfig(cfg)
	configured := isTargetConfigured(cfg)
	return cfg, configured, nil
}

// SaveTargetConfig 原子保存同步目标配置。
func (s *LocalStore) SaveTargetConfig(cfg model.SyncTargetConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalized := NormalizeTargetConfig(cfg)
	raw, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic(s.configPath, raw, true)
}

// LoadSecrets 读取并解封本机私有凭据文件；不存在时返回空结构体。
func (s *LocalStore) LoadSecrets() (LocalSecrets, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.secretsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return LocalSecrets{}, nil
		}
		return LocalSecrets{}, fmt.Errorf("读取本地同步凭据失败: %w", err)
	}
	plain, err := OpenLocalSecret(s.scopeSeed, raw)
	migratedFromLegacy := false
	if err != nil {
		for _, legacySeed := range s.legacyScopeSeeds {
			if legacySeed == "" || legacySeed == s.scopeSeed {
				continue
			}
			if decoded, decErr := OpenLocalSecret(legacySeed, raw); decErr == nil {
				plain = decoded
				err = nil
				migratedFromLegacy = true
				break
			}
		}
	}
	if err != nil {
		return LocalSecrets{}, fmt.Errorf("解封本地同步凭据失败，请重新配置存储密码: %w", err)
	}
	var sec LocalSecrets
	if err := json.Unmarshal(plain, &sec); err != nil {
		return LocalSecrets{}, fmt.Errorf("解析本地同步凭据失败: %w", err)
	}
	if migratedFromLegacy && s.writeAtomic != nil {
		if sealed, sealErr := SealLocalSecret(s.scopeSeed, plain); sealErr == nil {
			_ = s.writeAtomic(s.secretsPath, sealed, true)
		}
	}
	return sec, nil
}

// SaveSecrets 以 0600 权限及本机静态加密封装保存凭据文件。
func (s *LocalStore) SaveSecrets(sec LocalSecrets) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	plain, err := json.Marshal(sec)
	if err != nil {
		return err
	}
	sealed, err := SealLocalSecret(s.scopeSeed, plain)
	if err != nil {
		return err
	}
	return s.writeAtomic(s.secretsPath, sealed, true)
}

// LoadState 读取本机同步水位线与墓碑；首次使用时自动生成稳定 MachineID 并落盘。
func (s *LocalStore) LoadState() (LocalSyncState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadStateLocked()
}

func (s *LocalStore) loadStateLocked() (LocalSyncState, error) {
	raw, err := os.ReadFile(s.statePath)
	if err != nil && !os.IsNotExist(err) {
		return LocalSyncState{}, fmt.Errorf("读取同步状态失败: %w", err)
	}
	var st LocalSyncState
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &st); err != nil {
			return LocalSyncState{}, fmt.Errorf("解析同步状态失败: %w", err)
		}
	}
	changed := false
	if st.Version == 0 {
		st.Version = VaultFormatVersion
		changed = true
	}
	if strings.TrimSpace(st.MachineID) == "" {
		st.MachineID = newMachineID()
		changed = true
	}
	if strings.TrimSpace(st.MachineName) == "" {
		st.MachineName = defaultMachineName()
		changed = true
	}
	if st.Accounts == nil {
		st.Accounts = map[string]AccountSyncBaseline{}
	}
	if st.Tombstones == nil {
		st.Tombstones = map[string]TombstoneRecord{}
	}
	if changed {
		if err := s.saveStateLocked(st); err != nil {
			return LocalSyncState{}, fmt.Errorf("初始化本机同步状态失败: %w", err)
		}
	}
	return st, nil
}

// SaveState 原子保存本机同步水位线与墓碑。
func (s *LocalStore) SaveState(state LocalSyncState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveStateLocked(state)
}

func (s *LocalStore) saveStateLocked(state LocalSyncState) error {
	if state.Version == 0 {
		state.Version = VaultFormatVersion
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return s.writeAtomic(s.statePath, raw, true)
}

// SetPendingBrowserUnbinds 只更新本机待解绑记录，保留同步水位和并发写入的墓碑。
func (s *LocalStore) SetPendingBrowserUnbinds(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.loadStateLocked()
	if err != nil {
		return err
	}
	state.PendingBrowserUnbindIDs = ids
	return s.saveStateLocked(state)
}

// RecordAccountDeletion 在本机删除账号时记录墓碑时间戳，供后续多机同步防复活。
func (s *LocalStore) RecordAccountDeletion(emails ...string) error {
	if len(emails) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadStateLocked()
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	changed := false
	for _, rawEmail := range emails {
		email := strings.TrimSpace(rawEmail)
		if !model.IsValidAccountEmail(email) {
			continue
		}
		key := AccountKeyForEmail(email)
		st.Tombstones[key] = TombstoneRecord{
			AccountKey:  key,
			Email:       strings.ToLower(email),
			DeletedAt:   now,
			MachineName: st.MachineName,
		}
		delete(st.Accounts, key)
		changed = true
	}
	if !changed {
		return nil
	}
	return s.saveStateLocked(st)
}

// ClearAccountTombstone 当用户在本机重新登录或手动导入某邮箱时，清除本地删除墓碑。
func (s *LocalStore) ClearAccountTombstone(emails ...string) error {
	if len(emails) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.loadStateLocked()
	if err != nil {
		return err
	}
	changed := false
	for _, rawEmail := range emails {
		email := strings.TrimSpace(rawEmail)
		if email == "" {
			continue
		}
		key := AccountKeyForEmail(email)
		if _, ok := st.Tombstones[key]; ok {
			delete(st.Tombstones, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.saveStateLocked(st)
}

// CreatePreSyncBackup 在同步或恢复写入前复制本地账号、配置与密码本文件到独立回滚目录。
func (s *LocalStore) CreatePreSyncBackup(files ...string) (string, error) {
	if strings.TrimSpace(s.backupsDir) == "" {
		return "", nil
	}
	stamp := time.Now().Format("20060102-150405.000")
	dir := filepath.Join(s.backupsDir, stamp)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建写前备份目录失败: %w", err)
	}
	copied := 0
	for _, src := range files {
		if strings.TrimSpace(src) == "" {
			continue
		}
		raw, err := os.ReadFile(src)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", fmt.Errorf("读取备份源文件 %s 失败: %w", filepath.Base(src), err)
		}
		dst := filepath.Join(dir, filepath.Base(src))
		if err := s.writeAtomic(dst, raw, true); err != nil {
			return "", fmt.Errorf("写入备份文件 %s 失败: %w", filepath.Base(src), err)
		}
		copied++
	}
	if copied == 0 {
		_ = os.Remove(dir)
		return "", nil
	}
	return dir, nil
}

// NormalizeTargetConfig 归一化同步目标配置默认值。
func NormalizeTargetConfig(cfg model.SyncTargetConfig) model.SyncTargetConfig {
	cfg.Backend = strings.ToLower(strings.TrimSpace(cfg.Backend))
	cfg.Preset = strings.ToLower(strings.TrimSpace(cfg.Preset))
	cfg.DisplayName = strings.TrimSpace(cfg.DisplayName)
	cfg.LocalPath = strings.TrimSpace(cfg.LocalPath)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Repo = strings.TrimSpace(cfg.Repo)
	cfg.Branch = strings.TrimSpace(cfg.Branch)
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	cfg.Username = strings.TrimSpace(cfg.Username)
	if cfg.NetworkMode != model.SyncNetworkFollowStudio {
		cfg.NetworkMode = model.SyncNetworkDirect
	}
	if strings.EqualFold(strings.TrimSpace(cfg.EncryptionMode), model.SyncEncryptionNone) {
		cfg.EncryptionMode = model.SyncEncryptionNone
	} else {
		cfg.EncryptionMode = model.SyncEncryptionEncrypted
	}
	if cfg.Backend == "" {
		cfg.Backend = model.SyncBackendLocal
	}
	if cfg.Backend == model.SyncBackendGitHub {
		if owner, repo, ok := NormalizeGitHubRepo(cfg.Repo); ok {
			cfg.Repo = owner + "/" + repo
		}
	}
	if cfg.Backend == model.SyncBackendGitee {
		if owner, repo, ok := NormalizeGiteeRepo(cfg.Repo); ok {
			cfg.Repo = owner + "/" + repo
		}
	}
	if cfg.Backend == model.SyncBackendLocal && cfg.LocalPath != "" {
		cfg.LocalPath = EnsureLocalBackupDir(cfg.LocalPath)
	}
	if cfg.Backend == model.SyncBackendWebDAV && cfg.Endpoint != "" {
		cfg.Endpoint = EnsureWebDAVBackupURL(cfg.Endpoint)
	}
	if (cfg.Backend == model.SyncBackendS3 || cfg.Backend == model.SyncBackendGitHub || cfg.Backend == model.SyncBackendGitee) && cfg.Prefix == "" {
		cfg.Prefix = DefaultSyncFolderName
	}
	return cfg
}

// EnsureLocalBackupDir 保证本地同步路径统一收拢到 Antigravity-Studio-Backup 目录，避免文件散落在网盘根目录。
// 若路径末尾已是该目录名（忽略大小写）则保持不变，防止重复嵌套。
func EnsureLocalBackupDir(rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	// 保留 ~/ 或 ~\ 写法，仅去除末尾多余斜杠
	sep := string(filepath.Separator)
	cleaned := strings.TrimRight(trimmed, `/\`)
	if cleaned == "" {
		return sep + DefaultSyncFolderName
	}
	lastSlash := strings.LastIndexAny(cleaned, `/\`)
	base := cleaned
	if lastSlash >= 0 {
		base = cleaned[lastSlash+1:]
	}
	if strings.EqualFold(base, DefaultSyncFolderName) {
		return cleaned
	}
	if strings.HasPrefix(cleaned, "~/") || strings.HasPrefix(cleaned, `~\`) || cleaned == "~" {
		return strings.TrimRight(cleaned, `/\`) + "/" + DefaultSyncFolderName
	}
	return filepath.Join(cleaned, DefaultSyncFolderName)
}

// EnsureWebDAVBackupURL 保证 WebDAV 目标地址落到 Antigravity-Studio-Backup 子目录下（不重复嵌套）。
func EnsureWebDAVBackupURL(rawEndpoint string) string {
	trimmed := strings.TrimSpace(rawEndpoint)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return trimmed
	}
	cleanPath := strings.TrimRight(parsed.Path, "/")
	base := path.Base(cleanPath)
	if strings.EqualFold(base, DefaultSyncFolderName) {
		parsed.Path = cleanPath + "/"
		parsed.RawPath = ""
		return parsed.String()
	}
	if cleanPath == "" || cleanPath == "/" {
		parsed.Path = "/" + DefaultSyncFolderName + "/"
	} else {
		parsed.Path = cleanPath + "/" + DefaultSyncFolderName + "/"
	}
	parsed.RawPath = ""
	return parsed.String()
}

func defaultSyncTargetConfig() model.SyncTargetConfig {
	return model.SyncTargetConfig{
		Backend:        model.SyncBackendLocal,
		Preset:         "icloud",
		DisplayName:    "",
		Prefix:         DefaultSyncFolderName,
		PathStyle:      true,
		NetworkMode:    model.SyncNetworkDirect,
		EncryptionMode: model.SyncEncryptionEncrypted,
		Scope:          model.DefaultSyncScopeConfig(),
	}
}

func isTargetConfigured(cfg model.SyncTargetConfig) bool {
	switch cfg.Backend {
	case model.SyncBackendGitHub:
		_, _, ok := NormalizeGitHubRepo(cfg.Repo)
		return ok
	case model.SyncBackendGitee:
		_, _, ok := NormalizeGiteeRepo(cfg.Repo)
		return ok
	case model.SyncBackendLocal:
		return cfg.LocalPath != ""
	case model.SyncBackendWebDAV:
		return cfg.Endpoint != ""
	case model.SyncBackendS3:
		return cfg.Endpoint != "" && cfg.Bucket != "" && cfg.Username != ""
	default:
		return false
	}
}

func newMachineID() string {
	var b [8]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return fmt.Sprintf("m_%d", time.Now().UnixNano())
	}
	return "m_" + hex.EncodeToString(b[:])
}

func defaultMachineName() string {
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		return "Studio Device"
	}
	return strings.TrimSuffix(strings.TrimSpace(host), ".local")
}
