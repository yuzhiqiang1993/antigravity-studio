package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func strPtr(v string) *string     { return &v }
func intPtr(v int) *int           { return &v }
func int64Ptr(v int64) *int64     { return &v }
func floatPtr(v float64) *float64 { return &v }
func boolPtr(v bool) *bool        { return &v }

var demoEnglish bool

func useDemoLang(lang string) {
	demoEnglish = strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "en")
}

func L(zh, en string) string {
	if demoEnglish {
		return en
	}
	return zh
}

func applyDemoConfig(c *model.AppConfig, lang string, hostPaths map[string]string, browserCfg model.ExternalBrowserConfig) {
	c.HasCompletedOnboarding = true
	c.AutoCheckUpdate = false
	c.AutoDownloadUpdate = boolPtr(false)
	c.Language = lang
	c.ThemeMode = "light"
	c.ThemePalette = "sky"
	c.ReduceMotion = true
	c.CustomHostPaths = hostPaths
	c.OfficialCatalogHost = model.HostTypeApp
	c.OfficialCatalogAccountID = "acc-ultra-1"
	c.DesktopNotificationsEnabled = true
	c.LightweightMode = false
	c.ActivityPersistenceEnabled = true
	c.ActivityRetentionDays = 30
	c.QuotaAutoRefreshEnabled = true
	c.QuotaActiveIntervalSeconds = 30
	c.QuotaBackgroundIntervalSeconds = 300
	c.GlobalShowWindowShortcut = "CommandOrControl+Shift+A"
	c.GlobalToggleTrayShortcut = "CommandOrControl+Shift+T"
	c.AITitleModel = "gemini-3.5-flash"

	c.OutboundProxy = model.OutboundProxyConfig{
		Mode:             model.OutboundProxyModeAuto,
		Protocol:         model.OutboundProxyProtocolHTTP,
		Host:             "127.0.0.1",
		Port:             7890,
		FallbackToDirect: true,
	}

	c.AccountPoolRelayConfig = model.AccountPoolRelayConfig{
		Enabled:                  true,
		Strategy:                 model.StrategyResetFirst,
		ExcludedAccountIDs:       []string{},
		CandidateMinPercent:      5,
		RateLimitCooldownSeconds: 45,
	}

	c.ComposerHUD = model.ComposerHUDConfig{
		AutoInject:       true,
		OptimizeStyle:    model.PromptOptimizeStyleConcise,
		OptimizeModel:    "gemini-3.5-flash",
		PredictionModel:  "gemini-3.5-flash",
		OptimizeShortcut: "Mod+Shift+O",
		PetSizeScale:     100,
		PetSpeedScale:    100,
	}

	c.SubagentModelPolicy = model.SubagentModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: strPtr("MODEL_GEMINI_3_5_FLASH"),
		RoleRules: []model.SubagentRoleRule{
			{ID: "rule-research", Match: "role:research", Label: L("代码调研", "Research"), Mode: model.SubagentModelModeCustom, ModelID: strPtr("deepseek-chat"), Enabled: true},
			{ID: "rule-coder", Match: "role:coder", Label: L("代码实现", "Implementation"), Mode: model.SubagentModelModeInherit, Enabled: true},
			{ID: "rule-auditor", Match: "role:auditor", Label: L("审校复核", "Review"), Mode: model.SubagentModelModeCustom, ModelID: strPtr("MODEL_CLAUDE_SONNET_5_5"), Enabled: true},
			{ID: "rule-browser", Match: "role:browser", Label: L("浏览器操作", "Browser"), Mode: model.SubagentModelModeCustom, ModelID: strPtr("MODEL_GEMINI_3_5_FLASH"), Enabled: true},
		},
	}
	c.PolicyGuardianModelPolicy = model.PolicyGuardianModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: strPtr("MODEL_GEMINI_3_5_FLASH"),
	}

	c.Providers, c.CanonicalModels, c.ProviderModelBindings = buildDemoProviders()
	c.ExternalBrowser = browserCfg
	c.PricingOverrides = map[string]model.ModelPricingOverride{
		"deepseek-chat": {
			Mode:      "custom",
			Input:     floatPtr(0.28),
			Output:    floatPtr(0.42),
			CacheRead: floatPtr(0.028),
		},
		"qwen3-coder:32b": {
			Mode: "free",
		},
	}
}

func buildDemoProviders() ([]model.Provider, []model.CanonicalModel, []model.ProviderModelBinding) {
	providers := []model.Provider{
		{
			ID:                  "prov-openai",
			Name:                "OpenAI Official",
			Protocol:            model.ProtocolOpenAIResponses,
			BaseURL:             "https://api.openai.com/v1",
			APIKey:              strPtr("sk-proj-demo-openai-key-9981"),
			ConnectTimeoutMs:    10000,
			RequestTimeoutMs:    120000,
			StreamIdleTimeoutMs: 60000,
			MaxRetries:          2,
			RetryDelayMs:        800,
			Enabled:             true,
		},
		{
			ID:                  "prov-deepseek",
			Name:                "DeepSeek",
			Protocol:            model.ProtocolOpenAIChatCompletions,
			BaseURL:             "https://api.deepseek.com/v1",
			APIKey:              strPtr("sk-demo-deepseek-key-4420"),
			ConnectTimeoutMs:    10000,
			RequestTimeoutMs:    120000,
			StreamIdleTimeoutMs: 60000,
			MaxRetries:          2,
			RetryDelayMs:        800,
			Enabled:             true,
		},
		{
			ID:                  "prov-anthropic",
			Name:                "Anthropic Direct",
			Protocol:            model.ProtocolAnthropicMessages,
			BaseURL:             "https://api.anthropic.com",
			APIKey:              strPtr("sk-ant-demo-key-7712"),
			ConnectTimeoutMs:    10000,
			RequestTimeoutMs:    120000,
			StreamIdleTimeoutMs: 60000,
			MaxRetries:          2,
			RetryDelayMs:        800,
			Enabled:             true,
		},
		{
			ID:                  "prov-ollama",
			Name:                "Ollama Local",
			Protocol:            model.ProtocolOpenAIChatCompletions,
			BaseURL:             "http://127.0.0.1:11434/v1",
			APIKey:              strPtr("ollama"),
			ConnectTimeoutMs:    5000,
			RequestTimeoutMs:    180000,
			StreamIdleTimeoutMs: 90000,
			MaxRetries:          1,
			RetryDelayMs:        500,
			Enabled:             true,
		},
	}

	canonicals := []model.CanonicalModel{
		{CanonicalModelID: "gpt-5.4", ProviderVendor: "openai", DisplayName: "GPT-5.4", PricingAliases: []string{"gpt-5.4"}},
		{CanonicalModelID: "deepseek-chat", ProviderVendor: "deepseek", DisplayName: "DeepSeek V3.2", PricingAliases: []string{"deepseek-chat"}},
		{CanonicalModelID: "deepseek-reasoner", ProviderVendor: "deepseek", DisplayName: "DeepSeek R1", PricingAliases: []string{"deepseek-reasoner"}},
		{CanonicalModelID: "claude-sonnet-4-6", ProviderVendor: "anthropic", DisplayName: "Claude Sonnet 4.6", PricingAliases: []string{"claude-sonnet-4-6"}},
		{CanonicalModelID: "qwen3-coder:32b", ProviderVendor: "ollama", DisplayName: "Qwen3 Coder 32B", PricingAliases: []string{"qwen3-coder"}},
	}

	bindings := []model.ProviderModelBinding{
		{
			BindingID: "bind-gpt-5-4", ProviderConfigID: "prov-openai", ProviderModelID: "gpt-5.4",
			CanonicalModelID: strPtr("gpt-5.4"), ProviderVendor: "openai", DisplayName: "GPT-5.4", Source: "byok",
			IdentityResolution: model.IdentityResolution{Status: "resolved", Source: "provider_catalog", Confidence: "exact"},
			Capabilities:       model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, InputModalities: []model.ModelModality{model.ModelModalityImage}, Tools: true, Reasoning: model.ReasoningCapability{Supported: boolPtr(true)}},
			TokenLimits:        model.ModelTokenLimits{ContextWindow: int64Ptr(400000), ContextWindowSource: model.TokenLimitSourceCatalog, InputTokenLimit: int64Ptr(272000), InputTokenLimitSource: model.TokenLimitSourceCatalog, OutputTokenLimit: int64Ptr(64000), OutputTokenLimitSource: model.TokenLimitSourceCatalog},
			ShowFast:           true, Enabled: true,
		},
		{
			BindingID: "bind-deepseek-v3", ProviderConfigID: "prov-deepseek", ProviderModelID: "deepseek-chat",
			CanonicalModelID: strPtr("deepseek-chat"), ProviderVendor: "deepseek", DisplayName: "DeepSeek V3.2", Source: "byok",
			IdentityResolution: model.IdentityResolution{Status: "resolved", Source: "provider_catalog", Confidence: "exact"},
			Capabilities:       model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Tools: true},
			TokenLimits:        model.ModelTokenLimits{ContextWindow: int64Ptr(128000), ContextWindowSource: model.TokenLimitSourceCatalog, InputTokenLimit: int64Ptr(128000), InputTokenLimitSource: model.TokenLimitSourceCatalog, OutputTokenLimit: int64Ptr(16384), OutputTokenLimitSource: model.TokenLimitSourceCatalog},
			Enabled:            true,
		},
		{
			BindingID: "bind-deepseek-r1", ProviderConfigID: "prov-deepseek", ProviderModelID: "deepseek-reasoner",
			CanonicalModelID: strPtr("deepseek-reasoner"), ProviderVendor: "deepseek", DisplayName: "DeepSeek R1", Source: "byok",
			IdentityResolution: model.IdentityResolution{Status: "resolved", Source: "provider_catalog", Confidence: "exact"},
			Capabilities:       model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Tools: true, Reasoning: model.ReasoningCapability{Supported: boolPtr(true)}},
			TokenLimits:        model.ModelTokenLimits{ContextWindow: int64Ptr(128000), ContextWindowSource: model.TokenLimitSourceCatalog, InputTokenLimit: int64Ptr(128000), InputTokenLimitSource: model.TokenLimitSourceCatalog, OutputTokenLimit: int64Ptr(32768), OutputTokenLimitSource: model.TokenLimitSourceCatalog},
			Enabled:            true,
		},
		{
			BindingID: "bind-claude-direct", ProviderConfigID: "prov-anthropic", ProviderModelID: "claude-sonnet-4-6",
			CanonicalModelID: strPtr("claude-sonnet-4-6"), ProviderVendor: "anthropic", DisplayName: "Claude Sonnet 4.6", Source: "byok",
			IdentityResolution: model.IdentityResolution{Status: "resolved", Source: "provider_catalog", Confidence: "exact"},
			Capabilities:       model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, InputModalities: []model.ModelModality{model.ModelModalityImage}, Tools: true, Reasoning: model.ReasoningCapability{Supported: boolPtr(true)}},
			TokenLimits:        model.ModelTokenLimits{ContextWindow: int64Ptr(200000), ContextWindowSource: model.TokenLimitSourceCatalog, InputTokenLimit: int64Ptr(200000), InputTokenLimitSource: model.TokenLimitSourceCatalog, OutputTokenLimit: int64Ptr(32768), OutputTokenLimitSource: model.TokenLimitSourceCatalog},
			Enabled:            true,
		},
		{
			BindingID: "bind-ollama-qwen", ProviderConfigID: "prov-ollama", ProviderModelID: "qwen3-coder:32b",
			CanonicalModelID: strPtr("qwen3-coder:32b"), ProviderVendor: "ollama", DisplayName: "Qwen3 Coder 32B", Source: "byok",
			IdentityResolution: model.IdentityResolution{Status: "resolved", Source: "user_configured", Confidence: "registered"},
			Capabilities:       model.ModelCapabilities{Roles: []model.ModelRole{model.ModelRoleAgent}, Tools: true},
			TokenLimits:        model.ModelTokenLimits{ContextWindow: int64Ptr(131072), ContextWindowSource: model.TokenLimitSourceConfigured, InputTokenLimit: int64Ptr(131072), InputTokenLimitSource: model.TokenLimitSourceConfigured, OutputTokenLimit: int64Ptr(16384), OutputTokenLimitSource: model.TokenLimitSourceConfigured},
			Enabled:            true,
		},
	}
	return providers, canonicals, bindings
}

func seedDemoAccounts(accStore *store.AccountStore) (string, error) {
	now := time.Now()
	nowMs := now.UnixMilli()
	expiry := now.Add(2 * time.Hour).Unix()

	type accSpec struct {
		id, email, name string
		tier            model.AccountTier
		ultraTier       model.UltraTier
		planName        string
		active, pinned  bool
		tags            []string
		note            string
		proxy           *model.AccountProxyConfig
		gem5h, gemWk    float64
		cla5h, claWk    float64
		reset5h, resetW time.Duration
		credits         *float64
	}

	specs := []accSpec{
		{
			id: "acc-ultra-1", email: "alex.chen@acme.dev", name: "Alex Chen",
			tier: model.TierUltra, ultraTier: model.UltraTier20x, planName: "Google AI Ultra",
			active: true, pinned: true, tags: []string{L("主力", "Primary"), L("美西", "US West")}, note: L("日常架构设计与重度编码主号", "Daily architecture and heavy coding"),
			proxy: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890},
			gem5h: 0.92, gemWk: 0.78, cla5h: 0.86, claWk: 0.72,
			reset5h: 2*time.Hour + 40*time.Minute, resetW: 4*24*time.Hour + 6*time.Hour,
			credits: floatPtr(25000),
		},
		{
			id: "acc-ultra-2", email: "maya.lin@acme.dev", name: "Maya Lin",
			tier: model.TierUltra, ultraTier: model.UltraTier5x, planName: "Google AI Ultra",
			pinned: true, tags: []string{L("主力", "Primary"), L("日本", "Japan")}, note: L("高并发长对话接力号", "Long chats and handoff"),
			proxy: &model.AccountProxyConfig{Enabled: true, Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 10808},
			gem5h: 0.98, gemWk: 0.84, cla5h: 0.94, claWk: 0.81,
			reset5h: 3*time.Hour + 15*time.Minute, resetW: 5*24*time.Hour + 12*time.Hour,
			credits: floatPtr(12500),
		},
		{
			id: "acc-pro-1", email: "noah.wu@acme.dev", name: "Noah Wu",
			tier: model.TierPro, planName: "Google AI Pro",
			tags: []string{L("工作", "Work"), L("新加坡", "Singapore")}, note: L("后端研发与文档编写", "Backend work and docs"),
			gem5h: 0.76, gemWk: 0.65, cla5h: 0.68, claWk: 0.54,
			reset5h: 1*time.Hour + 50*time.Minute, resetW: 2*24*time.Hour + 18*time.Hour,
		},
		{
			id: "acc-pro-2", email: "sara.park@acme.dev", name: "Sara Park",
			tier: model.TierPro, planName: "Google AI Pro",
			tags: []string{L("工作", "Work")}, note: L("代码审查与测试验证", "Review and test runs"),
			gem5h: 0.88, gemWk: 0.91, cla5h: 0.79, claWk: 0.85,
			reset5h: 4*time.Hour + 5*time.Minute, resetW: 6*24*time.Hour + 2*time.Hour,
		},
		{
			id: "acc-pro-3", email: "leo.zhao@acme.dev", name: "Leo Zhao",
			tier: model.TierPro, planName: "Google AI Pro",
			tags: []string{L("备用", "Standby")}, note: L("夜间批处理与应急备用", "Night jobs and standby"),
			gem5h: 0.42, gemWk: 0.36, cla5h: 0.18, claWk: 0.29,
			reset5h: 48 * time.Minute, resetW: 1*24*time.Hour + 9*time.Hour,
		},
		{
			id: "acc-free-1", email: "iris.he@acme.dev", name: "Iris He",
			tier: model.TierFree, planName: "Free",
			tags: []string{L("轻量", "Light")}, note: L("轻量提问与标题摘要", "Short questions and titles"),
			gem5h: 1.00, gemWk: 0.95, cla5h: 0.60, claWk: 0.50,
			reset5h: 4*time.Hour + 45*time.Minute, resetW: 5*24*time.Hour + 4*time.Hour,
		},
	}

	accounts := make([]model.AccountInfo, 0, len(specs))
	for i, sp := range specs {
		status := model.AccountStatusStandby
		if sp.active {
			status = model.AccountStatusActive
		}
		note := sp.note
		plan := sp.planName
		acc := model.AccountInfo{
			ID: sp.id,
			Profile: model.AccountProfile{
				Email:    sp.email,
				Name:     sp.name,
				Tier:     sp.tier,
				PlanName: &plan,
			},
			Tokens: model.OAuthTokens{
				AccessToken:     "ya29.demo-access-token-" + sp.id,
				RefreshToken:    "1//demo-refresh-token-" + sp.id,
				ExpiryTimestamp: expiry,
				TokenType:       "Bearer",
				AICodeScope:     model.AICodeScopeGranted,
			},
			IsActive:            sp.active,
			IsPinned:            sp.pinned,
			SortOrder:           i,
			Status:              status,
			AddedAt:             nowMs - int64(30-i*3)*86400_000,
			LastRefreshedAt:     nowMs - 45_000,
			CustomNote:          &note,
			Tags:                sp.tags,
			ProxyConfig:         sp.proxy,
			UltraTier:           sp.ultraTier,
			GeminiStatus:        model.ProviderStatusAvailable,
			ClaudeStatus:        model.ProviderStatusAvailable,
			CloudCodeProjectID:  "demo-project-" + sp.id,
			HasUsableCredential: true,
			HasRefreshToken:     true,
		}
		accounts = append(accounts, acc)
	}

	if err := accStore.SaveAccounts(accounts); err != nil {
		return "", err
	}
	if err := accStore.SetCustomTags([]string{L("主力", "Primary"), L("工作", "Work"), L("备用", "Standby"), L("美西", "US West"), L("日本", "Japan"), L("新加坡", "Singapore"), L("轻量", "Light")}); err != nil {
		return "", err
	}
	if err := accStore.SetActiveAccountID(specs[0].id); err != nil {
		return "", err
	}

	for _, sp := range specs {
		t5 := now.Add(sp.reset5h)
		tw := now.Add(sp.resetW)
		t5ISO, t5Sec := t5.UTC().Format(time.RFC3339), t5.Unix()
		twISO, twSec := tw.UTC().Format(time.RFC3339), tw.Unix()
		plan := sp.planName
		paidID := "free-tier"
		proChannel := model.ProChannelFree
		if sp.tier == model.TierPro {
			paidID = "g1-pro-tier"
			proChannel = model.ProChannelCommercialPaid
		} else if sp.tier == model.TierUltra {
			paidID = "g1-ultra-tier"
			proChannel = model.ProChannelCommercialPaid
		}

		gemFam := "gemini"
		claFam := "claude"
		snap := model.AccountQuotaSnapshot{
			AccountID:               sp.id,
			Email:                   sp.email,
			FetchedAt:               nowMs - 40_000,
			TierName:                &plan,
			Tier:                    sp.tier,
			IsPro:                   sp.tier != model.TierFree,
			PaidTierID:              paidID,
			PaidTierName:            sp.planName,
			ProChannelTier:          proChannel,
			HasAdvancedModelsCohort: sp.tier != model.TierFree,
			AICredits:               sp.credits,
			Models: []model.ModelQuotaInfo{
				{ID: "gemini-4-neon-high", DisplayName: "Gemini 4 Neon (High)", Family: &gemFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.gem5h, Percentage: int(sp.gem5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
				{ID: "gemini-4-carbon-high", DisplayName: "Gemini 4 Carbon (High)", Family: &gemFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.gem5h, Percentage: int(sp.gem5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
				{ID: "gemini-3.5-flash", DisplayName: "Gemini 3.5 Flash", Family: &gemFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.gem5h, Percentage: int(sp.gem5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
				{ID: "claude-opus-5-5-high", DisplayName: "Claude Opus 5.5 (High)", Family: &claFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.cla5h, Percentage: int(sp.cla5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
				{ID: "claude-sonnet-5-5", DisplayName: "Claude Sonnet 5.5", Family: &claFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.cla5h, Percentage: int(sp.cla5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
			},
			Groups: []model.QuotaGroup{
				{
					ID: "gemini", Family: "gemini", Label: "Gemini", DisplayName: "Gemini",
					Buckets: []model.ModelQuotaInfo{
						{ID: "gemini-5h", DisplayName: "Gemini 5h", Family: &gemFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.gem5h, Percentage: int(sp.gem5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
						{ID: "gemini-weekly", DisplayName: "Gemini Weekly", Family: &gemFam, Window: model.QuotaWindowWeekly, RemainingFraction: sp.gemWk, Percentage: int(sp.gemWk * 100), ResetTimeIso: &twISO, ResetTimeEpochSeconds: &twSec},
					},
				},
				{
					ID: "claude", Family: "claude", Label: "Claude", DisplayName: "Claude",
					Buckets: []model.ModelQuotaInfo{
						{ID: "claude-5h", DisplayName: "Claude 5h", Family: &claFam, Window: model.QuotaWindowFiveHour, RemainingFraction: sp.cla5h, Percentage: int(sp.cla5h * 100), ResetTimeIso: &t5ISO, ResetTimeEpochSeconds: &t5Sec},
						{ID: "claude-weekly", DisplayName: "Claude Weekly", Family: &claFam, Window: model.QuotaWindowWeekly, RemainingFraction: sp.claWk, Percentage: int(sp.claWk * 100), ResetTimeIso: &twISO, ResetTimeEpochSeconds: &twSec},
					},
				},
			},
		}
		if err := accStore.SaveQuotaSnapshot(sp.id, snap); err != nil {
			return "", err
		}
	}
	return specs[0].id, nil
}

func seedManagedBrowsers(rootDir string) (model.ExternalBrowserConfig, error) {
	profilesRoot := filepath.Join(rootDir, "browser-profiles")
	fakeChrome := filepath.Join(rootDir, "bin", "chrome")
	if err := os.MkdirAll(filepath.Dir(fakeChrome), 0755); err != nil {
		return model.ExternalBrowserConfig{}, err
	}
	if err := os.WriteFile(fakeChrome, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		return model.ExternalBrowserConfig{}, err
	}

	nowMs := time.Now().UnixMilli()
	profiles := []model.ManagedBrowserProfile{
		{
			ID: "prof-us-main", Name: L("美西主力环境", "US West primary"), BrowserID: "custom-chrome",
			ProxyMode:    model.BrowserProxyModeCustom,
			CustomProxy:  &model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolHTTP, Host: "127.0.0.1", Port: 7890},
			TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "America/Los_Angeles", Language: "en-US",
			FingerprintMode: model.BrowserFingerprintModeIsolated, FingerprintSeed: "us-west-main-01",
			Note:      L("绑定主力 Ultra 账号，固定美西出口与英语时区", "Bound to the primary Ultra account, US West exit, English locale"),
			CreatedAt: nowMs - 20*86400_000, UpdatedAt: nowMs - 3600_000,
		},
		{
			ID: "prof-jp-backup", Name: L("东京接力环境", "Tokyo handoff"), BrowserID: "custom-chrome",
			ProxyMode:    model.BrowserProxyModeCustom,
			CustomProxy:  &model.BrowserCustomProxy{Protocol: model.OutboundProxyProtocolSOCKS5, Host: "127.0.0.1", Port: 10808},
			TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "Asia/Tokyo", Language: "en-US",
			FingerprintMode: model.BrowserFingerprintModeIsolated, FingerprintSeed: "jp-tokyo-relay-02",
			Note:      L("独立指纹 + SOCKS5 节点，日常访问控制台与订阅管理", "Isolated fingerprint and a SOCKS5 proxy for the console and billing"),
			CreatedAt: nowMs - 14*86400_000, UpdatedAt: nowMs - 7200_000,
		},
		{
			ID: "prof-sg-work", Name: L("新加坡工作号", "Singapore work"), BrowserID: "custom-chrome",
			ProxyMode:    model.BrowserProxyModeGlobal,
			TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "Asia/Singapore", Language: "zh-CN",
			FingerprintMode: model.BrowserFingerprintModeIsolated, FingerprintSeed: "sg-work-03",
			Note:      L("复用 Studio 全局代理，用于日常研发文档与测试", "Uses the global Studio proxy for docs and tests"),
			CreatedAt: nowMs - 9*86400_000, UpdatedAt: nowMs - 14400_000,
		},
		{
			ID: "prof-eu-sandbox", Name: L("法兰克福测试环境", "Frankfurt sandbox"), BrowserID: "custom-chrome",
			ProxyMode:    model.BrowserProxyModeSystem,
			TimezoneMode: model.BrowserTimezoneModeCustom, Timezone: "Europe/Berlin", Language: "en-US",
			FingerprintMode: model.BrowserFingerprintModeIsolated, FingerprintSeed: "eu-de-sandbox-04",
			Note:      L("临时验证与多账号隔离登录测试", "Throwaway checks and isolated sign-in tests"),
			CreatedAt: nowMs - 3*86400_000, UpdatedAt: nowMs - 28800_000,
		},
	}

	for i := range profiles {
		dir := filepath.Join(profilesRoot, profiles[i].ID)
		if err := os.MkdirAll(filepath.Join(dir, "Default"), 0755); err != nil {
			return model.ExternalBrowserConfig{}, err
		}
		profiles[i].DirectoryPath = dir
		// 写入轻量占位文件，呈现自然的缓存目录大小。
		dummy := make([]byte, (48+i*27)*1024)
		_ = os.WriteFile(filepath.Join(dir, "Default", "Preferences"), []byte(`{"profile":{"name":"Profile"}}`), 0644)
		_ = os.WriteFile(filepath.Join(dir, "Default", "Cache.bin"), dummy, 0644)
	}

	return model.ExternalBrowserConfig{
		ProfilesRootDir: profilesRoot,
		LaunchURLs: []string{
			"https://myaccount.google.com/",
			"https://one.google.com/plans",
			"https://aistudio.google.com/",
		},
		DefaultTarget: &model.BrowserLaunchTarget{
			Mode:      model.BrowserTargetManagedProfile,
			ProfileID: "prof-us-main",
		},
		CustomBrowsers: []model.CustomBrowserEntry{
			{
				ID:             "custom-chrome",
				Name:           "Google Chrome",
				Engine:         model.BrowserEngineChromium,
				ExecutablePath: fakeChrome,
			},
		},
		ManagedProfiles: profiles,
		AccountBindings: map[string]model.BrowserLaunchTarget{
			"acc-ultra-1": {Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-us-main"},
			"acc-ultra-2": {Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-jp-backup"},
			"acc-pro-1":   {Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-sg-work"},
			"acc-pro-2":   {Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-eu-sandbox"},
		},
	}, nil
}

func seedPasswordBook(svc *service.StudioService) error {
	book := service.DesktopPasswordBook(svc)
	if err := book.OpenLocal(context.Background(), true); err != nil {
		return err
	}
	entries := []struct {
		entry service.PasswordEntry
		pass  string
		seed  string
	}{
		{
			entry: service.PasswordEntry{
				Email: "alex.chen@acme.dev", AccountID: "acc-ultra-1",
				Phone: "+1 (415) 555-0142", RecoveryEmail: "alex.recovery@acme.dev",
				Note:    L("美西主力 Ultra 账号，开启两步验证", "Primary Ultra account in US West, 2FA on"),
				Profile: model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-us-main"},
			},
			pass: "DemoPass!Ultra2026",
			seed: "JBSWY3DPEHPK3PXP",
		},
		{
			entry: service.PasswordEntry{
				Email: "maya.lin@acme.dev", AccountID: "acc-ultra-2",
				Phone: "+81 90-5550-0188", RecoveryEmail: "maya.recovery@acme.dev",
				Note:    L("东京节点接力号，绑定独立浏览器", "Tokyo handoff account with its own browser"),
				Profile: model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-jp-backup"},
			},
			pass: "DemoPass!Tokyo2026",
			seed: "GEZDGNBVGY3TQOJQ",
		},
		{
			entry: service.PasswordEntry{
				Email: "noah.wu@acme.dev", AccountID: "acc-pro-1",
				RecoveryEmail: "noah.backup@acme.dev",
				Note:          L("新加坡工作 Pro 账号", "Singapore work Pro account"),
				Profile:       model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-sg-work"},
			},
			pass: "DemoPass!WorkPro26",
			seed: "MFRGGZDFMZTWQ2LK",
		},
		{
			entry: service.PasswordEntry{
				Email: "sara.park@acme.dev", AccountID: "acc-pro-2",
				RecoveryEmail: "sara.backup@acme.dev",
				Note:          L("测试隔离账号，含 2FA 验证码", "Sandbox account with a 2FA code"),
				Profile:       model.BrowserLaunchTarget{Mode: model.BrowserTargetManagedProfile, ProfileID: "prof-eu-sandbox"},
			},
			pass: "DemoPass!Sandbox26",
			seed: "NBSWY3DPEB3W64TMMQ",
		},
	}
	for _, item := range entries {
		if _, err := book.Save(item.entry, item.pass, item.seed, false); err != nil {
			return err
		}
	}
	book.Lock()
	return nil
}

func seedDemoSessions(homeDir string) (string, error) {
	now := time.Now()
	type sessSpec struct {
		id, rootSub, title, workspace, hostClient, hostDetail string
		pinned                                                bool
		age                                                   time.Duration
		sizeKB                                                int
	}
	specs := []sessSpec{
		{
			id: "11111111-1111-4111-8111-111111111101", rootSub: "antigravity",
			title: L("重构原生界面悬停态与高对比度主题", "Fix hover contrast on the native theme"), workspace: "/Users/dev/workspace/antigravity-studio",
			hostClient: "app", hostDetail: "Antigravity App", pinned: true, age: 12 * time.Minute, sizeKB: 420,
		},
		{
			id: "11111111-1111-4111-8111-111111111102", rootSub: "antigravity",
			title: L("排查多账号 5h 配额切换与冷却重试", "Trace 5h quota switches and cooldowns"), workspace: "/Users/dev/workspace/antigravity-studio",
			hostClient: "app", hostDetail: "Antigravity App", pinned: true, age: 48 * time.Minute, sizeKB: 318,
		},
		{
			id: "11111111-1111-4111-8111-111111111103", rootSub: "antigravity",
			title: L("实现本地 Ollama 与 DeepSeek 流式适配", "Stream Ollama and DeepSeek through the client"), workspace: "/Users/dev/workspace/gateway-service",
			hostClient: "vscode", hostDetail: "Antigravity for VS Code", age: 2 * time.Hour, sizeKB: 256,
		},
		{
			id: "11111111-1111-4111-8111-111111111104", rootSub: "antigravity-ide",
			title: L("优化前端表格虚拟滚动与内存回收", "Cut memory use in the virtualized table"), workspace: "/Users/dev/workspace/console-web",
			hostClient: "ide", hostDetail: "Antigravity IDE", age: 5 * time.Hour, sizeKB: 194,
		},
		{
			id: "11111111-1111-4111-8111-111111111105", rootSub: "antigravity-cli",
			title: L("编写 CI 自动化打包与发布校验脚本", "Script CI packaging and release checks"), workspace: "/Users/dev/workspace/release-tools",
			hostClient: "cli", hostDetail: "Antigravity CLI", age: 19 * time.Hour, sizeKB: 128,
		},
		{
			id: "11111111-1111-4111-8111-111111111106", rootSub: "antigravity",
			title: L("设计独立浏览器指纹隔离与时区对齐", "Isolate browser fingerprints and time zones"), workspace: "/Users/dev/workspace/antigravity-studio",
			hostClient: "app", hostDetail: "Antigravity App", age: 30 * time.Hour, sizeKB: 284,
		},
	}

	for _, sp := range specs {
		rootDir := filepath.Join(homeDir, ".gemini", sp.rootSub)
		convDir := filepath.Join(rootDir, "conversations")
		brainDir := filepath.Join(rootDir, "brain", sp.id)
		logsDir := filepath.Join(brainDir, ".system_generated", "logs")
		if err := os.MkdirAll(convDir, 0755); err != nil {
			return "", err
		}
		if err := os.MkdirAll(logsDir, 0755); err != nil {
			return "", err
		}
		mtime := now.Add(-sp.age)
		pbPath := filepath.Join(convDir, sp.id+".pb")
		if err := os.WriteFile(pbPath, make([]byte, sp.sizeKB*1024), 0644); err != nil {
			return "", err
		}
		_ = os.Chtimes(pbPath, mtime, mtime)

		meta := map[string]json.RawMessage{}
		marshal := func(v string) json.RawMessage { b, _ := json.Marshal(v); return b }
		meta["customTitle"] = marshal(sp.title)
		meta["titleUpdatedAt"] = json.RawMessage(fmt.Sprintf("%d", mtime.UnixMilli()))
		meta["workspacePath"] = marshal(sp.workspace)
		meta["hostClient"] = marshal(sp.hostClient)
		meta["hostDetail"] = marshal(sp.hostDetail)
		if sp.pinned {
			meta["isPinned"] = json.RawMessage("true")
		}
		metaBytes, _ := json.MarshalIndent(meta, "", "  ")
		metaPath := filepath.Join(brainDir, session.CustomMetaName)
		if err := os.WriteFile(metaPath, metaBytes, 0644); err != nil {
			return "", err
		}

		// 写入真实 Antigravity 转录格式（USER_INPUT / PLANNER_RESPONSE），供 AI 生成标题直接读取。
		userReq := fmt.Sprintf("<USER_REQUEST>\n%s\n</USER_REQUEST>", L(sp.title+"，请检查并给出最稳妥的修改方案。", "Look at this and give me the safest fix: "+sp.title))
		transcript := fmt.Sprintf(
			"{\"step_index\":0,\"type\":\"USER_INPUT\",\"content\":%q}\n{\"step_index\":1,\"type\":\"PLANNER_RESPONSE\",\"content\":%q}\n{\"step_index\":2,\"type\":\"USER_INPUT\",\"content\":%q}\n{\"step_index\":3,\"type\":\"PLANNER_RESPONSE\",\"content\":%q}\n",
			userReq,
			L("已完成排查并更新相关模块，回归测试与对比度检查全部通过。", "Checked it, updated the module, and the regression and contrast checks passed."),
			L("<USER_REQUEST>\n再帮我核对一下边界条件和性能指标。\n</USER_REQUEST>", "<USER_REQUEST>\nAlso check the edge cases and the performance numbers.\n</USER_REQUEST>"),
			L("已复核全部边界场景并补齐验证，当前耗时和内存稳定。", "Rechecked the edge cases. Time and memory are steady."),
		)
		tPath := filepath.Join(logsDir, "transcript.jsonl")
		if err := os.WriteFile(tPath, []byte(transcript), 0644); err != nil {
			return "", err
		}
		_ = os.Chtimes(tPath, mtime, mtime)
	}
	return specs[0].id, nil
}

func seedDemoActivityLogs(actStore *store.ActivityStore, primarySessionID string) {
	now := time.Now()
	sessions := []struct {
		id, title, client string
	}{
		{primarySessionID, L("重构原生界面悬停态与高对比度主题", "Fix hover contrast on the native theme"), "Antigravity App"},
		{"11111111-1111-4111-8111-111111111102", L("排查多账号 5h 配额切换与冷却重试", "Trace 5h quota switches and cooldowns"), "Antigravity App"},
		{"11111111-1111-4111-8111-111111111103", L("实现本地 Ollama 与 DeepSeek 流式适配", "Stream Ollama and DeepSeek through the client"), "Antigravity for VS Code"},
		{"11111111-1111-4111-8111-111111111104", L("优化前端表格虚拟滚动与内存回收", "Cut memory use in the virtualized table"), "Antigravity IDE"},
		{"11111111-1111-4111-8111-111111111105", L("编写 CI 自动化打包与发布校验脚本", "Script CI packaging and release checks"), "Antigravity CLI"},
		{"11111111-1111-4111-8111-111111111106", L("设计独立浏览器指纹隔离与时区对齐", "Isolate browser fingerprints and time zones"), "Antigravity App"},
	}

	type modelRow struct {
		modelID, provider, accID, accEmail string
		official                           bool
		inTok, outTok, cacheRead, reason   int
		ttftMs, durMs                      int64
		tps                                float64
		strategy                           string
		isSubagent                         bool
		statusCode                         int
	}

	templates := []modelRow{
		{"gemini-4-neon-high", "Google Official", "acc-ultra-1", "alex.chen@acme.dev", true, 42800, 1840, 34200, 620, 920, 14200, 138.4, model.StrategyResetFirst, false, 200},
		{"claude-opus-5-5-high", "Google Official", "acc-ultra-2", "maya.lin@acme.dev", true, 38600, 2190, 29400, 740, 1180, 18900, 119.2, model.StrategyResetFirst, false, 200},
		{"gpt-5.4", "OpenAI Official", "", "", false, 26400, 1520, 18200, 410, 760, 11400, 144.8, "BYOK", false, 200},
		{"deepseek-chat", "DeepSeek", "", "", false, 19500, 1280, 14800, 0, 540, 8600, 152.6, "BYOK", true, 200},
		{"claude-sonnet-5-5", "Google Official", "acc-pro-1", "noah.wu@acme.dev", true, 31200, 1650, 22600, 320, 890, 13100, 129.5, model.StrategyResetFirst, false, 200},
		{"gemini-3.5-flash", "Google Official", "acc-pro-2", "sara.park@acme.dev", true, 16200, 780, 11400, 140, 380, 4200, 198.0, model.StrategyResetFirst, true, 200},
		{"qwen3-coder:32b", "Ollama Local", "", "", false, 14800, 960, 9600, 0, 410, 9800, 96.4, "BYOK", false, 200},
		{"claude-sonnet-4-6", "Anthropic Direct", "", "", false, 28900, 1740, 21100, 380, 820, 12600, 136.2, "BYOK", false, 200},
		{"gemini-4-carbon-high", "Google Official", "acc-ultra-1", "alex.chen@acme.dev", true, 35400, 1460, 27800, 510, 740, 10800, 146.5, model.StrategyResetFirst, false, 200},
		{"claude-opus-5-5-high", "Google Official", "acc-pro-3", "leo.zhao@acme.dev", true, 21000, 0, 0, 0, 450, 1120, 0, model.StrategyResetFirst, false, 429},
	}

	reqText := L("请检查原生主题切换时按钮悬停文字对比度，并给出统一修复方案。", "Check hover-state text contrast when the native theme switches, and give me one fix for every button.")
	respText := L("已扫描全部 14 处按钮样式定义，发现 3 处 Primary 填充按钮在 hover 态丢失了前景高对比色，建议统一收口到 kit.PrimaryStyle。", "Scanned 14 button styles. Three filled primary buttons lose their high-contrast foreground on hover. Route them through kit.PrimaryStyle.")
	reqBody := fmt.Sprintf(`{"model":"gemini-4-neon-high","contents":[{"role":"user","parts":[{"text":%q}]}],"generationConfig":{"temperature":0.2,"maxOutputTokens":8192}}`, reqText)
	respBody := fmt.Sprintf(`{"candidates":[{"content":{"role":"model","parts":[{"text":%q}]}}],"usageMetadata":{"promptTokenCount":42800,"candidatesTokenCount":1840,"cachedContentTokenCount":34200}}`, respText)
	reqHdr := `{"Content-Type":"application/json","X-Client-Source":"Antigravity App","X-Session-Id":"11111111-1111-4111-8111-111111111101"}`
	respHdr := `{"Content-Type":"text/event-stream","X-Studio-Route":"account-pool:reset-first"}`

	seq := 0
	// 生成过去 7 天共 42 条调用记录，当天 12 条，保证图表曲线、统计汇总和列表分页都自然饱满。
	for day := 6; day >= 0; day-- {
		perDay := 5
		if day == 0 {
			perDay = 12
		}
		for j := 0; j < perDay; j++ {
			seq++
			tpl := templates[(seq-1)%len(templates)]
			sess := sessions[(seq-1)%len(sessions)]
			if day == 0 && j == 0 {
				tpl = templates[0]
				sess = sessions[0]
			}
			ts := now.Add(-time.Duration(day)*24*time.Hour - time.Duration(j*22+3)*time.Minute)
			total := tpl.inTok + tpl.outTok + tpl.reason
			genDur := max(int64(800), tpl.durMs-tpl.ttftMs)
			tpot := float64(genDur) / float64(max(1, tpl.outTok))
			id := fmt.Sprintf("log-demo-%03d", seq)
			hostEmail := "alex.chen@acme.dev"
			relayed := tpl.official && tpl.accEmail != "" && tpl.accEmail != hostEmail
			retryCnt := 0
			var errMsg, errSrc *string
			if tpl.statusCode == 429 {
				retryCnt = 1
				errMsg = strPtr("RESOURCE_EXHAUSTED: 5h window rate limited, automatically switched to standby Ultra account")
				errSrc = strPtr(model.ErrorSourceUpstreamResponse)
			}
			var tpsPtr, tpotPtr *float64
			if tpl.tps > 0 {
				tpsPtr = floatPtr(tpl.tps)
				tpotPtr = floatPtr(tpot)
			}
			logEntry := &model.ActivityLog{
				ID:                      id,
				Timestamp:               ts.UnixMilli(),
				Method:                  "POST",
				Path:                    "/v1internal:streamGenerateContent?alt=sse",
				StatusCode:              tpl.statusCode,
				DurationMs:              tpl.durMs,
				FirstTokenMs:            int64Ptr(tpl.ttftMs),
				FirstTextMs:             int64Ptr(tpl.ttftMs + 160),
				LastTokenMs:             int64Ptr(tpl.durMs),
				GenerationDurationMs:    int64Ptr(genDur),
				TokensPerSecond:         tpsPtr,
				TimePerOutputTokenMs:    tpotPtr,
				PerformanceOutputTokens: intPtr(tpl.outTok),
				SpeedMetricsVersion:     intPtr(model.SpeedMetricsVersionGeneration),
				InputTokens:             intPtr(tpl.inTok),
				OutputTokens:            intPtr(tpl.outTok),
				CacheReadTokens:         intPtr(tpl.cacheRead),
				ReasoningTokens:         intPtr(tpl.reason),
				TotalTokens:             intPtr(total),
				ModelID:                 strPtr(tpl.modelID),
				ProviderName:            strPtr(tpl.provider),
				ClientSource:            strPtr(sess.client),
				IsOfficialPassthrough:   tpl.official,
				RetryCount:              retryCnt,
				SessionID:               strPtr(sess.id),
				SessionTitle:            strPtr(sess.title),
				HostAccountEmail:        strPtr(hostEmail),
				IsRelayed:               relayed,
				ErrorMessage:            errMsg,
				ErrorSource:             errSrc,
				HasPayload:              day == 0 && j < 4,
				RoutingStrategy:         strPtr(tpl.strategy),
				IsSubagent:              tpl.isSubagent,
			}
			if tpl.accID != "" {
				logEntry.RoutedAccountID = strPtr(tpl.accID)
				logEntry.RoutedAccountEmail = strPtr(tpl.accEmail)
			}
			var payload *model.ActivityPayload
			if logEntry.HasPayload {
				payload = &model.ActivityPayload{
					LogID:               id,
					RequestHeadersJSON:  strPtr(reqHdr),
					RequestBody:         strPtr(reqBody),
					ResponseHeadersJSON: strPtr(respHdr),
					ResponseBody:        strPtr(respBody),
				}
			}
			actStore.Enqueue(logEntry, payload)
		}
	}
}

func seedNodeCheckSnapshot(paths *store.AppDataPaths) error {
	snap := model.NodeCheckSnapshot{
		RunID:     1,
		Revision:  12,
		Stage:     "completed",
		Total:     64,
		Completed: 64,
		Skipped:   6,
		Notices:   3,
		Qualified: 8,
		CheckedAt: time.Now().Add(-18 * time.Minute).UnixMilli(),
		Results: []model.NodeCheckResult{
			{Provider: "CloudLink", Name: L("美国硅谷 01 · IPLC", "Silicon Valley 01 · IPLC"), Protocol: "ss", Compatibility: true, Region: "US", ExitGroup: "E01", Status: "passed", Rank: 1, LatencyMS: 214, Success: 4, WorstMS: 368, MeanMS: 242, BytesPerSec: 680_000, Transfers: 4},
			{Provider: "CloudLink", Name: L("日本东京 03 · 专线", "Tokyo 03 · dedicated"), Protocol: "vless", Compatibility: true, Region: "JP", ExitGroup: "E04", Status: "passed", Rank: 2, LatencyMS: 276, Success: 4, WorstMS: 442, MeanMS: 308, BytesPerSec: 540_000, Transfers: 4},
			{Provider: "CloudLink", Name: L("新加坡 02 · 低延迟", "Singapore 02 · low latency"), Protocol: "trojan", Compatibility: true, Region: "SG", ExitGroup: "E07", Status: "passed", Rank: 3, LatencyMS: 318, Success: 4, WorstMS: 512, MeanMS: 356, BytesPerSec: 490_000, Transfers: 4},
			{Provider: "CloudLink", Name: L("美国圣何塞 05", "San Jose 05"), Protocol: "ss", Compatibility: true, Region: "US", ExitGroup: "E02", Status: "passed", Rank: 4, LatencyMS: 382, Success: 4, WorstMS: 590, MeanMS: 420, BytesPerSec: 420_000, Transfers: 4},
			{Provider: "CloudLink", Name: L("香港 01", "Hong Kong 01"), Protocol: "ss", Compatibility: false, Region: "HK", Status: "unsupported", LatencyMS: 45},
			{Provider: "CloudLink", Name: L("荷兰阿姆斯特丹 02", "Amsterdam 02"), Protocol: "vmess", Compatibility: false, Region: "NL", Status: "unreachable", LatencyMS: 1420},
		},
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	return writeJSONRaw(paths.NodeCheckSnapshotFile(), data)
}

func seedSyncVaultConfig(paths *store.AppDataPaths) error {
	cfg := model.SyncTargetConfig{
		Backend:        model.SyncBackendWebDAV,
		Preset:         "jianguoyun",
		DisplayName:    L("坚果云 · 个人同步库", "Nutstore · personal library"),
		Endpoint:       "https://dav.jianguoyun.com/dav/AntigravityStudio/",
		Username:       "alex.chen@acme.dev",
		NetworkMode:    model.SyncNetworkDirect,
		EncryptionMode: model.SyncEncryptionEncrypted,
		Scope: model.SyncScopeConfig{
			Accounts:                  true,
			BYOK:                      true,
			PasswordBook:              true,
			BrowserProfiles:           true,
			IncludeAccountCredentials: boolPtr(true),
			IncludeAccountProxy:       true,
			IncludeAccountBrowser:     true,
			IncludePasswordSecrets:    boolPtr(true),
		},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeJSONRaw(filepath.Join(paths.RootDir(), store.SyncVaultConfigFileName), data)
}

func demoActiveSessions(sessionID string) []model.ActiveSessionNodeState {
	nowMs := time.Now().UnixMilli()
	return []model.ActiveSessionNodeState{
		{
			SessionAttribution: model.SessionAttribution{
				RequestedModelID: "gemini-4-neon-high",
				RuntimeModelID:   "gemini-4-neon-high",
				RoutingStrategy:  model.StrategyResetFirst,
				HostAccountEmail: "alex.chen@acme.dev",
				ProviderName:     "Google Official",
			},
			SessionID:          sessionID,
			SessionTitle:       L("重构原生界面悬停态与高对比度主题", "Fix hover contrast on the native theme"),
			SourceHost:         model.HostTypeApp,
			ClientSourceName:   "Antigravity App",
			AccountEmail:       "alex.chen@acme.dev",
			AccountID:          "acc-ultra-1",
			IsOfficial:         true,
			ModelName:          "gemini-4-neon-high",
			QuotaBadgeText:     L("5h 92% · 周 78%", "5h 92% · Week 78%"),
			TokensPerSecond:    146.8,
			TimeToFirstTokenMs: 840,
			StartedAtMs:        nowMs - 6400,
			ElapsedSeconds:     6,
			TokenCount:         44640,
			ContextTokens:      42800,
			FlowPhase:          model.PhaseStreamingBack,
			RequestID:          "req-demo-live-1",
		},
		{
			SessionAttribution: model.SessionAttribution{
				RequestedModelID: "gpt-5.4",
				RuntimeModelID:   "gpt-5.4",
				RoutingStrategy:  "BYOK",
				ProviderName:     "OpenAI Official",
			},
			SessionID:          "11111111-1111-4111-8111-111111111103",
			SessionTitle:       L("实现本地 Ollama 与 DeepSeek 流式适配", "Stream Ollama and DeepSeek through the client"),
			SourceHost:         model.HostTypeExtension,
			ClientSourceName:   "Antigravity for VS Code",
			IsOfficial:         false,
			ModelName:          "gpt-5.4",
			TokensPerSecond:    132.4,
			TimeToFirstTokenMs: 710,
			StartedAtMs:        nowMs - 4200,
			ElapsedSeconds:     4,
			TokenCount:         27920,
			ContextTokens:      26400,
			FlowPhase:          model.PhaseThinking,
			RequestID:          "req-demo-live-2",
		},
	}
}
