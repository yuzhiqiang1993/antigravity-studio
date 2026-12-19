package nodechecks

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestNodeCheckSnapshotPersistsCompletedResultsAcrossRestart(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	first := &Coordinator{Paths: paths, Tasks: &lifecycle.Group{}}

	first.snapshot = model.NodeCheckSnapshot{RunID: 2, Revision: 1, Stage: "deep"}
	first.report(model.NodeCheckSnapshot{
		Total:     2,
		Completed: 2,
		Qualified: 1,
		Results: []model.NodeCheckResult{
			{Provider: "AirportA", Name: "US-01", Protocol: "trojan", Region: "US", Status: "passed", Rank: 1, WorstMS: 180, Success: 10, Transfers: 2},
			{Provider: "AirportA", Name: "HK-01", Protocol: "trojan", Region: "HK", Status: "unsupported"},
		},
	}, true)

	restarted := &Coordinator{Paths: paths, Tasks: &lifecycle.Group{}}
	restored := restarted.GetNodeCheckSnapshot()
	if restored.Stage != "completed" || restored.CheckedAt <= 0 || len(restored.Results) != 2 || restored.Results[0].Name != "US-01" {
		t.Fatalf("unexpected restored snapshot: %+v", restored)
	}

	// 后续任务取消或失败不得覆盖磁盘中最近一次完整体检报告。
	restarted.snapshot = model.NodeCheckSnapshot{RunID: restored.RunID + 1, Revision: 1, Stage: "cancelling"}
	restarted.report(model.NodeCheckSnapshot{}, true)
	afterCancel := (&Coordinator{Paths: paths, Tasks: &lifecycle.Group{}}).GetNodeCheckSnapshot()
	if afterCancel.Stage != "completed" || len(afterCancel.Results) != 2 {
		t.Fatalf("cancelled run overwrote persisted report: %+v", afterCancel)
	}
}
