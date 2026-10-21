package store

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAccountStore_GetQuotaSnapshot(t *testing.T) {
	s, err := NewAccountStore(NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	assertMissing := func(id string) {
		t.Helper()
		got, ok := s.GetQuotaSnapshot(id)
		if ok || !reflect.DeepEqual(got, model.AccountQuotaSnapshot{}) {
			t.Fatalf("GetQuotaSnapshot(%q) = %+v, %v; want zero, false", id, got, ok)
		}
	}
	assertMissing("missing")
	assertMissing("")

	credits := 42.0
	want := model.AccountQuotaSnapshot{
		AccountID: "account-1",
		Email:     "synthetic@example.invalid",
		FetchedAt: 123,
		AICredits: &credits,
		Models:    []model.ModelQuotaInfo{{ID: "model-1", Percentage: 75}},
		Groups:    []model.QuotaGroup{{Family: "synthetic"}},
	}
	if err := s.SaveQuotaSnapshot(want.AccountID, want); err != nil {
		t.Fatal(err)
	}
	got, ok := s.GetQuotaSnapshot(want.AccountID)
	legacy := s.GetQuotas()[want.AccountID]
	if !ok || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(got, legacy) {
		t.Fatalf("GetQuotaSnapshot = %+v, %v; want %+v", got, ok, want)
	}
	// Both APIs share nested data: compare identity without mutating read-only values.
	if got.AICredits != legacy.AICredits || &got.Models[0] != &legacy.Models[0] || &got.Groups[0] != &legacy.Groups[0] {
		t.Fatal("single lookup must preserve GetQuotas shallow-copy semantics")
	}
	got.Email = "local-copy@example.invalid"
	again, _ := s.GetQuotaSnapshot(want.AccountID)
	if again.Email != want.Email {
		t.Fatal("changing a scalar in the returned value changed the store")
	}
	assertMissing("missing")
	assertMissing("")

	// Presence is distinct from the snapshot's zero value, including after reload.
	if err := s.SaveQuotaSnapshot("zero", model.AccountQuotaSnapshot{}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewAccountStore(s.paths)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.GetQuotaSnapshot("zero"); !ok || !reflect.DeepEqual(got, model.AccountQuotaSnapshot{}) {
		t.Fatalf("stored zero snapshot = %+v, %v; want zero, true", got, ok)
	}
	if got, ok := reloaded.GetQuotaSnapshot(want.AccountID); !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("reloaded snapshot = %+v, %v; want %+v", got, ok, want)
	}
}

func TestAccountStore_GetQuotaSnapshotConcurrentSave(t *testing.T) {
	s, err := NewAccountStore(NewAppDataPaths(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	const writers, readers, iterations = 2, 4, 40
	for i := 0; i < writers; i++ {
		id := fmt.Sprintf("account-%d", i)
		if err := s.SaveQuotaSnapshot(id, model.AccountQuotaSnapshot{AccountID: id}); err != nil {
			t.Fatal(err)
		}
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(writer int) {
			defer wg.Done()
			<-start
			id := fmt.Sprintf("account-%d", writer)
			for version := 1; version <= iterations; version++ {
				// Publish fresh nested data; callers never mutate a published snapshot.
				quota := model.AccountQuotaSnapshot{
					AccountID: id,
					FetchedAt: int64(version),
					Models:    []model.ModelQuotaInfo{{Percentage: version}},
				}
				if err := s.SaveQuotaSnapshot(id, quota); err != nil {
					t.Errorf("save quota: %v", err)
					return
				}
			}
		}(i)
	}
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < iterations*10; j++ {
				id := fmt.Sprintf("account-%d", j%writers)
				got, ok := s.GetQuotaSnapshot(id)
				if !ok || got.AccountID != id || (got.FetchedAt != 0 && (len(got.Models) != 1 || got.Models[0].Percentage != int(got.FetchedAt))) {
					t.Errorf("inconsistent quota: %+v, %v", got, ok)
					return
				}
				if _, ok := s.GetQuotaSnapshot("missing"); ok {
					t.Error("missing account found")
					return
				}
			}
		}()
	}
	close(start)
	wg.Wait()
	for i := 0; i < writers; i++ {
		got, ok := s.GetQuotaSnapshot(fmt.Sprintf("account-%d", i))
		if !ok || got.FetchedAt != iterations {
			t.Fatalf("final quota = %+v, %v", got, ok)
		}
	}
}

var quotaLookupBenchmarkSink model.AccountQuotaSnapshot
var quotaLookupBenchmarkFound bool

func BenchmarkAccountStore_QuotaLookup(b *testing.B) {
	for _, count := range []int{1, 100, 1000} {
		b.Run(fmt.Sprintf("accounts=%d", count), func(b *testing.B) {
			s, err := NewAccountStore(NewAppDataPaths(b.TempDir()))
			if err != nil {
				b.Fatal(err)
			}
			// Synthetic in-memory setup excludes persistence and fixture allocation.
			for i := 0; i < count; i++ {
				id := fmt.Sprintf("account-%d", i)
				s.quotas[id] = model.AccountQuotaSnapshot{
					AccountID: id,
					Models:    []model.ModelQuotaInfo{{ID: "synthetic", Percentage: 75}},
				}
			}
			for _, id := range []string{"account-0", "missing"} {
				b.Run(id+"/GetQuotaSnapshot", func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						quotaLookupBenchmarkSink, quotaLookupBenchmarkFound = s.GetQuotaSnapshot(id)
					}
				})
				b.Run(id+"/GetQuotas", func(b *testing.B) {
					b.ReportAllocs()
					b.ResetTimer()
					for i := 0; i < b.N; i++ {
						quotaLookupBenchmarkSink, quotaLookupBenchmarkFound = s.GetQuotas()[id]
					}
				})
			}
		})
	}
}
