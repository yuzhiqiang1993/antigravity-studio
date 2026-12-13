package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestNodeCheckCancellationAndIsolation(t *testing.T) {
	started := make(chan struct{}, 1)
	ready := make(chan struct{})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "" {
			t.Error("unexpected proxy request")
		}
		started <- struct{}{}
		<-ready
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	defer close(ready)
	s := &StudioService{}
	s.lifecycle.beginStart()
	defer CloseStudioService(s)
	if _, err := s.StartNodeCheck(model.NodeCheckRequest{SourceIDs: []string{"arbitrary"}, KernelID: "/tmp/binary"}); err == nil {
		t.Fatal("accepted unregistered paths")
	}
	req := model.NodeCheckRequest{Ports: proxy.URL}
	run, err := s.StartNodeCheck(req)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("proxy request missing")
	}
	if _, err = s.StartNodeCheck(req); err == nil {
		t.Fatal("second task started")
	}
	if stale := s.CancelNodeCheck(run.RunID + 1); stale.Stage != "screening" {
		t.Fatal("stale cancellation accepted")
	}
	stopping := s.CancelNodeCheck(run.RunID)
	if stopping.Stage != "cancelling" {
		t.Fatal("cancel did not enter cleanup")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if done := s.GetNodeCheckSnapshot(); done.Stage == "cancelled" {
			if done.Revision <= stopping.Revision || len(done.Results) > 0 {
				t.Fatal("invalid final state")
			}
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("probe did not stop promptly")
}

func TestNodeCheckSnapshotPersistsCompletedResultsAcrossRestart(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	first := &StudioService{paths: paths}
	first.lifecycle.beginStart()
	defer CloseStudioService(first)

	first.nodeChecks.snapshot = model.NodeCheckSnapshot{RunID: 2, Revision: 1, Stage: "deep"}
	first.reportNodeCheck(model.NodeCheckSnapshot{
		Total:     2,
		Completed: 2,
		Qualified: 1,
		Results: []model.NodeCheckResult{
			{Provider: "AirportA", Name: "US-01", Protocol: "trojan", Region: "US", Status: "passed", Rank: 1, WorstMS: 180, Success: 10, Transfers: 2},
			{Provider: "AirportA", Name: "HK-01", Protocol: "trojan", Region: "HK", Status: "unsupported"},
		},
	}, true)

	restarted := &StudioService{paths: paths}
	restored := restarted.GetNodeCheckSnapshot()
	if restored.Stage != "completed" || restored.CheckedAt <= 0 || len(restored.Results) != 2 || restored.Results[0].Name != "US-01" {
		t.Fatalf("unexpected restored snapshot: %+v", restored)
	}

	// 后续任务取消或失败不得覆盖磁盘中最近一次完整体检报告。
	restarted.nodeChecks.snapshot = model.NodeCheckSnapshot{RunID: restored.RunID + 1, Revision: 1, Stage: "cancelling"}
	restarted.reportNodeCheck(model.NodeCheckSnapshot{}, true)
	afterCancel := (&StudioService{paths: paths}).GetNodeCheckSnapshot()
	if afterCancel.Stage != "completed" || len(afterCancel.Results) != 2 {
		t.Fatalf("cancelled run overwrote persisted report: %+v", afterCancel)
	}
}
