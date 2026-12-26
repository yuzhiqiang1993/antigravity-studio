package assistance

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auxiliary"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/pricebook"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestOfficialPredictionActivity(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cfg, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	if err = cfg.Update(func(c *model.AppConfig) error {
		c.DeveloperMode = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	logs, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	logged := make(chan *model.ActivityLog, 2)
	logs.SetRecordListener(func(row *model.ActivityLog) { logged <- row })
	catalog := store.NewPricingCatalogFromJSON([]byte(`{"gemini-test":{"input":1,"output":2}}`))
	svc := Service{Config: cfg, Activity: logs, Prices: &pricebook.Coordinator{Catalog: catalog}}
	attempt := auxiliary.AuxiliaryTextAttempt{
		Account: &model.AccountInfo{ID: "account"}, ModelID: "gemini-test", StartedAt: time.Now(), StatusCode: 200,
		RequestBody: []byte("private-input"),
		ResponseBody: []byte(`{"candidates":[{"content":{"parts":[{"text":"private-output"}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":2,"totalTokenCount":9}}`),
	}
	for _, failure := range []error{nil, errors.New("private-error")} {
		attempt.Err = failure
		svc.recordAttempt(predictionLog(), "conversation", "Antigravity App", "op", attempt, "private-title", nil, "")
		select {
		case row := <-logged:
			encoded, _ := json.Marshal(row)
			if row.HasPayload || strings.Contains(string(encoded), "private-") || (row.ErrorMessage != nil) != (failure != nil) {
				t.Fatal("预测记录不应留下原文，错误状态必须保留")
			}
			var meta auxiliaryMetadata
			if row.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*row.ExtraMetadataJSON), &meta) != nil ||
				meta.PredictionOperation == nil || *meta.PredictionOperation != "op" || meta.TitleOperation != nil ||
				meta.ActivityUsage == nil || !meta.PricingMatched || meta.CostUSD == nil || *meta.CostUSD <= 0 {
				t.Fatalf("预测操作或费用归因不正确：%s", encoded)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("未收到预测活动日志")
		}
	}
}
