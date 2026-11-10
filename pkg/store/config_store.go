package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const previousDefaultGoProxyPort = 8345

type ConfigStore struct {
	mu          sync.RWMutex
	paths       *AppDataPaths
	filePath    string
	config      model.AppConfig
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
		ProxyPort:     8321,
		GoProxyPort:   model.DefaultGoProxyPort,
		OutboundProxy: model.OutboundProxyConfig{
			Mode:             model.OutboundProxyModeAuto,
			Protocol:         model.OutboundProxyProtocolHTTP,
			Host:             "127.0.0.1",
			Port:             7890,
			FallbackToDirect: true,
		},
		Providers:                       []model.Provider{},
		CanonicalModels:                 []model.CanonicalModel{},
		ProviderModelBindings:           []model.ProviderModelBinding{},
		ModelRouteVariants:              []model.ModelRouteVariant{},
		CompressionPolicyAssignments:    []model.ModelCompressionPolicyAssignment{},
		DisabledOfficialCatalogModelIDs: []string{},
		CustomHostPaths:                 make(map[string]string),
		AccountPoolRelayConfig: model.AccountPoolRelayConfig{
			Enabled:                  true,
			Strategy:                 model.StrategyFailoverRelay,
			ExcludedAccountIDs:       []string{},
			CandidateMinPercent:      5,
			RateLimitCooldownSeconds: 60,
		},
		DefaultSwitchTarget:            "all",
		Language:                       "zh-CN",
		ThemeMode:                      "dark",
		ReduceMotion:                   false,
		ThemePalette:                   "purple",
		AutoCheckUpdate:                true,
		DeveloperMode:                  false,
		ActivityAutoScroll:             true,
		CollectNonChatLogs:             false,
		ActivityPersistenceEnabled:     true,
		ActivityRetentionDays:          7,
		QuotaAutoRefreshEnabled:        true,
		QuotaActiveIntervalSeconds:     60,
		QuotaBackgroundIntervalSeconds: 1800,
		AITitleModel:                   "gemini-3.8-flash-high",
		HasCompletedOnboarding:         true,
		SessionAutoRefreshSeconds:      60,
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
	}
}

func (s *ConfigStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	var cfg model.AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse config.v2.json: %w", err)
	}
	relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	if err != nil {
		return fmt.Errorf("invalid account pool relay config: %w", err)
	}
	migrated := !reflect.DeepEqual(cfg.AccountPoolRelayConfig, relay)
	cfg.AccountPoolRelayConfig = relay
	if cfg.GoProxyPort == previousDefaultGoProxyPort {
		cfg.GoProxyPort = model.DefaultGoProxyPort
		migrated = true
	}
	if cfg.QuotaBackgroundIntervalSeconds <= 0 {
		cfg.QuotaBackgroundIntervalSeconds = 1800
		migrated = true
	}
	normalizedTray := model.NormalizeTrayTitleConfig(cfg.TrayConfig)
	if !reflect.DeepEqual(cfg.TrayConfig, normalizedTray) {
		cfg.TrayConfig = normalizedTray
		migrated = true
	}
	if model.MigrateCustomRuntimeModelIDs(&cfg) {
		migrated = true
	}
	if migrated {
		return s.saveLocked(cfg)
	}

	s.publishLocked(cfg)
	return nil
}

// Load Clean Architecture 上下文接口
func (s *ConfigStore) Load(ctx context.Context) (*model.AppConfig, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, err := cloneAppConfig(s.config)
	if err != nil {
		return nil, fmt.Errorf("failed to clone config: %w", err)
	}
	return &cfg, nil
}

// Get 获取当前内存配置的独立副本。
func (s *ConfigStore) Get() model.AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, err := cloneAppConfig(s.config)
	if err != nil {
		panic(fmt.Sprintf("invalid in-memory config: %v", err))
	}
	return cfg
}

// GetRelayConfig 获取最近成功提交的调度配置独立副本，不等待配置落盘。
func (s *ConfigStore) GetRelayConfig() model.AccountPoolRelayConfig {
	relay := s.relayConfig.Load()
	if relay == nil {
		return model.AccountPoolRelayConfig{}
	}
	cfg := *relay
	cfg.ExcludedAccountIDs = slices.Clone(cfg.ExcludedAccountIDs)
	return cfg
}

// SaveConfig Clean Architecture 上下文保存
func (s *ConfigStore) SaveConfig(ctx context.Context, config *model.AppConfig) error {
	if config == nil {
		return fmt.Errorf("cannot save nil config")
	}
	return s.Save(*config)
}

// Save 原子落盘配置，并仅在持久化成功后发布独立副本。
func (s *ConfigStore) Save(cfg model.AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked(cfg)
}

// Update 在独立草稿上执行修改，持久化成功后一次性发布。
func (s *ConfigStore) Update(mutator func(*model.AppConfig) error) error {
	if mutator == nil {
		return fmt.Errorf("config mutator cannot be nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	draft, err := cloneAppConfig(s.config)
	if err != nil {
		return fmt.Errorf("failed to clone config: %w", err)
	}
	if err := mutator(&draft); err != nil {
		return err
	}
	return s.saveLocked(draft)
}

func (s *ConfigStore) saveLocked(cfg model.AppConfig) error {
	relay, err := model.NormalizeAccountPoolRelayConfig(cfg.AccountPoolRelayConfig)
	if err != nil {
		return err
	}
	cfg.AccountPoolRelayConfig = relay
	// 版本与数据一起原子落盘；失败写入不得推进内存中的版本。
	revision := max(s.config.ConfigRevision, cfg.ConfigRevision)
	if revision == 1<<63-1 {
		return fmt.Errorf("config revision exhausted")
	}
	cfg.ConfigRevision = revision + 1
	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	var stored model.AppConfig
	if err := json.Unmarshal(data, &stored); err != nil {
		return fmt.Errorf("failed to clone config: %w", err)
	}
	if err := WriteFileAtomically(s.filePath, data, true); err != nil {
		return fmt.Errorf("failed to atomically write config: %w", err)
	}

	s.publishLocked(stored)
	return nil
}

func (s *ConfigStore) publishLocked(cfg model.AppConfig) {
	relay := cfg.AccountPoolRelayConfig
	relay.ExcludedAccountIDs = slices.Clone(relay.ExcludedAccountIDs)
	s.config = cfg
	s.relayConfig.Store(&relay)
}

func cloneAppConfig(cfg model.AppConfig) (model.AppConfig, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return model.AppConfig{}, err
	}
	var clone model.AppConfig
	if err := json.Unmarshal(data, &clone); err != nil {
		return model.AppConfig{}, err
	}
	return clone, nil
}
