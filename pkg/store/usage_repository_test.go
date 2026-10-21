package store

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestUsageRepository_RealData(t *testing.T) {
	paths := NewAppDataPaths()
	pricing := NewPricingCatalog(paths)
	repo := NewUsageRepository(paths, pricing)

	// 1. 测试汇率
	rate := repo.GetExchangeRate()
	if rate <= 0 {
		t.Fatalf("expected valid cny rate, got %f", rate)
	}
	t.Logf("Exchange Rate: %f", rate)

	// 2. 测试 today 数据
	statsToday, err := repo.GetUsageStats("today", nil, nil)
	if err != nil {
		t.Fatalf("failed to get today stats: %v", err)
	}
	t.Logf("Today Stats: TotalTokens=%d, Calls=%d, Cost=$%f, Savings=$%f, ModelBuckets=%d, AvailableModels=%d, DailyBuckets=%d",
		statsToday.TotalTokens, statsToday.TotalCalls, statsToday.EstimatedCostUsd, statsToday.EstimatedSavingsUsd,
		len(statsToday.ModelBuckets), len(statsToday.AvailableModels), len(statsToday.DailyBuckets))

	// 3. 测试 7d 数据
	stats7d, err := repo.GetUsageStats("7d", nil, nil)
	if err != nil {
		t.Fatalf("failed to get 7d stats: %v", err)
	}
	t.Logf("7d Stats: TotalTokens=%d, Calls=%d, Cost=$%f, Savings=$%f, ModelBuckets=%d, DailyBuckets=%d",
		stats7d.TotalTokens, stats7d.TotalCalls, stats7d.EstimatedCostUsd, stats7d.EstimatedSavingsUsd,
		len(stats7d.ModelBuckets), len(stats7d.DailyBuckets))

	// 4. 测试自定义时间段
	now := time.Now()
	customRange := &model.CustomDateRange{
		StartDate: now.AddDate(0, 0, -3).Format("2006-01-02"),
		EndDate:   now.Format("2006-01-02"),
		FollowNow: true,
	}
	statsCustom, err := repo.GetUsageStats("custom", customRange, nil)
	if err != nil {
		t.Fatalf("failed to get custom stats: %v", err)
	}
	t.Logf("Custom Stats: TotalTokens=%d, Calls=%d, DailyBuckets=%d",
		statsCustom.TotalTokens, statsCustom.TotalCalls, len(statsCustom.DailyBuckets))
}
