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
