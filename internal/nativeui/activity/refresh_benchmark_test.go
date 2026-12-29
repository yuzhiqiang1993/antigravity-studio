package activity

import (
	"fmt"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 重新构造一页日志，模拟从 SQLite 读取相同值但指针不同的记录。
func activityBenchmarkPage(start int) *model.ActivityPage {
	p := &model.ActivityPage{Items: make([]model.ActivityLog, 50)}
	for j := range p.Items {
		id := j - start
		p.Items[j] = model.ActivityLog{
			ID: fmt.Sprintf("req-%d", id), SessionID: new(fmt.Sprintf("s-%d", id/5)), Timestamp: 1700000000000 - int64(id)*1000,
			Path: "/v1/messages", StatusCode: 200, DurationMs: 1500, ClientSource: new("app"), IsOfficialPassthrough: true,
			RoutedAccountEmail: new("account@example.invalid"), ModelID: new("test-model"), InputTokens: new(420), OutputTokens: new(230),
			ExtraMetadataJSON: new(`{"context_limit_tokens":131072,"usage_complete":true}`),
		}
	}
	return p
}

func BenchmarkActivityRefresh(b *testing.B) {
	for _, scenario := range []string{"Same", "One", "NewHead", "Replace", "Resize"} {
		b.Run(scenario, func(b *testing.B) {
			a, tt := timelineTable()
			defer tt.Close()
			a.data.Set(activityBenchmarkPage(0))
			tt.Advance(time.Second)
			before := tt.Stats().Made
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				i++
				switch scenario {
				case "Same":
					a.data.Set(activityBenchmarkPage(0))
				case "One":
					p := activityBenchmarkPage(0)
					p.Items[0].DurationMs += int64(i)
					a.data.Set(p)
				case "NewHead":
					a.data.Set(activityBenchmarkPage(i))
				case "Replace":
					a.data.Set(activityBenchmarkPage(i * 50))
				case "Resize":
					tt.Resize(1040+float32(i%60), 640)
				}
				tt.Frame()
			}
			b.ReportMetric(float64(tt.Stats().Made-before)/float64(b.N), "nodes/op")
		})
	}
}
