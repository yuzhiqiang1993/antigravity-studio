package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 固定日志总量和元数据大小，只改变每个会话的记录数。
func BenchmarkActivityStatistics(b *testing.B) {
	const rows = 8192
	for _, perSession := range []int{64, 1} {
		s, err := NewActivityStore(NewAppDataPaths(b.TempDir()), nil)
		if err != nil {
			b.Fatal(err)
		}
		defer s.Close()
		sessions := rows / perSession
		wantContext := int64(101 + (rows-sessions)%256)
		_, err = s.DB().Exec(`WITH RECURSIVE ids(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM ids WHERE n+1 < ?)
			INSERT INTO activity_logs(id, timestamp, method, path, status_code, duration_ms, model_id, session_id,
				input_tokens, output_tokens, total_tokens, tokens_per_second, speed_metrics_version, extra_metadata_json)
			SELECT 'log-'||n, n, 'POST', '/v1/messages', 200, 1000, 'chat', 's-'||(n%?),
				100, 1+n%256, 101+n%256, 1+(n*79)%256, 5,
				'{"usage_complete":true,"speed_precision":"'||CASE n%2 WHEN 0 THEN 'exact' ELSE 'estimated' END||
				'","context_breakdown":{"messages_tokens":100},"padding":"'||?||'"}' FROM ids`,
			rows, sessions, strings.Repeat("x", 512))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("SessionTokens/rows-%d", perSession), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				stats, err := s.QuerySessionTokenStats()
				got := stats["s-0"]
				if err != nil || len(stats) != sessions || got.ModelCallCount != perSession || got.ContextTokens != wantContext || got.ContextBreakdown == nil {
					b.Fatalf("sessions=%d first=%+v err=%v", len(stats), got, err)
				}
			}
		})
		if perSession != 64 {
			continue
		}
		b.Run("SpeedPercentiles", func(b *testing.B) {
			selection := buildActivityWhere("", "", 0, nil, nil)
			b.ReportAllocs()
			for b.Loop() {
				stats := model.ActivityStatistics{TpsSamples: rows, E2eTpsSamples: rows}
				s.populateActivitySpeedPercentiles(&stats, selection)
				if stats.ExactTpsSamples != rows/2 || stats.EstimatedTpsSamples != rows/2 ||
					stats.ExactP50Tps != 128 || stats.EstimatedP50Tps != 129 || stats.P50E2eTps != 128.5 {
					b.Fatalf("unexpected speed stats: %+v", stats)
				}
			}
		})
	}
}
