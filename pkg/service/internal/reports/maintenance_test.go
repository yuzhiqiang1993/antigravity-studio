package reports

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestMaintenancePacesOnlyBusyWorkAndCancels(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		busy := false
		s := &Usage{GatewayBusy: func() bool { return busy }}
		start := time.Now()
		if err := s.yieldMaintenance(t.Context()); err != nil || time.Since(start) != 0 {
			t.Fatal("delayed idle work", err)
		}
		busy = true
		done := make(chan error, 2)
		for range 2 {
			go func() { done <- s.yieldMaintenance(t.Context()) }()
		}
		if err := <-done; err != nil || time.Since(start) != busyBatchPause {
			t.Fatal("first batch", err, time.Since(start))
		}
		if err := <-done; err != nil || time.Since(start) != 2*busyBatchPause {
			t.Fatal("independent budgets", err, time.Since(start))
		}
		ctx, cancel := context.WithCancel(t.Context())
		go func() { done <- s.yieldMaintenance(ctx) }()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || time.Since(start) != 2*busyBatchPause {
			t.Fatal("cancel did not interrupt wait", err)
		}
	})
}

func TestPrunerCoalescesAndRechecksRetentionBetweenBatches(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	config, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer activity.Close()
	if _, err := activity.DB().Exec(`WITH RECURSIVE ids(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i<512)
		INSERT INTO activity_logs(id,timestamp,method,path,status_code,duration_ms)
		SELECT i,?,'POST','/test',200,100 FROM ids`, time.Now().Add(-10*24*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	paused, release := make(chan struct{}), make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	pause := sync.OnceFunc(func() { close(paused); <-release })
	s := &Usage{Tasks: &lifecycle.Group{}, Activity: activity, Config: config, Automatic: true, GatewayBusy: func() bool { pause(); return false }}
	ctx, _ := s.Tasks.BeginStart()
	defer func() { resume(); cancel, done, _ := s.Tasks.BeginClose(); cancel(); s.Tasks.Wait(); close(done) }()
	s.StartPruner(ctx)
	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		t.Fatal("pruner did not pause between batches")
	}
	count := func() int {
		var n int
		if err := activity.DB().QueryRow("SELECT COUNT(*) FROM activity_logs").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	change := func(days int) {
		if err := config.Update(func(c *model.AppConfig) error { c.ActivityRetentionDays = days; return nil }); err != nil {
			t.Fatal(err)
		}
		s.Prune()
	}
	remaining := count()
	change(14)
	for range 8 {
		s.Prune()
	}
	if len(s.maintenance.wake) != 1 {
		t.Fatal("requests were not coalesced")
	}
	resume()
	deadline := time.Now().Add(5 * time.Second)
	for len(s.maintenance.wake) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if remaining == 0 || remaining == 512 || count() != remaining || len(s.maintenance.wake) > 0 {
		t.Fatal("previous policy removed protected logs")
	}
	change(1)
	for count() > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if count() != 0 {
		t.Fatal("shorter retention ignored")
	}
}
