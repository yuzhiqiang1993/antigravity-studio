package store

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestPricingCatalog_Calculations(t *testing.T) {
	mockJSON := []byte(`{
		"google": {
			"id": "google",
			"name": "Google",
			"models": {
				"gemini-2.5-pro": {
					"id": "gemini-2.5-pro",
					"cost": {
						"input": 1.25,
						"output": 5.0,
						"cache_read": 0.3125,
						"tiers": [
							{
								"input": 2.5,
								"output": 10.0,
								"cache_read": 0.625,
								"tier": { "size": 200000 }
							}
						]
					}
				},
				"gemini-2.5-flash": {
					"id": "gemini-2.5-flash",
					"cost": {
						"input": 0.075,
						"output": 0.3,
						"cache_read": 0.01875
					}
				}
			}
		},
		"deepseek": {
			"models": {
				"deepseek-r1": {
					"cost": {
						"input": 0.55,
						"output": 2.19,
						"cache_read": 0.14
					}
				}
			}
		}
	}`)

	catalog := NewPricingCatalogFromJSON(mockJSON)
	if catalog.Count() == 0 {
		t.Fatal("expected parsed models count > 0")
	}

	// 1. 标准单价测试 (gemini-2.5-flash: 1M input = $0.075, 1M output = $0.3)
	cost := catalog.CalculateCost("gemini-2.5-flash", 1_000_000, 1_000_000, 0)
	expected := 0.075 + 0.3
	if math.Abs(cost-expected) > 0.0001 {
		t.Errorf("expected cost %f, got %f", expected, cost)
	}

	// 2. 前缀 models/ 容错与别名匹配
	costWithPrefix := catalog.CalculateCost("models/gemini-2.5-flash", 1_000_000, 0, 0)
	if math.Abs(costWithPrefix-0.075) > 0.0001 {
		t.Errorf("expected cost 0.075, got %f", costWithPrefix)
	}

	// 3. 点号替换连字符 (gemini-2-5-flash)
	costHyphen := catalog.CalculateCost("gemini-2-5-flash", 1_000_000, 0, 0)
	if math.Abs(costHyphen-0.075) > 0.0001 {
		t.Errorf("expected cost 0.075 for hyphenated name, got %f", costHyphen)
	}

	// 4. 缓存命中与省费测试 (gemini-2.5-pro: input=1.25, cache_read=0.3125)
	cost, savings := catalog.CalculateCostAndSavings("gemini-2.5-pro", 100_000, 10_000, 500_000, 0, 0)
	// 注意 100_000 + 500_000 = 600_000 > 200_000 触发阶梯: input=2.5, output=10.0, cache_read=0.625
	// cost = 0.1 * 2.5 + 0.01 * 10.0 + 0.5 * 0.625 = 0.25 + 0.1 + 0.3125 = 0.6625
	// savings = 0.5 * (2.5 - 0.625) = 0.5 * 1.875 = 0.9375
	if math.Abs(cost-0.6625) > 0.0001 {
		t.Errorf("expected tiered cost 0.6625, got %f", cost)
	}
	if math.Abs(savings-0.9375) > 0.0001 {
		t.Errorf("expected tiered savings 0.9375, got %f", savings)
	}

	// 5. 未匹配模型安全返回 0.0
	zeroCost := catalog.CalculateCost("nonexistent-model", 1000, 1000, 0)
	if zeroCost != 0.0 {
		t.Errorf("expected 0 cost for nonexistent model, got %f", zeroCost)
	}
}

func TestPricingCatalog_ProductionFileLoad(t *testing.T) {
	// 尝试加载真实文件（若存在于用户目录）
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Skip("unable to get home dir")
	}
	prodPath := filepath.Join(userHome, "Library", "Application Support", "Antigravity Studio", "pricing_catalog.json")
	if _, err := os.Stat(prodPath); os.IsNotExist(err) {
		t.Skip("production pricing_catalog.json not present in default location")
	}

	catalog := NewPricingCatalogFromFile(prodPath)
	if catalog.Count() == 0 {
		t.Fatal("expected production catalog to load non-zero rates")
	}

	// 测试真实文件中常见模型计费
	cost := catalog.CalculateCost("qwen3.6-plus", 1_000_000, 1_000_000, 0)
	if cost <= 0 {
		t.Errorf("expected positive cost for qwen3.6-plus in production catalog, got %f", cost)
	}
}

func TestPricingCatalog_MissingFileGraceful(t *testing.T) {
	tempDir := t.TempDir()
	missingFile := filepath.Join(tempDir, "does_not_exist.json")

	catalog := NewPricingCatalogFromFile(missingFile)
	if catalog.Count() != 0 {
		t.Errorf("expected 0 models for missing file, got %d", catalog.Count())
	}
	cost := catalog.CalculateCost("gemini-pro", 1000, 1000, 0)
	if cost != 0.0 {
		t.Errorf("expected 0 cost, got %f", cost)
	}
}
