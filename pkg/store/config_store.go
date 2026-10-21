package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const previousDefaultGoProxyPort = 8345

type ConfigStore struct {
	mu       sync.RWMutex
	paths    *AppDataPaths
	filePath string
	config   model.AppConfig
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
			cs.config = DefaultAppConfig()
			if err := cs.Save(cs.config); err != nil {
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
		ThemeMode:                      "system",
		ReduceMotion:                   false,
		ThemePalette:                   "purple",
		AutoCheckUpdate:                true,
		IncludePrerelease:              false,
		DeveloperMode:                  false,
		ActivityAutoScroll:             true,
		CollectNonChatLogs:             false,
		ActivityPersistenceEnabled:     true,
		ActivityRetentionDays:          7,
		QuotaAutoRefreshEnabled:        true,
		QuotaActiveIntervalSeconds:     60,
		QuotaBackgroundIntervalSeconds: 600,
		AITitleModel:                   "gemini-3.8-flash-high",
		HasCompletedOnboarding:         true,
		SessionAutoRefreshSeconds:      60,
		WindowState: model.WindowState{
			Width:       1280,
			Height:      820,
			IsMaximized: false,
		},
		DesktopNotificationsEnabled: true,
		SubagentModelPolicy: model.SubagentModelPolicy{
			Mode: model.SubagentModelModeOfficialDefault,
		},
	}
}

func (s *ConfigStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}
	var cfg model.AppConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("failed to parse config.v2.json: %w", err)
	}
	migratedPort := cfg.GoProxyPort == previousDefaultGoProxyPort
	if migratedPort {
		cfg.GoProxyPort = model.DefaultGoProxyPort
	}

	s.mu.Lock()
	s.config = cfg
	s.mu.Unlock()
	if migratedPort {
		return s.Save(cfg)
	}
	return nil
}

// Load Clean Architecture 上下文接口
func (s *ConfigStore) Load(ctx context.Context) (*model.AppConfig, error) {
	if err := s.load(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.config
	return &cfg, nil
}

// Get 获取当前内存配置副本
func (s *ConfigStore) Get() model.AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

// SaveConfig Clean Architecture 上下文保存
func (s *ConfigStore) SaveConfig(ctx context.Context, config *model.AppConfig) error {
	if config == nil {
		return fmt.Errorf("cannot save nil config")
	}
	return s.Save(*config)
}

// Save 原子落盘配置
func (s *ConfigStore) Save(cfg model.AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(cfg, "", "    ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := WriteFileAtomically(s.filePath, data, true); err != nil {
		return fmt.Errorf("failed to atomically write config: %w", err)
	}

	s.config = cfg
	return nil
}
