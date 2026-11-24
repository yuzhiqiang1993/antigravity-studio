package session

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReadCLIHistoryRefsAndCache(t *testing.T) {
	dir := t.TempDir()
	historyPath := filepath.Join(dir, "history.jsonl")

	var cache CLIHistoryRefCache
	// Missing file is valid and returns empty.
	ids, err := ReadCLIHistoryRefs(context.Background(), historyPath, &cache)
	if err != nil || len(ids) != 0 {
		t.Fatalf("missing history = %v, %v", ids, err)
	}

	firstID := "11111111-2222-3333-4444-555555555555"
	secondID := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	content := "\ufeff{\"conversationId\":\"" + firstID + "\",\"display\":\"hello\"}\n" +
		"{\"sessionId\":\"" + secondID + "\"}\n" +
		"{\"conversationId\":\"bad\"}\n"
	if err := os.WriteFile(historyPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	ids, err = ReadCLIHistoryRefs(context.Background(), historyPath, &cache)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(ids, []string{firstID, secondID}) {
		t.Fatalf("ids = %v", ids)
	}

	// Second call hits cache; mutating the returned slice must not corrupt cached IDs.
	ids[0] = "mutated"
	cachedIDs, err := ReadCLIHistoryRefs(context.Background(), historyPath, &cache)
	if err != nil || !reflect.DeepEqual(cachedIDs, []string{firstID, secondID}) {
		t.Fatalf("cached ids corrupted or failed: %v, %v", cachedIDs, err)
	}

	// Appending invalid JSON invalidates cache via mtime/size and surfaces error while keeping valid IDs.
	if err := os.WriteFile(historyPath, []byte(content+"{broken\n"), 0644); err != nil {
		t.Fatal(err)
	}
	partialIDs, err := ReadCLIHistoryRefs(context.Background(), historyPath, &cache)
	if err == nil || !reflect.DeepEqual(partialIDs, []string{firstID, secondID}) {
		t.Fatalf("expected invalid history error with valid IDs kept, got %v, %v", partialIDs, err)
	}

	// Cache preserves invalid status on repeated call until Clear().
	if _, err := ReadCLIHistoryRefs(context.Background(), historyPath, &cache); err == nil {
		t.Fatalf("expected cached invalid error")
	}
	cache.Clear()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadCLIHistoryRefs(ctx, historyPath, &cache); err == nil {
		t.Fatalf("expected canceled context error")
	}
}
