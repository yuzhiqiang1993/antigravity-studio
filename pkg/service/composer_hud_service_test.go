package service

import "testing"

func TestRetainBoundedCacheInitializesAndEvictsOnlyNewKeys(t *testing.T) {
	cache := retainBoundedCache[int](nil, "a", 2)
	if cache == nil {
		t.Fatal("nil cache was not initialized")
	}
	cache["a"] = 1
	cache["b"] = 2

	kept := retainBoundedCache(cache, "a", 2)
	kept["a"] = 3
	if len(kept) != 2 || kept["a"] != 3 || kept["b"] != 2 {
		t.Fatalf("overwriting an existing key cleared the cache: %#v", kept)
	}

	evicted := retainBoundedCache(kept, "c", 2)
	if len(evicted) != 0 {
		t.Fatalf("new key at capacity did not clear the cache: %#v", evicted)
	}
	evicted["c"] = 4
	if len(evicted) != 1 || evicted["c"] != 4 {
		t.Fatalf("cache after eviction = %#v", evicted)
	}
}
