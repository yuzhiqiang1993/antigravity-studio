package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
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
	s.nodeChecks = newNodeChecks(s)
	s.lifecycle.BeginStart()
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
