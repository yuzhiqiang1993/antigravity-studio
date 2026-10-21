package model_test

import (
	"encoding/json"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAccountStoreFile_JSON(t *testing.T) {
	idToken := "jwt-id-token"
	customNote := "VIP testing"
	acc := model.AccountInfo{
		ID: "acc_test_01",
		Profile: model.AccountProfile{
			Email:     "tester@example.com",
			Name:      "Tester",
			AvatarURL: "https://example.com/avatar.png",
			Tier:      model.TierPro,
		},
		Tokens: model.OAuthTokens{
			AccessToken:     "access_123",
			RefreshToken:    "refresh_123",
			ExpiryTimestamp: 1792095666,
			TokenType:       "Bearer",
			IDToken:         &idToken,
		},
		IsActive:   true,
		IsPinned:   true,
		SortOrder:  0,
		Status:     model.AccountStatusActive,
		AddedAt:    1790755060567,
		CustomNote: &customNote,
		Tags:       []string{"work", "vip"},
		ProxyConfig: &model.AccountProxyConfig{
			Enabled:  true,
			Protocol: model.OutboundProxyProtocolHTTP,
			Host:     "127.0.0.1",
			Port:     7890,
		},
		GeminiStatus: model.ProviderStatusAvailable,
		ClaudeStatus: model.ProviderStatusAvailable,
	}

	storeFile := model.AccountStoreFile{
		Version:         1,
		Accounts:        []model.AccountInfo{acc},
		ActiveAccountID: "acc_test_01",
		CustomTags:      []string{"售出", "自用"},
	}

	data, err := json.Marshal(storeFile)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var parsed model.AccountStoreFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if parsed.ActiveAccountID != "acc_test_01" {
		t.Errorf("Expected ActiveAccountID acc_test_01, got %s", parsed.ActiveAccountID)
	}
	if len(parsed.CustomTags) != 2 || parsed.CustomTags[0] != "售出" {
		t.Errorf("CustomTags mismatch: %+v", parsed.CustomTags)
	}
	if len(parsed.Accounts) != 1 || parsed.Accounts[0].ProxyConfig == nil || parsed.Accounts[0].ProxyConfig.Port != 7890 {
		t.Errorf("Account ProxyConfig mismatch")
	}
	if parsed.Accounts[0].Tokens.IDToken == nil || *parsed.Accounts[0].Tokens.IDToken != "jwt-id-token" {
		t.Errorf("IDToken mismatch")
	}
}

func TestAppConfig_JSON(t *testing.T) {
	modelID := "byok-model-test"
	cfg := model.AppConfig{
		SchemaVersion: 2,
		ProxyPort:     8321,
		OutboundProxy: model.OutboundProxyConfig{
			Mode:             model.OutboundProxyModeAuto,
			Protocol:         model.OutboundProxyProtocolHTTP,
			Host:             "127.0.0.1",
			Port:             7890,
			FallbackToDirect: true,
		},
		Providers: []model.Provider{
			{
				ID:               "p_001",
				Name:             "OpenAI",
				Protocol:         model.ProtocolOpenAIChatCompletions,
				BaseURL:          "https://api.openai.com/v1",
				ConnectTimeoutMs: 30000,
				RequestTimeoutMs: 600000,
				Enabled:          true,
			},
		},
		CanonicalModels: []model.CanonicalModel{
			{
				CanonicalModelID: "c_model_1",
				ProviderVendor:   "openai",
				DisplayName:      "GPT-4o",
				PricingAliases:   []string{"gpt-4o"},
			},
		},
		ModelRouteVariants: []model.ModelRouteVariant{
			{
				VariantID:            "v_01",
				CatalogModelID:       "gemini-3.8-flash-high",
				RuntimeModelID:       "rt_01",
				DisplayName:          "Gemini 3.8 Flash High",
				Kind:                 model.ModelVariantReasoningVariant,
				TierMemberVariantIDs: []string{},
				Enabled:              true,
			},
		},
		AccountPoolRelayConfig: model.AccountPoolRelayConfig{
			Enabled:                  true,
			Strategy:                 model.StrategyResetFirst,
			ExcludedAccountIDs:       []string{"acc_01"},
			CandidateMinPercent:      10,
			RateLimitCooldownSeconds: 60,
		},
		Language:                   "zh-CN",
		ThemeMode:                  "light",
		ThemePalette:               "white",
		ActivityRetentionDays:      7,
		QuotaActiveIntervalSeconds: 60,
		WindowState: model.WindowState{
			Width:       1280,
			Height:      820,
			IsMaximized: false,
		},
		SubagentModelPolicy: model.SubagentModelPolicy{
			Mode:    model.SubagentModelModeInherit,
			ModelID: &modelID,
		},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("Marshal AppConfig failed: %v", err)
	}

	var parsed model.AppConfig
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Unmarshal AppConfig failed: %v", err)
	}

	if parsed.SchemaVersion != 2 || parsed.ProxyPort != 8321 {
		t.Errorf("AppConfig fields mismatch: schema=%d, port=%d", parsed.SchemaVersion, parsed.ProxyPort)
	}
	if parsed.AccountPoolRelayConfig.Strategy != model.StrategyResetFirst {
		t.Errorf("Strategy mismatch: %s", parsed.AccountPoolRelayConfig.Strategy)
	}
	if parsed.SubagentModelPolicy.Mode != model.SubagentModelModeInherit || parsed.SubagentModelPolicy.ModelID == nil || *parsed.SubagentModelPolicy.ModelID != modelID {
		t.Errorf("SubagentModelPolicy mismatch: %+v", parsed.SubagentModelPolicy)
	}
}

func TestQuotaSnapshotStoreFile_JSON(t *testing.T) {
	credits := 15.5
	resetEpoch := int64(1792095666)
	store := model.QuotaSnapshotStoreFile{
		Version: 1,
		Snapshots: map[string]model.AccountQuotaSnapshot{
			"acc_01": {
				AccountID:      "acc_01",
				Email:          "acc01@example.com",
				FetchedAt:      1792077667312,
				Tier:           model.TierPro,
				IsPro:          true,
				ProChannelTier: model.ProChannelCommercialPaid,
				AICredits:      &credits,
				Models: []model.ModelQuotaInfo{
					{
						ID:                    "gemini-2.5-pro",
						DisplayName:           "Gemini 2.5 Pro",
						Window:                model.QuotaWindowFiveHour,
						RemainingFraction:     0.75,
						Percentage:            75,
						ResetTimeEpochSeconds: &resetEpoch,
						IsExhausted:           false,
					},
				},
				Groups: []model.QuotaGroup{
					{
						Family:      "gemini",
						Label:       "Gemini",
						DisplayName: "Gemini Models",
						Buckets: []model.ModelQuotaInfo{
							{
								ID:                "gemini-5h",
								DisplayName:       "5h Bucket",
								Window:            model.QuotaWindowFiveHour,
								RemainingFraction: 0.75,
								Percentage:        75,
							},
						},
					},
				},
			},
		},
	}

	data, err := json.Marshal(store)
	if err != nil {
		t.Fatalf("Marshal Quotas failed: %v", err)
	}

	var parsed model.QuotaSnapshotStoreFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("Unmarshal Quotas failed: %v", err)
	}

	snap, ok := parsed.Snapshots["acc_01"]
	if !ok {
		t.Fatalf("Missing snapshot acc_01")
	}
	if snap.AICredits == nil || *snap.AICredits != 15.5 {
		t.Errorf("AICredits mismatch: %v", snap.AICredits)
	}
	if snap.ProChannelTier != model.ProChannelCommercialPaid {
		t.Errorf("ProChannelTier mismatch: %s", snap.ProChannelTier)
	}
	if len(snap.Models) != 1 || snap.Models[0].Window != model.QuotaWindowFiveHour {
		t.Errorf("ModelQuotaInfo window mismatch: %s", snap.Models[0].Window)
	}
}

func TestSessionAndOverviewModels(t *testing.T) {
	session := model.SessionItem{
		ID:                   "sess_01",
		Title:                "Test Chat",
		SourceType:           model.SessionSourceVSCode,
		WorkspacePath:        "/workspace/test",
		WorkspaceName:        "test",
		StepCount:            5,
		TotalTokens:          15000,
		UpdatedAtEpochMillis: 1792077667312,
		CreatedAtEpochMillis: 1792077000000,
		SizeBytes:            1024,
		IsPinned:             true,
	}

	data, err := json.Marshal(session)
	if err != nil {
		t.Fatalf("Marshal SessionItem failed: %v", err)
	}

	var parsedSession model.SessionItem
	if err := json.Unmarshal(data, &parsedSession); err != nil {
		t.Fatalf("Unmarshal SessionItem failed: %v", err)
	}
	if parsedSession.SourceType != model.SessionSourceVSCode || !parsedSession.IsPinned {
		t.Errorf("SessionItem mismatch: %+v", parsedSession)
	}

	overview := model.OverviewData{
		GatewayPort:         8321,
		IsGatewayRunning:    true,
		TotalRequestsToday:  150,
		AvgLatencyText:      "120ms",
		ActiveChannelsCount: 3,
		RoutingStrategyName: "RESET_FIRST",
		Hosts:               []model.HostDetailedStatus{},
		ActiveSessions:      []model.SessionItem{session},
	}
	oData, err := json.Marshal(overview)
	if err != nil {
		t.Fatalf("Marshal OverviewData failed: %v", err)
	}
	var parsedOverview model.OverviewData
	if err := json.Unmarshal(oData, &parsedOverview); err != nil {
		t.Fatalf("Unmarshal OverviewData failed: %v", err)
	}
	if parsedOverview.GatewayPort != 8321 || len(parsedOverview.ActiveSessions) != 1 {
		t.Errorf("OverviewData mismatch")
	}
}

func TestEventsModel_JSON(t *testing.T) {
	proxyEvt := model.ProxyStatusEvent{
		IsRunning: true,
		Port:      8321,
	}
	data, err := json.Marshal(proxyEvt)
	if err != nil {
		t.Fatalf("Marshal ProxyStatusEvent failed: %v", err)
	}
	var parsedProxy model.ProxyStatusEvent
	if err := json.Unmarshal(data, &parsedProxy); err != nil || !parsedProxy.IsRunning || parsedProxy.Port != 8321 {
		t.Errorf("ProxyStatusEvent mismatch: %+v", parsedProxy)
	}

	hostEvt := model.HostStatusEvent{
		HostType:         model.HostTypeWindsurf,
		Name:             "Windsurf",
		IsRunning:        true,
		IntegrationState: model.IntegrationManaged,
		Port:             8321,
	}
	if hostEvt.HostType != "windsurf" {
		t.Errorf("HostTypeWindsurf mismatch")
	}

	appInfo := model.AppInfo{
		Name:           "Antigravity Studio",
		Version:        "1.0.0",
		AppID:          "com.yuzhiqiang.antigravity.studio",
		ProxyPort:      8321,
		IsProxyRunning: true,
	}
	aiData, err := json.Marshal(appInfo)
	if err != nil {
		t.Fatalf("Marshal AppInfo failed: %v", err)
	}
	var parsedAppInfo model.AppInfo
	if err := json.Unmarshal(aiData, &parsedAppInfo); err != nil || parsedAppInfo.AppID != "com.yuzhiqiang.antigravity.studio" {
		t.Errorf("AppInfo mismatch")
	}

	trimStats := model.MemoryTrimStats{
		BeforeAllocBytes: 1000,
		AfterAllocBytes:  500,
		FreedAllocBytes:  500,
	}
	tsData, err := json.Marshal(trimStats)
	if err != nil {
		t.Fatalf("Marshal MemoryTrimStats failed: %v", err)
	}
	var parsedStats model.MemoryTrimStats
	if err := json.Unmarshal(tsData, &parsedStats); err != nil || parsedStats.FreedAllocBytes != 500 {
		t.Errorf("MemoryTrimStats mismatch")
	}
}
