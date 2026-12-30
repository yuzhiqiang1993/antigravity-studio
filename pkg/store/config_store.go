package store

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const previousDefaultGoProxyPort = 8345

type ConfigStore struct {
	mu          sync.RWMutex
	paths       *AppDataPaths
	filePath    string
	config      model.AppConfig
	snapshot    atomic.Pointer[model.AppConfig]
	relayConfig atomic.Pointer[model.AccountPoolRelayConfig]
}

// NewConfigStore 初始化全局配置存储，支持可选自定义路径解析器
func NewConfigStore(paths ...*AppDataPaths) (*ConfigStore, error) {
	p := NewAppDataPaths()
	if len(paths) > 0 && paths[0] != nil {
		p = paths[0]
	}

	appDir := p.RootDir()
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create app data dir: %w", err)
	}

	configPath := p.ConfigFile()
	cs := &ConfigStore{
		paths:    p,
		filePath: configPath,
	}

	if err := cs.load(); err != nil {
		// 如果文件不存在，初始化默认配置并原子落盘
		if os.IsNotExist(err) {
			if err := cs.Save(DefaultAppConfig()); err != nil {
				return nil, fmt.Errorf("failed to save default config: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to load config.v2.json: %w", err)
		}
	}

	return cs, nil
}

// DefaultAppConfig 生成标准的默认系统偏好配置
func DefaultAppConfig() model.AppConfig {
	return model.AppConfig{
		SchemaVersion: 2,
		ProxyPort:     model.DefaultGoProxyPort,
		GoProxyPort:   model.DefaultGoProxyPort,
		OutboundProxy: model.OutboundProxyConfig{
			Mode:             model.OutboundProxyModeAuto,
			Protocol:         model.OutboundProxyProtocolHTTP,
			Host:             model.LoopbackIPv4,
			Port:             model.DefaultOutboundProxyPort,
			FallbackToDirect: true,
		},
		Providers:                       []model.Provider{},
		CanonicalModels:                 []model.CanonicalModel{},
		ProviderModelBindings:           []model.ProviderModelBinding{},
		ModelRouteVariants:              []model.ModelRouteVariant{},
		CompressionPolicyAssignments:    []model.ModelCompressionPolicyAssignment{},
		DisabledOfficialCatalogModelIDs: []string{},
		OfficialCatalogHost:             model.OfficialCatalogHostAuto,
		CustomHostPaths:                 make(map[string]string),
		AccountPoolRelayConfig:          model.DefaultAccountPoolRelayConfig(),

		DefaultSwitchTarget:                 "all",
		Language:                            DetectDefaultStudioLanguage(),
		ThemeMode:                           "dark",
		ReduceMotion:                        false,
		ThemePalette:                        "purple",
		AutoCheckUpdate:                     true,
		DeveloperMode:                       false,
		ActivityAutoScroll:                  true,
		CollectNonChatLogs:                  false,
		ActivityPersistenceEnabled:          true,
		ActivityRetentionDays:               7,
		CommunityQuotaBenchmarkShareEnabled: new(true),
		QuotaAutoRefreshEnabled:             true,
		QuotaActiveIntervalSeconds:          model.DefaultQuotaActiveIntervalSeconds,
		QuotaBackgroundIntervalSeconds:      model.DefaultQuotaBackgroundIntervalSeconds,
		AITitleModel:                        "",
		HasCompletedOnboarding:              false,
		SessionAutoRefreshSeconds:           60,
		WindowState: model.WindowState{
			Width:       1280,
			Height:      820,
			IsMaximized: false,
		},
		DesktopNotificationsEnabled: true,
		LightweightMode:             false,
		TrayConfig: model.TrayTitleConfig{
			ShowOnlyIcon:       false,
			ShowActiveSessions: true,
			ShowAvgDuration:    false,
			ShowTPS:            false,
			ShowLatestModel:    false,
			Style:              model.TrayTitleStyleCompact,
		},
		SubagentModelPolicy: model.SubagentModelPolicy{
			Mode: model.SubagentModelModeOfficialDefault,
		},
		PolicyGuardianModelPolicy: model.PolicyGuardianModelPolicy{
			Mode: model.SubagentModelModeOfficialDefault,
		},
	}
}

func (s *ConfigStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	// 已有配置若缺少该历史字段，默认视为老用户已完成引导，不打扰升级用户；
	// 全新安装（文件不存在走 DefaultAppConfig）或显式写入 false 时才触发首次欢迎弹窗。
	cfg := model.AppConfig{HasCompletedOnboarding: true}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse config.v2.json: %w", err)
	}
	migrated := cfg.ConfigRevision <= 0 && len(cfg.ModelRouteVariants) > 0
	if strings.EqualFold(strings.TrimSpace(string(cfg.AccountPoolRelayConfig.Strategy)), "MODEL_DISPATCH") {
		cfg.AccountPoolRelayConfig.Strategy = legacyModelDispatchFallbackStrategy(data)
		migrated = true
	}
	relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	if err != nil {
		return fmt.Errorf("invalid account pool relay config: %w", err)
	}
	migrated = migrated || !reflect.DeepEqual(cfg.AccountPoolRelayConfig, relay)
	cfg.AccountPoolRelayConfig = relay
	// 旧默认端口早于 config_revision。已有版本号时，8345 是用户选择或顺延后的实际端口。
	if cfg.ConfigRevision <= 0 && cfg.GoProxyPort == previousDefaultGoProxyPort {
		cfg.GoProxyPort = model.DefaultGoProxyPort
		migrated = true
	}
	if cfg.QuotaBackgroundIntervalSeconds <= 0 {
		cfg.QuotaBackgroundIntervalSeconds = model.DefaultQuotaBackgroundIntervalSeconds
		migrated = true
	}
	normalizedTray := model.NormalizeTrayTitleConfig(cfg.TrayConfig)
	if !reflect.DeepEqual(cfg.TrayConfig, normalizedTray) {
		cfg.TrayConfig = normalizedTray
		migrated = true
	}
	slotsMigrated, err := model.MigrateCustomRuntimeModelIDs(&cfg)
	if err != nil {
		return err
	}
	migrated = migrated || slotsMigrated
	if model.MigrateLegacyXHighCatalogIDs(&cfg) {
		migrated = true
	}
	if model.MigrateZeroedCompressionPolicies(&cfg) {
		migrated = true
	}
	if strings.TrimSpace(cfg.Language) == "" {
		cfg.Language = DetectDefaultStudioLanguage()
		migrated = true
	} else if normalized := model.ResolveStudioDefaultLanguage(cfg.Language); normalized != cfg.Language {
		cfg.Language = normalized
		migrated = true
	}
	cfg.OfficialCatalogHost = model.NormalizeOfficialCatalogHostPreference(cfg.OfficialCatalogHost)
	if strings.TrimSpace(cfg.GraphicsRenderMode) != "" {
		mode, ok := model.NormalizeGraphicsRenderMode(cfg.GraphicsRenderMode)
		stored := mode
		if !ok || mode == model.GraphicsRenderModeAuto {
			stored = ""
		}
		if stored != cfg.GraphicsRenderMode {
			cfg.GraphicsRenderMode = stored
			migrated = true
		}
	}
	sanitizedExperiments := model.SanitizeHostExperimentsConfig(cfg.HostExperiments)
	if !reflect.DeepEqual(cfg.HostExperiments, sanitizedExperiments) {
		cfg.HostExperiments = sanitizedExperiments
		migrated = true
	}
	if migrated {
		return s.saveLocked(cfg, false)
	}

	s.publishLocked(cfg)
	return nil
}

// legacyModelDispatchFallbackStrategy 从旧版 MODEL_DISPATCH JSON 中提取仍有效的基础调度策略，
// 避免移除模型优先功能后把用户原设的 ROUND_ROBIN / STICKY_SESSION / RESET_FIRST 丢弃为默认值。
func legacyModelDispatchFallbackStrategy(raw []byte) model.AccountSelectionStrategy {
	var legacy struct {
		AccountPoolRelayConfig struct {
			Fallback string `json:"model_dispatch_fallback_strategy"`
		} `json:"account_pool_relay_config"`
	}
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return ""
	}
	switch candidate := model.AccountSelectionStrategy(strings.ToUpper(strings.TrimSpace(legacy.AccountPoolRelayConfig.Fallback))); candidate {
	case model.StrategyFailoverRelay, model.StrategyResetFirst, model.StrategyStickySession, model.StrategyRoundRobin:
		return candidate
	default:
		return ""
	}
}

// Load Clean Architecture 上下文接口
func (s *ConfigStore) Load(ctx context.Context) (*model.AppConfig, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	cfg := s.Get()
	return &cfg, nil
}

// Get 获取当前内存配置的独立副本（无锁读取 Copy-On-Write 快照并轻量克隆引用字段）。
func (s *ConfigStore) Get() model.AppConfig {
	snap := s.snapshot.Load()
	if snap != nil {
		return cloneAppConfigStruct(*snap)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneAppConfigStruct(s.config)
}

// GetRelayConfig 获取最近成功提交的调度配置独立副本，不等待配置落盘。
func (s *ConfigStore) GetRelayConfig() model.AccountPoolRelayConfig {
	relay := s.relayConfig.Load()
	if relay == nil {
		return model.AccountPoolRelayConfig{}
	}
	return cloneAccountPoolRelayConfig(*relay)
}

// GetComposerConfig 读取已提交的 HUD 值配置，不克隆无关的模型和路由配置。
func (s *ConfigStore) GetComposerConfig() model.ComposerHUDConfig {
	if snap := s.snapshot.Load(); snap != nil {
		return snap.ComposerHUD
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config.ComposerHUD
}

// GetOutboundProxy 读取已提交的全局出站代理配置（仅复制可选鉴权指针，避免每请求克隆整棵配置树）。
func (s *ConfigStore) GetOutboundProxy() model.OutboundProxyConfig {
	var out model.OutboundProxyConfig
	if snap := s.snapshot.Load(); snap != nil {
		out = snap.OutboundProxy
	} else {
		s.mu.RLock()
		out = s.config.OutboundProxy
		s.mu.RUnlock()
	}
	out.Auth = clonePtr(out.Auth)
	return out
}

// GetLightweightMode 读取已提交的轻量模式布尔开关，不触发配置深拷贝。
func (s *ConfigStore) GetLightweightMode() bool {
	if s == nil {
		return false
	}
	if snap := s.snapshot.Load(); snap != nil {
		return snap.LightweightMode
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config.LightweightMode
}

// ReadOnlySnapshot 返回最近已提交的不可变配置快照引用（零拷贝）。
// 仅供读取标量开关或只读遍历；调用方严禁修改返回结构体及其任何切片/映射字段。
func (s *ConfigStore) ReadOnlySnapshot() *model.AppConfig {
	if s == nil {
		return nil
	}
	if snap := s.snapshot.Load(); snap != nil {
		return snap
	}
	cp := s.Get()
	return &cp
}

func cloneAccountPoolRelayConfig(src model.AccountPoolRelayConfig) model.AccountPoolRelayConfig {
	dst := src
	dst.ExcludedAccountIDs = slices.Clone(src.ExcludedAccountIDs)
	return dst
}

// Save 原子落盘配置，并仅在持久化成功后发布独立副本。
func (s *ConfigStore) Save(cfg model.AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(cfg, true)
}

// Update 在独立草稿上执行修改，持久化成功后一次性发布。
func (s *ConfigStore) Update(mutator func(*model.AppConfig) error) error {
	if mutator == nil {
		return fmt.Errorf("config mutator cannot be nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	draft := cloneAppConfigStruct(s.config)
	if err := mutator(&draft); err != nil {
		return err
	}
	return s.saveLocked(draft, true)
}

// ReconcileCustomRuntimeModelIDs 持久化目录新观测到的冲突，仅在槽位发生变化时写盘。
func (s *ConfigStore) ReconcileCustomRuntimeModelIDs(officialIDs map[string]bool) (bool, error) {
	if len(officialIDs) == 0 {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	draft := s.config
	changed, err := model.MigrateCustomRuntimeModelIDs(&draft, officialIDs)
	if err != nil || !changed {
		return false, err
	}
	if err := s.saveLocked(draft, true); err != nil {
		return false, err
	}
	return true, nil
}

func (s *ConfigStore) saveLocked(cfg model.AppConfig, mergeExistingSlots bool) error {
	relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	if err != nil {
		return err
	}
	cfg.AccountPoolRelayConfig = relay
	experiments, err := model.NormalizeHostExperimentsConfig(cfg.HostExperiments)
	if err != nil {
		return err
	}
	cfg.HostExperiments = experiments
	slotsChanged := mergeExistingSlots && !maps.Equal(s.config.CustomRuntimeModelSlots, cfg.CustomRuntimeModelSlots)
	if slotsChanged {
		cfg.CustomRuntimeModelSlots = model.MergeProtectedCustomRuntimeSlots(s.config.CustomRuntimeModelSlots, &cfg)
	}
	if mergeExistingSlots && (slotsChanged || !reflect.DeepEqual(s.config.ModelRouteVariants, cfg.ModelRouteVariants) ||
		!reflect.DeepEqual(s.config.ProviderModelBindings, cfg.ProviderModelBindings) ||
		!reflect.DeepEqual(s.config.Providers, cfg.Providers)) {
		if _, err := model.MigrateCustomRuntimeModelIDs(&cfg); err != nil {
			return err
		}
		model.MigrateLegacyXHighCatalogIDs(&cfg)
	}
	if strings.TrimSpace(cfg.Language) == "" {
		cfg.Language = DetectDefaultStudioLanguage()
	} else {
		cfg.Language = model.ResolveStudioDefaultLanguage(cfg.Language)
	}
	if len(cfg.CustomRuntimeModelSlots) == 0 {
		cfg.CustomRuntimeModelSlots = nil
	}
	model.MigrateZeroedCompressionPolicies(&cfg)
	// 版本与数据一起原子落盘；失败写入不得推进内存中的版本。
	revision := cfg.ConfigRevision
	if mergeExistingSlots {
		revision = max(s.config.ConfigRevision, cfg.ConfigRevision)
	}
	if revision == 1<<63-1 {
		return fmt.Errorf("config revision exhausted")
	}
	cfg.ConfigRevision = revision + 1
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := WriteFileAtomically(s.filePath, data, true); err != nil {
		return fmt.Errorf("failed to atomically write config: %w", err)
	}

	s.publishLocked(cloneAppConfigStruct(cfg))
	return nil
}

func (s *ConfigStore) publishLocked(cfg model.AppConfig) {
	relay := cloneAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	snap := cloneAppConfigStruct(cfg)
	s.config = cfg
	s.snapshot.Store(&snap)
	s.relayConfig.Store(&relay)
}
