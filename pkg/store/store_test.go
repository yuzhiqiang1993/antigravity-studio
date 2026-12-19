package store_test

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestRecordListenerUnregisterWaitsForCallback(t *testing.T) {
	activity, err := store.NewActivityStore(store.NewAppDataPaths(t.TempDir()), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	t.Cleanup(unblock)
	activity.SetRecordListener(func(*model.ActivityLog) {
		close(entered)
		<-release
	})
	activity.Enqueue(&model.ActivityLog{ID: "listener-pending"}, nil)
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("record listener did not start")
	}

	unregistered := make(chan struct{})
	go func() {
		activity.SetRecordListener(nil)
		close(unregistered)
	}()
	select {
	case <-unregistered:
		t.Fatal("listener was unregistered before its running callback finished")
	case <-time.After(30 * time.Millisecond):
	}
	unblock()
	select {
	case <-unregistered:
	case <-time.After(2 * time.Second):
		t.Fatal("listener unregister did not finish")
	}
	activity.Enqueue(&model.ActivityLog{ID: "listener-removed"}, nil)
}

func TestRecentCompletedLogsExcludePendingBeforeLimit(t *testing.T) {
	// 含空格、# 与 % 的目录名应按文件路径处理，不能解释成 SQLite URI 片段。
	paths := store.NewAppDataPaths(filepath.Join(t.TempDir(), "activity #100%"))
	writer, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []int{200, 500, 499} {
		writer.Enqueue(&model.ActivityLog{
			ID: fmt.Sprintf("completed-%d", i), Timestamp: int64(1000 + i), StatusCode: status,
		}, nil)
	}
	for i := 0; i < 12; i++ {
		writer.Enqueue(&model.ActivityLog{
			ID: fmt.Sprintf("pending-%d", i), Timestamp: int64(2000 + i), StatusCode: 0,
		}, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	completed, err := reader.ListRecentCompleted(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(completed) != 2 || completed[0].ID != "completed-2" || completed[1].ID != "completed-1" {
		t.Fatalf("recent completed logs = %+v, want latest two terminal records", completed)
	}
	recent, err := reader.ListRecent(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 10 || recent[0].ID != "pending-11" {
		t.Fatalf("general recent query changed: %+v", recent)
	}
}
