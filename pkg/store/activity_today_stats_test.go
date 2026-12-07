package store_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestGetTodayStatsCalculatesAllTodayRequestsWithoutLimit(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer activityStore.Close()

	now := time.Now()
	// 1. 插入昨天的数据，不应计入今日统计
	yesterday := now.Add(-26 * time.Hour).UnixMilli()
	activityStore.Enqueue(&model.ActivityLog{
		ID:         "log-yesterday",
		Timestamp:  yesterday,
		Method:     "POST",
		Path:       "/v1/chat/completions",
		StatusCode: 200,
		DurationMs: 10000,
	}, nil)

	// 2. 插入 60 条今日数据（超过 50 条），前 30 条 1000ms，后 30 条 2000ms
	// 全量 60 条均值 = (30 * 1000 + 30 * 2000) / 60 = 1500ms (1.5s)
	// 若错误采用最近 50 条 (LIMIT 50 倒序)，均值会是 (20 * 1000 + 30 * 2000) / 50 = 1600ms (1.6s)
	todayBase := time.Date(now.Year(), now.Month(), now.Day(), 1, 0, 0, 0, now.Location())
	for i := 0; i < 60; i++ {
		duration := int64(1000)
		if i >= 30 {
			duration = 2000
		}
		itemTime := todayBase.Add(time.Duration(i) * time.Minute).UnixMilli()
		activityStore.Enqueue(&model.ActivityLog{
			ID:         fmt.Sprintf("log-today-%d", i),
			Timestamp:  itemTime,
			Method:     "POST",
			Path:       "/v1/chat/completions",
			StatusCode: 200,
			DurationMs: duration,
		}, nil)
	}

	// 3. 再插入一条今日 DurationMs = 0 的记录（如取消/异常未完成），计入请求数但不计入平均耗时
	activityStore.Enqueue(&model.ActivityLog{
		ID:         "log-today-zero-duration",
		Timestamp:  todayBase.Add(61 * time.Minute).UnixMilli(),
		Method:     "POST",
		Path:       "/v1/chat/completions",
		StatusCode: 499,
		DurationMs: 0,
	}, nil)

	// 4. 插入一条今日带有耗时的异常/限流记录（如 429 200ms），计入今日总请求数，但按统一口径排除在平均耗时之外
	activityStore.Enqueue(&model.ActivityLog{
		ID:         "log-today-error-with-duration",
		Timestamp:  todayBase.Add(62 * time.Minute).UnixMilli(),
		Method:     "POST",
		Path:       "/v1/chat/completions",
		StatusCode: 429,
		DurationMs: 200,
	}, nil)

	if err := activityStore.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	defer reader.Close()

	todayRequests, avgLatencySec, err := reader.GetTodayStats()
	if err != nil {
		t.Fatalf("GetTodayStats failed: %v", err)
	}

	// 今日总请求量应为 62 条（不含昨天，含 0 耗时与 429 异常）
	if todayRequests != 62 {
		t.Errorf("expected 62 today requests, got %d", todayRequests)
	}

	// 今日平均耗时应仅统计 60 条成功有效会话（排除 429 与 0 耗时），均值依然为 1.5s
	if math.Abs(avgLatencySec-1.5) > 0.001 {
		t.Errorf("expected avgLatencySec = 1.5s (full day calculation of successful sessions), got %f", avgLatencySec)
	}
}

func TestGetTodayTrayMetrics(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activityStore, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("new activity store: %v", err)
	}
	defer activityStore.Close()

	now := time.Now()
	todayBase := time.Date(now.Year(), now.Month(), now.Day(), 2, 0, 0, 0, now.Location())

	modelName1 := "gemini-3.5-flash-lite"
	modelName2 := "gemini-4-argon-c"
	tpsVal := 45.5
	version := 5

	activityStore.Enqueue(&model.ActivityLog{
		ID:                  "log-1",
		Timestamp:           todayBase.Add(1 * time.Minute).UnixMilli(),
		Method:              "POST",
		Path:                "/v1/chat/completions",
		StatusCode:          200,
		DurationMs:          1000,
		ModelID:             &modelName1,
		TokensPerSecond:     &tpsVal,
		SpeedMetricsVersion: &version,
	}, nil)

	activityStore.Enqueue(&model.ActivityLog{
		ID:                  "log-2",
		Timestamp:           todayBase.Add(2 * time.Minute).UnixMilli(),
		Method:              "POST",
		Path:                "/v1/chat/completions",
		StatusCode:          200,
		DurationMs:          2000,
		ModelID:             &modelName2,
		TokensPerSecond:     &tpsVal,
		SpeedMetricsVersion: &version,
	}, nil)

	if err := activityStore.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	defer reader.Close()

	metrics, err := reader.GetTodayTrayMetrics()
	if err != nil {
		t.Fatalf("GetTodayTrayMetrics failed: %v", err)
	}

	if metrics.TodayRequests != 2 {
		t.Errorf("expected 2 today requests, got %d", metrics.TodayRequests)
	}
	if math.Abs(metrics.AvgLatencySec-1.5) > 0.001 {
		t.Errorf("expected AvgLatencySec = 1.5, got %f", metrics.AvgLatencySec)
	}
	if math.Abs(metrics.AvgTPS-45.5) > 0.001 {
		t.Errorf("expected AvgTPS = 45.5, got %f", metrics.AvgTPS)
	}
	if metrics.LatestModel != modelName2 {
		t.Errorf("expected LatestModel = %s, got %s", modelName2, metrics.LatestModel)
	}
}

func TestGetTodayTrayMetricsResolvesLatestModelDisplay(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CanonicalModelID: "gemini-3.8-flash-high", RuntimeModelID: "MODEL_PLACEHOLDER_M318"},
	})
	t.Cleanup(store.SetDefaultOfficialIdentityRegistry(reg))

	now := time.Now()
	todayBase := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, now.Location())

	cases := []struct {
		name         string
		modelID      string
		identityJSON string
		want         string
	}{
		{
			name:         "BYOK 优先展示 model_identity_json 中的 display_name",
			modelID:      "byok-group-auto-deepseek-2c5c041e-max",
			identityJSON: `{"requested_model_id":"byok-group-auto-deepseek-2c5c041e-max","variant_id":"variant-791e9abb-max","catalog_model_id":"byok-group-auto-deepseek-2c5c041e-max","runtime_model_id":"MODEL_PLACEHOLDER_M870","provider_model_id":"group/auto-deepseek","response_model_id":"raccoon/sn-deepseek-v4-1-flash","display_name":"auto/deepseek-4.1-flash (MAX)","reasoning_profile":{"level":"max"}}`,
			want:         "auto/deepseek-4.1-flash (MAX)",
		},
		{
			name:         "BYOK display_name 未自带档位时按 reasoning_profile 补齐",
			modelID:      "byok-glm-53-flash-11112222-high",
			identityJSON: `{"provider_model_id":"glm-5.3-flash","display_name":"GLM-5.3-Flash","reasoning_profile":{"level":"high"}}`,
			want:         "GLM-5.3-Flash (High)",
		},
		{
			name:         "历史展示名按实际关闭档位清理旧后缀",
			modelID:      "MODEL_PLACEHOLDER_M999",
			identityJSON: `{"detailedDisplayName":"Astra (High)","reasoningProfile":{"level":"off"}}`,
			want:         "Astra",
		},
		{
			name:         "BYOK 缺失有效 display_name 时回退到 provider_model_id",
			modelID:      "byok-group-auto-deepseek-2c5c041e-max",
			identityJSON: `{"catalog_model_id":"byok-group-auto-deepseek-2c5c041e-max","provider_model_id":"group/auto-deepseek","display_name":"byok-auto-fallback"}`,
			want:         "group/auto-deepseek",
		},
		{
			name:         "历史详细名使用实际档位",
			modelID:      "MODEL_PLACEHOLDER_M995",
			identityJSON: `{"detailedDisplayName":"GPT-6.2-Astra (High)","reasoningProfile":{"level":"max"}}`,
			want:         "GPT-6.2-Astra (Max)",
		},
		{
			name:    "无映射的占位符不显示",
			modelID: "MODEL_PLACEHOLDER_M995",
		},
		{
			name:         "官方请求保留完整 model_id，不退化为截断 response_model_id",
			modelID:      "gemini-3.8-flash-high",
			identityJSON: `{"requested_model_id":"gemini-3.8-flash-high","response_model_id":"gemini-3.8-flash-h","upstream_model_id":"gemini-3.8-flash-high"}`,
			want:         "gemini-3.8-flash-high",
		},
		{
			name:         "官方占位符从 upstream_model_id 还原可读模型名",
			modelID:      "MODEL_PLACEHOLDER_M318",
			identityJSON: `{"requested_model_id":"MODEL_PLACEHOLDER_M318","upstream_model_id":"gemini-3.8-flash-high"}`,
			want:         "gemini-3.8-flash-high",
		},
		{
			name:         "官方占位符无 JSON 快照时使用已知占位符映射兜底",
			modelID:      "MODEL_PLACEHOLDER_M318",
			identityJSON: "",
			want:         "gemini-3.8-flash",
		},
	}

	for idx, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			activityStore, err := store.NewActivityStore(paths)
			if err != nil {
				t.Fatalf("new activity store: %v", err)
			}
			defer activityStore.Close()

			modelID := tc.modelID
			var identityPtr *string
			if tc.identityJSON != "" {
				raw := tc.identityJSON
				identityPtr = &raw
			}
			activityStore.Enqueue(&model.ActivityLog{
				ID:                fmt.Sprintf("case-%d", idx),
				Timestamp:         todayBase.Add(time.Duration(idx+1) * time.Minute).UnixMilli(),
				Method:            "POST",
				Path:              "/v1/chat/completions",
				StatusCode:        200,
				DurationMs:        1200,
				ModelID:           &modelID,
				ModelIdentityJSON: identityPtr,
			}, nil)

			if err := activityStore.Close(); err != nil {
				t.Fatalf("flush activity store: %v", err)
			}
			reader, err := store.NewActivityStore(paths)
			if err != nil {
				t.Fatalf("reopen activity store: %v", err)
			}
			defer reader.Close()

			metrics, err := reader.GetTodayTrayMetrics()
			if err != nil {
				t.Fatalf("GetTodayTrayMetrics failed: %v", err)
			}
			if metrics.LatestModel != tc.want {
				t.Errorf("LatestModel = %q, want %q", metrics.LatestModel, tc.want)
			}
		})
	}
}
