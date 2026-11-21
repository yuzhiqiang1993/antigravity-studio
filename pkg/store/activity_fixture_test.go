package store_test

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

// persistedActivityLogs returns a fresh reader after the real batch writer has drained.
func persistedActivityLogs(t *testing.T, logs ...*model.ActivityLog) *store.ActivityStore {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	writer, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatal(err)
	}
	for _, log := range logs {
		writer.Enqueue(log, nil)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("flush activity store: %v", err)
	}
	reader, err := store.NewActivityStore(paths)
	if err != nil {
		t.Fatalf("reopen activity store: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	return reader
}
