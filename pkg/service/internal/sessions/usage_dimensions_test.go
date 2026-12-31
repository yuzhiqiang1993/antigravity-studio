package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func TestEnrichUsageSessionAndProjectBucketsAggregatesBeforeLimit(t *testing.T) {
	sessions := make([]model.UsageSessionBucket, 0, maxUsageSessionBuckets+5)
	var totalTokens, totalCalls int64
	var totalCost float64

	for i := 0; i < maxUsageSessionBuckets+5; i++ {
		ws := "/Users/dev/project-alpha"
		if i%2 == 1 {
			ws = "/Users/dev/project-beta"
		}
		toks := int64(1000 + i)
		cost := 0.5
		sessions = append(sessions, model.UsageSessionBucket{
			ID:             fmt.Sprintf("conv-%03d", i),
			Title:          fmt.Sprintf("Session %d", i),
			Source:         "ide",
			WorkspacePath:  ws,
			WorkspaceName:  workspaceDisplayName(ws),
			Calls:          2,
			TotalTokens:    toks,
			Input:          toks,
			CostUsd:        cost,
			PricingMatched: true,
		})
		totalTokens += toks
		totalCalls += 2
		totalCost += cost
	}

	stats := &model.UsageStats{
		TotalTokens:      totalTokens,
		TotalInput:       totalTokens,
		TotalCalls:       totalCalls,
		EstimatedCostUsd: totalCost,
		SessionBuckets:   sessions,
	}

	if err := (*Service)(nil).EnrichUsage(t.Context(), stats, nil); err != nil {
		t.Fatal(err)
	}

	if len(stats.SessionBuckets) != maxUsageSessionBuckets {
		t.Fatalf("expected SessionBuckets capped at %d, got %d", maxUsageSessionBuckets, len(stats.SessionBuckets))
	}
	if len(stats.ProjectBuckets) != 2 {
		t.Fatalf("expected 2 project buckets (alpha, beta), got %d", len(stats.ProjectBuckets))
	}

	var projTokens, projCalls, projSessions int64
	for _, pb := range stats.ProjectBuckets {
		projTokens += pb.TotalTokens
		projCalls += pb.Calls
		projSessions += pb.SessionCount
	}
	if projTokens != totalTokens || projCalls != totalCalls {
		t.Fatalf("project totals (%d tokens, %d calls) must equal all pre-truncation sessions (%d, %d)",
			projTokens, projCalls, totalTokens, totalCalls)
	}
	if projSessions != int64(maxUsageSessionBuckets+5) {
		t.Fatalf("project session_count must sum all pre-truncation sessions (%d), got %d",
			maxUsageSessionBuckets+5, projSessions)
	}
}

func TestEnrichUsageFiltersGhostDeletedAndMergesSubagents(t *testing.T) {
	rootDir := t.TempDir()
	const mainID = "41d87f18-7853-4c56-8b10-c7b6a9ef06f6"
	const subID = "99a87f18-7853-4c56-8b10-c7b6a9ef0999"
	const deletedID = "11a87f18-7853-4c56-8b10-c7b6a9ef0111"
	const ghostHashID = "-27771998882271"

	// 1. 构造真实主会话（有物理 .pb 文件与 custom_meta.json）
	if err := os.MkdirAll(filepath.Join(rootDir, "conversations"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "conversations", mainID+".pb"), []byte("pb"), 0644); err != nil {
		t.Fatal(err)
	}
	mainBrain := filepath.Join(rootDir, "brain", mainID)
	if err := os.MkdirAll(mainBrain, 0755); err != nil {
		t.Fatal(err)
	}
	metaBytes, _ := json.Marshal(map[string]string{
		"title":         "真实主会话",
		"workspacePath": "/Users/dev/antigravity-studio",
	})
	if err := os.WriteFile(filepath.Join(mainBrain, "custom-meta.json"), metaBytes, 0644); err != nil {
		t.Fatal(err)
	}

	// 2. 构造子代理物理文件（应归并到 mainID）
	if err := os.WriteFile(filepath.Join(rootDir, "conversations", subID+".pb"), []byte("pb"), 0644); err != nil {
		t.Fatal(err)
	}
	// 3. 构造已删除会话墓碑（即使有物理文件也不应展示在会话列表中）
	if err := os.WriteFile(filepath.Join(rootDir, "conversations", deletedID+".pb"), []byte("pb"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(rootDir, ".trash"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, ".trash", "deleted_sessions.txt"), []byte(deletedID+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	svc := testService(Service{
		RootsOverride: []session.Root{{SourceType: model.SessionSourceStandaloneApp, RootDir: rootDir}},
		ParentSessionResolver: func(id string) string {
			if id == subID {
				return mainID
			}
			return ""
		},
	})

	stats := &model.UsageStats{
		TotalTokens:      10000 + 3000 + 2000 + 2395,
		TotalCalls:       4,
		EstimatedCostUsd: 1.5,
		SessionBuckets: []model.UsageSessionBucket{
			{ID: mainID, Source: "standalone", Calls: 1, TotalTokens: 10000, CostUsd: 1.0, PricingMatched: true},
			{ID: subID, Source: "standalone", Calls: 1, TotalTokens: 3000, CostUsd: 0.3, PricingMatched: true},
			{ID: deletedID, Source: "standalone", Calls: 1, TotalTokens: 2000, CostUsd: 0.2, PricingMatched: true},
			{ID: ghostHashID, Source: "standalone", Calls: 1, TotalTokens: 2395, CostUsd: 0, PricingMatched: true},
		},
	}

	if err := svc.EnrichUsage(t.Context(), stats, nil); err != nil {
		t.Fatal(err)
	}

	if len(stats.SessionBuckets) != 1 {
		t.Fatalf("expected only 1 real catalog session after filtering ghost/deleted and merging subagent, got %d: %+v",
			len(stats.SessionBuckets), stats.SessionBuckets)
	}
	got := stats.SessionBuckets[0]
	if got.ID != mainID || got.Title != "真实主会话" || got.TotalTokens != 13000 || got.Calls != 2 {
		t.Fatalf("unexpected merged main session: %+v", got)
	}
	// 项目维度基于过滤合并后的真实主会话聚合：不会因幽灵/已删除会话制造空壳「未关联项目」，
	// 且项目会话数之和与真实主会话数完全一致。
	if len(stats.ProjectBuckets) != 1 {
		t.Fatalf("expected 1 project bucket matching real sessions, got %d: %+v",
			len(stats.ProjectBuckets), stats.ProjectBuckets)
	}
	pb := stats.ProjectBuckets[0]
	if pb.Name != "antigravity-studio" || pb.SessionCount != 1 || pb.TotalTokens != 13000 || pb.Calls != 2 {
		t.Fatalf("unexpected project bucket: %+v", pb)
	}
}

func TestUsageMetadataCancellationBeforeProjectRollup(t *testing.T) {
	svc := testService(Service{RootsOverride: []session.Root{{RootDir: t.TempDir(), SourceType: model.SessionSourceStandaloneApp}}})
	stats := &model.UsageStats{}
	for i := range 160 {
		stats.SessionBuckets = append(stats.SessionBuckets, model.UsageSessionBucket{ID: fmt.Sprintf("41d87f18-7853-4c56-8b10-%012d", i)})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := svc.EnrichUsage(ctx, stats, func(ctx context.Context) error { cancel(); return ctx.Err() })
	if !errors.Is(err, context.Canceled) || stats.ProjectBuckets != nil || len(stats.SessionBuckets) != 160 {
		t.Fatal("取消后不应以部分会话计算项目或截断列表", err)
	}
}
