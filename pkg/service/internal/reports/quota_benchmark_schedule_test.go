package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service/internal/lifecycle"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/quotaledger"
)

type benchmarkTransport func(*http.Request) (*http.Response, error)

func (fn benchmarkTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func benchmarkResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func benchmarkService(t *testing.T, transport benchmarkTransport) *QuotaValueService {
	t.Helper()
	return NewQuotaValueService(QuotaValueDeps{
		Ledger: quotaledger.NewQuotaCapacityLedgerStore(""), Paths: store.NewAppDataPaths(t.TempDir()),
		Automatic: true, Tasks: &lifecycle.Group{}, HTTPTransport: transport,
		APIBaseURL: func() string { return "https://studio.test" },
	})
}

func enqueueBenchmark(t *testing.T, s *QuotaValueService, hashes ...string) {
	t.Helper()
	if err := s.Ledger.Update(func(file *quotaledger.QuotaCapacityLedgerFile) bool {
		for _, hash := range hashes {
			file.PendingCommunitySamples = append(file.PendingCommunitySamples, quotaledger.QuotaCommunityUploadSample{
				SampleHash: hash, EnqueuedAtMS: s.now().UnixMilli(),
			})
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBenchmarkUploadSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		batches := make(chan int, 8)
		var gets atomic.Int32
		s := benchmarkService(t, func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodGet {
				gets.Add(1)
				return benchmarkResponse(200, `{"schema_version":1}`), nil
			}
			var batch communitySampleUploadRequest
			if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
				t.Error(err)
			}
			batches <- len(batch.Samples)
			return benchmarkResponse(200, fmt.Sprintf(`{"ok":true,"accepted":%d,"duplicates":0,"rejected":0}`, len(batch.Samples))), nil
		})
		enqueueBenchmark(t, s, "startup")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s.StartBenchmarkSync(ctx)
		check := func(after time.Duration, want int) {
			t.Helper()
			synctest.Wait()
			time.Sleep(after)
			synctest.Wait()
			var got int
			select {
			case got = <-batches:
			default:
			}
			if got != want || len(batches) != 0 {
				t.Fatalf("%s 后发送 %d 条，预期 %d 条，额外批次 %d", after, got, want, len(batches))
			}
		}
		check(29*time.Second, 0)
		check(time.Second, 1)
		enqueueBenchmark(t, s, "cooldown")
		s.maybeWakeUploadWorker()
		check(15*time.Minute-time.Second, 0)
		check(time.Second, 1)
		check(16*time.Minute, 0)
		enqueueBenchmark(t, s, "first")
		s.maybeWakeUploadWorker()
		check(20*time.Second, 0)
		enqueueBenchmark(t, s, "second")
		s.maybeWakeUploadWorker()
		check(9*time.Second, 0)
		check(time.Second, 2)
		check(16*time.Minute, 0)
		enqueueBenchmark(t, s, "third", "fourth")
		s.maybeWakeUploadWorker()
		check(time.Second, 0)
		enqueueBenchmark(t, s, "fifth")
		s.maybeWakeUploadWorker()
		check(0, 3)
		check(16*time.Minute, 0)
		enqueueBenchmark(t, s, "fallback") // 漏掉唤醒通知，仍应在 6 小时内补发。
		check(6*time.Hour, 1)
		if gets.Load() != 2 {
			t.Fatalf("后台拉取 %d 次", gets.Load())
		}
		enqueueBenchmark(t, s, "shutdown")
		s.maybeWakeUploadWorker()
		cancel()
		s.Tasks.Wait()
		check(time.Hour, 0)
	})
}

func TestBenchmarkUploadRetryAndReceipt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var posts atomic.Int32
		s := benchmarkService(t, func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodGet {
				return benchmarkResponse(200, `{"schema_version":1}`), nil
			}
			switch posts.Add(1) {
			case 1:
				return nil, errors.New("offline")
			case 2, 3:
				return benchmarkResponse(503, ""), nil
			case 4:
				return benchmarkResponse(200, `{"ok":true,"accepted":1,"duplicates":0,"rejected":0}`), nil
			case 5:
				return benchmarkResponse(200, `invalid`), nil
			case 6:
				resp := benchmarkResponse(429, "")
				resp.Header.Set("Retry-After", "120")
				return resp, nil
			default:
				return benchmarkResponse(200, `{"ok":true,"accepted":1,"duplicates":1,"rejected":1}`), nil
			}
		})
		enqueueBenchmark(t, s, "a", "b", "c")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s.StartBenchmarkSync(ctx)
		for i, delay := range []time.Duration{30 * time.Second, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, time.Hour, 2 * time.Minute} {
			synctest.Wait()
			time.Sleep(delay - time.Second)
			synctest.Wait()
			if int(posts.Load()) != i || s.Ledger.PendingCommunityCount() != 3 {
				t.Fatalf("提前重试或丢失样本，预期已尝试 %d 次，实际 %d 次", i, posts.Load())
			}
			time.Sleep(time.Second)
			synctest.Wait()
			if int(posts.Load()) != i+1 {
				t.Fatalf("等待 %s 后未按时重试，已尝试 %d 次", delay, posts.Load())
			}
			s.maybeWakeUploadWorker()
		}
		if s.Ledger.PendingCommunityCount() != 0 || s.uploadRetryStep != 0 {
			t.Fatal("有效回执应清理已处理的批次并重置退避")
		}
	})
}

func TestBenchmarkSummaryRefreshScopes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var gets atomic.Int32
		s := benchmarkService(t, func(r *http.Request) (*http.Response, error) {
			if gets.Add(1) == 1 {
				resp := benchmarkResponse(200, `{"schema_version":1}`)
				resp.Header.Set("ETag", `"summary"`)
				return resp, nil
			}
			if r.Header.Get("If-None-Match") != `"summary"` {
				t.Error("缓存复查未携带 ETag")
			}
			return benchmarkResponse(304, ""), nil
		})
		ctx := t.Context()
		s.RefreshCommunityForView(ctx)
		time.Sleep(14 * time.Minute)
		s.RefreshCommunityForView(ctx)
		if gets.Load() != 1 {
			t.Fatal("15 分钟内重复拉取")
		}
		time.Sleep(time.Minute)
		_ = s.FetchCommunitySummary(ctx, false)
		if gets.Load() != 1 || s.nextSummaryDelay() != 5*time.Hour+45*time.Minute {
			t.Fatal("后台应等上次拉取满 6 小时再刷新")
		}
		for range 3 {
			go s.RefreshCommunityForView(ctx)
		}
		synctest.Wait()
		if gets.Load() != 2 || s.cachedBenchmark.FetchedAtMs != time.Now().UnixMilli() {
			t.Fatal("并发刷新未合并，或 304 未更新缓存时间")
		}
		s.RefreshSummaryOnDemand(ctx)
		time.Sleep(4 * time.Minute)
		s.RefreshSummaryOnDemand(ctx)
		if gets.Load() != 3 {
			t.Fatal("手动冷却应独立于自动刷新")
		}
		time.Sleep(time.Minute)
		s.RefreshSummaryOnDemand(ctx)
		if gets.Load() != 4 {
			t.Fatal("手动刷新冷却没有在 5 分钟后解除")
		}
	})
}

func TestBenchmarkViewCancellationDoesNotMarkOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		s := benchmarkService(t, func(r *http.Request) (*http.Response, error) {
			if calls.Add(1) == 1 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return benchmarkResponse(200, `{"schema_version":1}`), nil
		})
		ctx, cancel := context.WithCancel(t.Context())
		go s.RefreshCommunityForView(ctx)
		synctest.Wait()
		cancel()
		synctest.Wait()
		if calls.Load() != 1 || s.offlineFallback || !s.lastSummaryFail.IsZero() {
			t.Fatal("离开页面不应触发离线回退或失败冷却")
		}
		s.RefreshCommunityForView(t.Context())
		if calls.Load() != 2 || s.cachedBenchmark == nil {
			t.Fatal("返回页面应立即重试")
		}
	})
}
