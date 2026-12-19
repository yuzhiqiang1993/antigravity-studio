package hud

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func BenchmarkHUDSessionActivityQueries(b *testing.B) {
	activity, err := store.NewActivityStore(store.NewAppDataPaths(b.TempDir()), nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = activity.Close() })
	db := activity.DB()
	var indexSQL []string
	for _, name := range []string{"index_activity_logs_parent_session", "index_activity_logs_subagent_session"} {
		var ddl string
		if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE name = ?`, name).Scan(&ddl); err != nil {
			b.Fatal(err)
		}
		indexSQL = append(indexSQL, ddl)
		if _, err := db.Exec(`DROP INDEX ` + name); err != nil {
			b.Fatal(err)
		}
	}

	tx, err := db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO activity_logs (
		id, timestamp, method, path, status_code, duration_ms, session_id, is_subagent, extra_metadata_json, input_tokens
	) VALUES (?, ?, 'POST', '/v1/messages', 200, 1000, ?, ?, ?, 10)`)
	if err != nil {
		b.Fatal(err)
	}
	defer stmt.Close()
	padding := strings.Repeat("x", 512)
	var childIDs []string
	for i := range 30000 {
		sessionID, parentID, subagent := fmt.Sprintf("unrelated-%d", i), "other-parent", false
		if i < 10 {
			sessionID, parentID = "target", ""
		} else if i < 15 {
			sessionID, parentID, subagent = fmt.Sprintf("child-%d", i), "target", true
		} else if i < 18 {
			sessionID, parentID, subagent = fmt.Sprintf("TARGET::child-%d", i), "", true
		} else if i < 20 {
			sessionID, parentID, subagent = fmt.Sprintf("target::child-%d", i), "target", true
		}
		if subagent {
			childIDs = append(childIDs, sessionID)
		}
		extra := fmt.Sprintf(`{"parent_session_id":%q,"padding":%q}`, parentID, padding)
		if i == 17 {
			extra = "not-json"
		}
		if _, err := stmt.Exec(fmt.Sprintf("log-%d", i), i, sessionID, subagent, extra); err != nil {
			b.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatal(err)
	}

	svc := &Deps{Sessions: session.NewReader(), ActivityStore: activity}
	ctx := context.Background()
	run := func(b *testing.B) {
		b.Run("aggregates", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				agg, ok := queryConversationSessionAggregatesWithPricing(svc.ActivityStore, ctx, "target", nil)
				if !ok || agg.TotalTokens != 170 || agg.RequestCount != 10 {
					b.Fatalf("unexpected aggregate: %+v", agg)
				}
			}
		})
		b.Run("subagents", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var state hudSubagentWorkState
				seen := make(map[string]int, len(childIDs))
				mergeHUDSubagentActivityLogs(svc, ctx, "target", func(id string) *hudSubagentWorkState {
					seen[id]++
					return &state
				})
				if state.activityCount != 10 || state.item.TotalTokens != 100 || len(seen) != len(childIDs) {
					b.Fatalf("unexpected subagent activity: %+v, ids=%v", state, seen)
				}
				for _, id := range childIDs {
					if seen[id] != 1 {
						b.Fatalf("subagent %q returned %d times, want 1", id, seen[id])
					}
				}
			}
		})
	}
	b.Run("unindexed", run)
	for _, ddl := range indexSQL {
		if _, err := db.Exec(ddl); err != nil {
			b.Fatal(err)
		}
	}
	b.Run("indexed", run)
}
