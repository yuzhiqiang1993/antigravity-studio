package usage

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

func registerOfficialIdentityForTest(t testing.TB, models ...model.OfficialCatalogModel) *store.OfficialIdentityRegistry {
	t.Helper()
	reg := store.NewOfficialIdentityRegistry("")
	if len(models) > 0 {
		reg.LearnFromCatalogModels(models)
	}
	return reg
}

func TestUsageModelIdentity(t *testing.T) {
	reg := registerOfficialIdentityForTest(t,
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M417"},
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M418"},
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M419"},
		model.OfficialCatalogModel{CanonicalModelID: "gemini-3.8-flash-tiered", RuntimeModelID: "MODEL_PLACEHOLDER_M322", DisplayName: "Gemini 3.8 Flash"},
	)
	for _, tc := range []struct{ raw, display, id, name string }{
		{"MODEL_PLACEHOLDER_M417", "Gemini Flash Trial", "gemini-4-argon", "Gemini 4 Argon"},
		{"MODEL_PLACEHOLDER_M418", "", "gemini-4-argon", "Gemini 4 Argon"},
		{"model_placeholder_m419", "", "gemini-4-argon", "Gemini 4 Argon"},
		{"models/MODEL_PLACEHOLDER_M417", "", "gemini-4-argon", "Gemini 4 Argon"},
		{"MODEL_PLACEHOLDER_M4170", "Gemini 4 Argon", "MODEL_PLACEHOLDER_M4170", "MODEL_PLACEHOLDER_M4170"},
		{"MODEL_PLACEHOLDER_M500", "Gemini Flash", "MODEL_PLACEHOLDER_M500", "MODEL_PLACEHOLDER_M500"},
		{"MODEL_PLACEHOLDER_M322", "Gemini 3.8 Flash", "gemini-3.8-flash", "Gemini 3.8 Flash"},
		{"", "Gemini 4 Argon", "unknown", "未知模型"},
		{"unknown", "MODEL_PLACEHOLDER_M417", "unknown", "未知模型"},
		{"models/gemini-4-argon-high-tiered", "Gemini Flash Trial", "gemini-4-argon", "Gemini 4 Argon"},
		{"gemini-3.8-flash-high-n", "Trial", "gemini-3.8-flash", "Gemini 3.8 Flash"},
		{"claude-opus-4-6-thinking", "Claude Trial", "claude-opus-4-6", "Claude Opus 4.6"},
		{"gemini-3.8-flash-trial", "Gemini 3.8 Flash", "gemini-3.8-flash-trial", "gemini-3.8-flash-trial"},
		{"gemini-3.8-flash-exp-trial", "", "gemini-3.8-flash-exp-trial", "gemini-3.8-flash-exp-trial"},
		{"vendor/gemini-4-argon-high", "Gemini 4 Argon", "vendor/gemini-4-argon-high", "vendor/gemini-4-argon-high"},
		{"models/custom-high", "GPT-5", "models/custom-high", "models/custom-high"},
		{"custom-thinking", "Claude Opus 4.6", "custom-thinking", "custom-thinking"},
	} {
		t.Run(tc.raw+"/"+tc.display, func(t *testing.T) {
			info := reg.ResolveModelIdentity(tc.raw)
			id, name := info.CanonicalID, info.DisplayName
			if id != tc.id || name != tc.name {
				t.Fatalf("identity = (%q, %q), want (%q, %q)", id, name, tc.id, tc.name)
			}
			again := reg.ResolveModelIdentity(id)
			if id2, name2 := again.CanonicalID, again.DisplayName; id2 != id || name2 != name {
				t.Fatalf("identity is not idempotent: (%q, %q)", id2, name2)
			}
		})
	}
}

func usageTestVarint(number int, value uint64) []byte {
	data := binary.AppendUvarint(nil, uint64(number<<3))
	return binary.AppendUvarint(data, value)
}

func usageTestBytes(number int, value []byte) []byte {
	data := binary.AppendUvarint(nil, uint64(number<<3|model.WireLengthDelim))
	data = binary.AppendUvarint(data, uint64(len(value)))
	return append(data, value...)
}

func usageTestJoin(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func TestUsageProtoPresenceAndInvalidCounts(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fields     []byte
		output     int64
		incomplete bool
	}{
		{"explicit-zero-first", usageTestJoin(usageTestVarint(10, 0), usageTestVarint(3, 5), usageTestVarint(9, 5)), 0, false},
		{"explicit-zero-last", usageTestJoin(usageTestVarint(9, 5), usageTestVarint(3, 5), usageTestVarint(10, 0)), 0, false},
		{"total-output-only", usageTestJoin(usageTestVarint(3, 12), usageTestVarint(9, 5)), 7, false},
		{"response-output", usageTestJoin(usageTestVarint(10, 12), usageTestVarint(9, 5)), 12, false},
		{"reasoning-exceeds-total", usageTestJoin(usageTestVarint(3, 2), usageTestVarint(9, 5)), 0, true},
		{"contradictory-output", usageTestJoin(usageTestVarint(10, 8), usageTestVarint(3, 2)), 8, true},
		{"missing-output", nil, 0, true},
		{"negative-output", usageTestVarint(10, math.MaxUint64), 0, true},
		{"negative-cache", usageTestJoin(usageTestVarint(10, 1), usageTestVarint(5, math.MaxUint64)), 1, true},
		{"wrong-wire-type", usageTestBytes(10, []byte("12")), 0, true},
		{"sum-overflow", usageTestVarint(10, math.MaxInt64), 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := usageTestJoin(usageTestVarint(2, 10), tc.fields)
			fields, err := model.ReadProtoFields(usage)
			if err != nil {
				t.Fatal(err)
			}
			entry := readConversationUsage(fields)
			if entry.Output != tc.output || entry.UsageIncomplete != tc.incomplete {
				t.Fatalf("usage = %+v", entry)
			}
			if entry.TotalTokens < 0 || entry.TotalTokens != entry.Input+entry.Output+entry.CacheRead+entry.CacheWrite+entry.Reasoning {
				t.Fatalf("invalid total: %+v", entry)
			}
			gen := (&UsageRepository{}).decodeGenMetadataRow(0, usageTestGen(usage, "custom-model", "Custom"))
			if !gen.valid || gen.baseEntry.Output != entry.Output || gen.baseEntry.TotalTokens != entry.TotalTokens || gen.baseEntry.UsageIncomplete != entry.UsageIncomplete {
				t.Fatalf("gen_metadata changed usage presence or validity: %+v", gen)
			}
		})
	}
	if entry := readConversationUsage([]model.ProtoField{{Number: 10, WireType: model.WireVarint, Varint: 1}}); !entry.UsageIncomplete {
		t.Fatal("missing input was treated as complete")
	}
}

func TestUsageStrongResponseDedup(t *testing.T) {
	base := ParsedEntry{ResponseID: "response-1", RecordID: "gen:1", ModelID: "unknown", IdentityUncertain: true, UsageIncomplete: true, TimeEstimated: true, Input: 100, TotalTokens: 100}
	better := ParsedEntry{ResponseID: "response-1", RecordID: "gen:2", ModelID: "gemini-4-argon", RawModelID: "MODEL_PLACEHOLDER_M417", Input: 3, Output: 2, TotalTokens: 5}
	conflicted := better
	conflicted.UsageIncomplete, conflicted.UsageConflict = true, true // 100 与 5 是冲突证据，不能因整条选优而消失。
	conflicted.ObservedModelID = better.ModelID
	entries := mergeConversationUsage(t.Context(), []ParsedEntry{base, better}, []ParsedEntry{base, better})
	if len(entries) != 1 || !reflect.DeepEqual(entries[0], conflicted) {
		t.Fatalf("strong duplicates must select one whole record: %+v", entries)
	}
	entries = mergeConversationUsage(t.Context(), nil, []ParsedEntry{base, better, better})
	if len(entries) != 1 || !reflect.DeepEqual(entries[0], conflicted) {
		t.Fatalf("steps-only duplicates: %+v", entries)
	}

	weak1, weak2 := better, better
	weak1.ResponseID, weak1.RecordID = "cli-gen-1", "gen:1"
	weak2.ResponseID, weak2.RecordID = "cli-gen-2", "gen:2"
	entries = mergeConversationUsage(t.Context(), []ParsedEntry{weak1, weak2}, nil)
	if len(entries) != 2 {
		t.Fatalf("identical token/time values swallowed real calls: %+v", entries)
	}
	step := better
	step.ResponseID, step.RecordID = "steps-1", "steps:1"
	entries = mergeConversationUsage(t.Context(), []ParsedEntry{weak1, weak2}, []ParsedEntry{step})
	if len(entries) != 2 || !entries[0].UsageIncomplete || !entries[1].UsageIncomplete {
		t.Fatalf("unlinked tables must use primary source and expose uncertainty: %+v", entries)
	}
	entries = mergeConversationUsage(t.Context(), nil, []ParsedEntry{step, step})
	if len(entries) != 2 || !entries[0].UsageIncomplete {
		t.Fatalf("local IDs must not deduplicate: %+v", entries)
	}
	other := better
	other.ResponseID = "response-2"
	entries = mergeConversationUsage(t.Context(), []ParsedEntry{better}, []ParsedEntry{other, other})
	if len(entries) != 2 || entries[1].UsageIncomplete {
		t.Fatalf("distinct strong IDs are separate calls: %+v", entries)
	}
}

func TestUsageStrongResponseConflictEvidence(t *testing.T) {
	best := ParsedEntry{ResponseID: "response-1", RecordID: "best", ModelID: "gemini-4-argon", RawModelID: "MODEL_PLACEHOLDER_M417", Input: 3, Output: 2, TotalTokens: 5}
	check := func(t *testing.T, observations []ParsedEntry, want ParsedEntry) {
		t.Helper()
		want.UsageConflict, want.IdentityConflict = want.UsageIncomplete, want.IdentityUncertain
		want.ObservedModelID = best.ModelID
		// 同表、跨表及 steps-only 都必须保留相同证据与整条优选记录。
		for split := 0; split <= len(observations); split++ {
			got := mergeConversationUsage(t.Context(), observations[:split], observations[split:])
			if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Fatalf("split %d: got %+v, want %+v", split, got, want)
			}
		}
	}
	t.Run("correct-incomplete-unknown-without-conflict", func(t *testing.T) {
		old := best
		old.RecordID, old.ModelID, old.RawModelID = "old", "unknown", ""
		old.UsageIncomplete, old.IdentityUncertain, old.TimeEstimated = true, true, true
		check(t, []ParsedEntry{old, best, old, best}, best)
	})
	for _, field := range []string{"Input", "Output", "CacheRead", "CacheWrite", "Reasoning", "Unattributed", "TotalTokens"} {
		t.Run("token-"+field, func(t *testing.T) {
			other := best
			other.RecordID = "other"
			count := reflect.ValueOf(&other).Elem().FieldByName(field)
			count.SetInt(count.Int() + 1)
			want := best
			want.UsageIncomplete = true
			check(t, []ParsedEntry{best, other, best}, want)
		})
	}
	t.Run("equal-total-different-dimensions", func(t *testing.T) {
		other := best
		other.Input, other.Unattributed = 2, 1
		want := best
		want.UsageIncomplete = true
		check(t, []ParsedEntry{best, other, best}, want)
	})
	t.Run("conflicts-survive-better-replacement", func(t *testing.T) {
		old, other := best, best
		old.RecordID, old.TimeEstimated = "old", true
		other.RecordID, other.ModelID, other.RawModelID = "other", "gemini-3.8-flash", "MODEL_PLACEHOLDER_M322"
		other.Input, other.TotalTokens, other.TimeEstimated = 4, 6, true
		want := best
		want.UsageIncomplete, want.IdentityUncertain = true, true
		check(t, []ParsedEntry{old, other, best, best}, want)
	})
	t.Run("token-conflict-must-not-demote-winner", func(t *testing.T) {
		other, worse := best, best
		other.Input, other.TotalTokens = 4, 6
		other.RecordID, other.TimeEstimated = "other", true
		worse.RecordID, worse.UsageIncomplete = "worse", true
		want := best
		want.UsageIncomplete = true
		check(t, []ParsedEntry{best, other, worse}, want)
	})
	t.Run("model-conflict-must-not-demote-winner", func(t *testing.T) {
		other, worse := best, best
		other.RecordID, other.ModelID, other.RawModelID = "other", "gemini-3.8-flash", "MODEL_PLACEHOLDER_M322"
		other.TimeEstimated = true
		worse.RecordID, worse.TimeEstimated, worse.RawDisplayName = "worse", true, "Argon"
		want := best
		want.IdentityUncertain = true
		check(t, []ParsedEntry{best, other, worse}, want)
	})
	t.Run("known-model-evidence-from-losing-records", func(t *testing.T) {
		unknown, known, other := best, best, best
		unknown.RecordID, unknown.ModelID, unknown.RawModelID = "unknown", "unknown", ""
		unknown.IdentityUncertain = true
		known.UsageIncomplete = true
		other.UsageIncomplete, other.ModelID = true, "gemini-3.8-flash"
		other.RawModelID = "MODEL_PLACEHOLDER_M322"
		want := best
		want.IdentityUncertain = true
		check(t, []ParsedEntry{unknown, known, other, best}, want)
	})
	t.Run("uncertain-model-is-not-conflict-evidence", func(t *testing.T) {
		other := best
		other.ModelID, other.RawModelID, other.IdentityUncertain = "MODEL_PLACEHOLDER_M500", "MODEL_PLACEHOLDER_M500", true
		check(t, []ParsedEntry{other, best, other}, best)
	})
	t.Run("canonical-alias-is-not-conflict", func(t *testing.T) {
		other := best
		other.RawModelID = "MODEL_PLACEHOLDER_M418"
		check(t, []ParsedEntry{best, other, best}, best)
	})
}

func usageTestDB(t *testing.T, gen, steps [][]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "conversations")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "conversation.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range []string{"CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB)", "CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB)"} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	for i, blob := range gen {
		if _, err := db.Exec("INSERT INTO gen_metadata VALUES (?, ?)", i, blob); err != nil {
			t.Fatal(err)
		}
	}
	for i, blob := range steps {
		if _, err := db.Exec("INSERT INTO steps VALUES (?, ?)", i, blob); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func usageTestGen(usage []byte, model, display string) []byte {
	return usageTestBytes(1, usageTestJoin(usageTestBytes(4, usage), usageTestBytes(19, []byte(model)), usageTestBytes(21, []byte(display))))
}

func TestUsageReaderRawIdentityAndTime(t *testing.T) {
	reg := registerOfficialIdentityForTest(t,
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-low", RuntimeModelID: "MODEL_PLACEHOLDER_M417"},
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-medium", RuntimeModelID: "MODEL_PLACEHOLDER_M418"},
	)
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 0), usageTestVarint(3, 5), usageTestVarint(9, 5))
	path := usageTestDB(t, [][]byte{
		usageTestGen(usage, "MODEL_PLACEHOLDER_M417", "Gemini Flash Trial"),
		usageTestGen(usage, "", "Gemini 3.8 Flash"),
		usageTestGen(usage, "", "Gemini 3.8 Flash"),
		usageTestBytes(1, usageTestBytes(19, []byte("custom-model"))), // 缺失整个 usage。
	}, nil)
	reader := &UsageRepository{sessions: session.NewReader(), identities: reg}
	entries, _, err := reader.ReadConversationEntries(path, "conversation", "cli")
	if err != nil || len(entries) != 4 {
		t.Fatalf("read = %+v, %v", entries, err)
	}
	for i, entry := range entries {
		if !entry.TimeEstimated || entry.Timestamp == "" || entry.RecordID == "" {
			t.Fatalf("missing provenance: %+v", entry)
		}
		if i > 0 && entry.RecordID == entries[i-1].RecordID {
			t.Fatal("record IDs are not row-specific")
		}
	}
	if entries[0].ModelID != "gemini-4-argon" || entries[0].RawModelID != "MODEL_PLACEHOLDER_M417" || entries[0].RawDisplayName != "Gemini Flash Trial" || entries[0].Output != 0 || entries[0].TotalTokens != 15 || entries[0].UsageIncomplete {
		t.Fatalf("raw identity or presence lost: %+v", entries[0])
	}
	if entries[1].ModelID != "unknown" || !entries[1].IdentityUncertain || entries[1].RawModelID != "" {
		t.Fatalf("missing identity inferred from display: %+v", entries[1])
	}
	if !entries[3].UsageIncomplete || entries[3].TotalTokens != 0 {
		t.Fatalf("missing usage silently dropped: %+v", entries[3])
	}

	t.Run("gen metadata timing and runtime identity", func(t *testing.T) {
		createdAt := usageTestJoin(usageTestVarint(1, 1700000000), usageTestVarint(2, 250000000))
		chat := usageTestJoin(
			usageTestBytes(4, usage),
			usageTestBytes(9, usageTestBytes(4, createdAt)),
			usageTestBytes(11, usageTestVarint(2, 400000000)),
			usageTestBytes(12, usageTestVarint(1, 2)),
			usageTestBytes(20, usageTestJoin(
				usageTestBytes(1, []byte("model_enum")),
				usageTestBytes(2, []byte(" MODEL_PLACEHOLDER_M417 ")),
			)),
		)
		row := reader.decodeGenMetadataRow(7, usageTestJoin(usageTestBytes(4, []byte(" step-id ")), usageTestBytes(1, chat)))
		if !row.valid || row.topStepID != "step-id" || row.createdEpoch != 1700000000250 ||
			row.createdISO != time.Unix(1700000000, 250000000).UTC().Format(time.RFC3339Nano) ||
			row.baseEntry.RawModelID != "MODEL_PLACEHOLDER_M417" || row.baseEntry.ModelID != "gemini-4-argon" ||
			row.baseEntry.FirstTokenMs != 400 || row.baseEntry.StreamDurationMs != 2000 {
			t.Fatalf("gen_metadata timing or raw identity lost: %+v, %+v", row, row.baseEntry)
		}
	})

	stepUsage := usageTestJoin(usage, usageTestVarint(1, 1418), usageTestBytes(11, []byte("step-response")))
	step := usageTestJoin(usageTestBytes(9, stepUsage), usageTestBytes(1, usageTestVarint(1, 1700000000)))
	path = usageTestDB(t, nil, [][]byte{step, step, usageTestBytes(9, usage)})
	entries, _, err = reader.ReadConversationEntries(path, "conversation", "ide")
	if err != nil || len(entries) != 2 {
		t.Fatalf("steps read = %+v, %v", entries, err)
	}
	if entries[0].RawModelID != "MODEL_PLACEHOLDER_M418" || entries[0].ModelID != "gemini-4-argon" || entries[0].Output != 0 || entries[0].TimeEstimated || entries[0].UsageIncomplete {
		t.Fatalf("step usage = %+v", entries[0])
	}
	if entries[1].ModelID != "unknown" || !entries[1].IdentityUncertain || !entries[1].TimeEstimated || !entries[1].UsageIncomplete {
		t.Fatalf("unknown step usage = %+v", entries[1])
	}
}

func TestUsageScannerColdRescanAndCacheProvenance(t *testing.T) {
	reg := registerOfficialIdentityForTest(t,
		model.OfficialCatalogModel{CanonicalModelID: "gemini-4-argon-high", RuntimeModelID: "MODEL_PLACEHOLDER_M419"},
	)
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	path := usageTestDB(t, [][]byte{usageTestGen(usage, "MODEL_PLACEHOLDER_M419", "Flash Trial")}, nil)
	paths := store.NewAppDataPaths(t.TempDir())
	// 模拟旧缓存已把原始 Argon 身份丢失并误归 Flash；源存在时冷启动必须重扫。
	oldCache := `{"version":11,"conversations":[{"conversationId":"conversation","appSource":"cli","entries":[{"input":10,"output":2,"epochMillis":1700000000000,"modelObservation":{"canonicalModelId":"gemini-3.8-flash"}}]}]}`
	if err := os.WriteFile(paths.DeepStatsCacheFile(), []byte(oldCache), 0600); err != nil {
		t.Fatal(err)
	}
	repository := NewUsageRepository(session.NewReader(), paths, store.NewPricingCatalogFromJSON([]byte(`{}`)), reg)
	defer repository.Close()
	repository.conversationRoots = []conversationScanRoot{{dir: filepath.Dir(path), appSource: "cli"}}
	if _, _, err := repository.ScanHostConversations(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	var disk UsageDiskCacheFile
	if err := json.Unmarshal(data, &disk); err != nil {
		t.Fatal(err)
	}
	if disk.Version != 13 || len(disk.Conversations) != 1 || len(disk.Conversations[0].Entries) != 1 {
		t.Fatalf("cache = %s", data)
	}
	entry := disk.Conversations[0].Entries[0]
	if entry.RawModelID != "MODEL_PLACEHOLDER_M419" || entry.RawDisplayName != "Flash Trial" || entry.RecordID != "cli:conversation:gen_metadata:0" || entry.TotalTokens != 12 || !entry.TimeEstimated || entry.IdentityUncertain || entry.UsageIncomplete {
		t.Fatalf("cache lost provenance: %+v", entry)
	}
	if entry.ModelObservation == nil || entry.ModelObservation.CanonicalModelID == nil || *entry.ModelObservation.CanonicalModelID != "gemini-4-argon" {
		t.Fatalf("canonical observation = %+v", entry.ModelObservation)
	}
	if repository.cachedEntries[0].RawModelID != entry.RawModelID || repository.cachedEntries[0].RawDisplayName != entry.RawDisplayName {
		t.Fatal("scanner overwrote raw identity")
	}
	// 三个布尔标记与 total 都必须独立持久化，不能从 token 分量或 canonical 身份重建。
	parsed := repository.cachedEntries[0]
	parsed.IdentityUncertain, parsed.UsageIncomplete, parsed.TimeEstimated = true, true, true
	parsed.TotalTokens = 99
	encoded, err := json.Marshal(usageScanRawConversation([]ParsedEntry{parsed}))
	if err != nil {
		t.Fatal(err)
	}
	var raw RawConversation
	if err := json.Unmarshal(encoded, &raw); err != nil {
		t.Fatal(err)
	}
	if got := raw.Entries[0]; !got.IdentityUncertain || !got.UsageIncomplete || !got.TimeEstimated || got.TotalTokens != 99 {
		t.Fatalf("flags/total lost: %+v", got)
	}
}

func TestUsageRequestPricingAndUnifiedQueries(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { activity.Close() })
	pricing := store.NewPricingCatalogFromJSON([]byte(`{
		"gemini-4-argon":{"cost":{"input":1,"output":2,"cache_read":0.1,"tiers":[{"tier":{"size":200000},"input":10}]}},
		"free":{"input":0,"output":0},
		"partial":{"input":1,"output":2}
	}`))
	repo := NewUsageRepository(session.NewReader(), paths, pricing, nil)
	repo.SetDB(activity.DB())
	t.Cleanup(func() { repo.Close() })
	now := time.Now()
	at := now.UnixMilli()
	for _, row := range []struct {
		id, model, source   string
		input, cache, total int64
	}{
		{"a", "gemini-4-argon-high", "ide", 150000, 0, 150000},
		{"b", "gemini-4-argon-low", "ide", 150000, 0, 150000},
		{"c", "free", "cli", 10, 0, 10},
		{"d", "unknown-price", "cli", 20, 0, 20},
		{"e", "partial", "cli", 10, 20, 30},
		{"f", "free", "cli", 0, 0, 5},
	} {
		_, err := activity.DB().Exec(`INSERT INTO activity_logs (id,timestamp,method,path,status_code,duration_ms,session_id,client_source,model_id,input_tokens,output_tokens,cache_read_tokens,total_tokens,extra_metadata_json) VALUES (?,?, 'POST','/v1/chat/completions',200,1,'conversation',?,?,?,0,?,?,?)`,
			row.id, at, row.source, row.model, row.input, row.cache, row.total, `{"usage_semantics_version":1,"usage_complete":true}`)
		if err != nil {
			t.Fatal(err)
		}
	}
	// Legacy precomputed costs must not bypass the same raw aggregation as other ranges.
	if err := os.WriteFile(paths.DeepStatsSummaryFile(), []byte(`{"version":11,"stats":{"todayInput":999999999,"todayCostUsd":999}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"today", "7d"} {
		stats, err := repo.GetUsageStats(kind, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if stats.TotalTokens != 300065 || stats.TotalCalls != 6 || stats.TotalUnattributed != 5 || stats.UnpricedCalls != 3 || stats.UnpricedTokens != 55 || !stats.CostLowerBound {
			t.Fatalf("%s accounting: %+v", kind, stats)
		}
		if math.Abs(stats.EstimatedCostUsd-0.30001) > 1e-10 {
			t.Fatalf("applied tier to aggregate: %v", stats.EstimatedCostUsd)
		}
		var dayTotal int64
		for _, bucket := range stats.DailyBuckets {
			dayTotal += bucket.TotalTokens
			if bucket.TotalTokens != bucket.InputTokens+bucket.OutputTokens+bucket.CacheTokens+bucket.CacheWriteTokens+bucket.ReasoningTokens+bucket.UnattributedTokens {
				t.Fatalf("day token conservation: %+v", bucket)
			}
		}
		if dayTotal != stats.TotalTokens {
			t.Fatalf("day total = %d", dayTotal)
		}
		if stats.ModelBuckets[0].ID != "gemini-4-argon" || stats.ModelBuckets[0].PricingStatus != "complete" || stats.ModelBuckets[0].Calls != 2 {
			t.Fatalf("Argon identity: %+v", stats.ModelBuckets)
		}
	}
	filtered, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{Model: "gemini-4-argon", Sources: []string{"all", "cli"}})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.TotalTokens != 300000 || filtered.TotalCalls != 2 || len(filtered.AvailableModels) != 4 || filtered.CostLowerBound {
		t.Fatalf("canonical filter: %+v", filtered)
	}
	if filtered.PricingRevision != pricing.Revision() {
		t.Fatal("query lost price revision")
	}
	multiFiltered, err := repo.GetUsageStats("7d", nil, &model.UsageFilter{
		Models:  []string{" FREE ", "gemini-4-argon", "free"},
		Sources: []string{"all", "cli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if multiFiltered.TotalTokens != 300015 || multiFiltered.TotalCalls != 4 || len(multiFiltered.ModelBuckets) != 2 || len(multiFiltered.AvailableModels) != 4 {
		t.Fatalf("multi-model filter: %+v", multiFiltered)
	}
}

func mustReconcileUsage(t *testing.T, host, activity []ParsedEntry) ([]ParsedEntry, []ParsedEntry) {
	t.Helper()
	entries, excluded, err := (usageWork{ctx: t.Context()}).reconcileUsageEntries(host, activity)
	if err != nil {
		t.Fatal(err)
	}
	return entries, excluded
}

func TestUsageObservationReconciliation(t *testing.T) {
	base := ParsedEntry{RecordID: "host:1", ResponseID: "resp-1", ConversationID: "conversation", AppSource: "ide", ModelID: "gemini-4-argon", RawModelID: "gemini-4-argon-high", EpochMillis: 1000, Input: 10, TotalTokens: 10}
	duplicate := base
	duplicate.RecordID = "activity:1"
	retry := duplicate
	retry.RecordID, retry.ResponseID = "activity:2", "resp-2"
	entries, excluded := mustReconcileUsage(t, []ParsedEntry{base}, []ParsedEntry{duplicate, retry})
	if len(entries) != 2 || len(excluded) != 0 {
		t.Fatalf("strong dedup/retry: %+v, %+v", entries, excluded)
	}
	conflict := duplicate
	conflict.Input, conflict.TotalTokens = 20, 20
	entries, _ = mustReconcileUsage(t, []ParsedEntry{base}, []ParsedEntry{conflict})
	if len(entries) != 1 || !entries[0].UsageIncomplete || entries[0].Input != 10 {
		t.Fatalf("conflict must not sum snapshots: %+v", entries)
	}
	weak := base
	weak.ResponseID = "cli-gen-0"
	entries, excluded = mustReconcileUsage(t, []ParsedEntry{weak}, []ParsedEntry{duplicate})
	if len(entries) != 1 || len(excluded) != 1 {
		t.Fatalf("strong log with weak host still ambiguous: %+v, %+v", entries, excluded)
	}
	weakLog := duplicate
	weakLog.ResponseID = ""
	entries, excluded = mustReconcileUsage(t, []ParsedEntry{base}, []ParsedEntry{weakLog})
	if len(entries) != 1 || len(excluded) != 1 {
		t.Fatalf("weak overlap: %+v, %+v", entries, excluded)
	}
	pricing := store.NewPricingCatalogFromJSON([]byte(`{"gemini-4-argon":{"input":1}}`))
	stats, aggregateErr := (&UsageRepository{}).aggregateUsageEntries(usageWork{ctx: t.Context()}, entries, excluded, 0, 2000, time.UTC, "custom", nil, pricing.Snapshot(), 7.25)
	if aggregateErr != nil {
		t.Fatal(aggregateErr)
	}
	if stats.TotalTokens != 10 || stats.ExcludedTokens != 10 || stats.TotalCalls != 1 || stats.ExcludedCalls != 1 || !stats.CostLowerBound {
		t.Fatalf("excluded added to totals: %+v", stats)
	}
	other := duplicate
	other.ConversationID = "other"
	entries, _ = mustReconcileUsage(t, []ParsedEntry{base}, []ParsedEntry{other})
	if len(entries) != 2 {
		t.Fatal("response IDs from different conversations collided")
	}
}

func TestUsageConflictCacheReconciliation(t *testing.T) {
	for _, scenario := range []string{"tokens", "identity", "both", "correctable-missing"} {
		t.Run(scenario, func(t *testing.T) {
			repo, db, pricing, custom, at := usageQueryTestRepository(t)
			a := ParsedEntry{RecordID: "host:a", ResponseID: "response", ConversationID: "log-session", AppSource: "ide", ModelID: "m", RawModelID: "m", EpochMillis: at, Input: 10, TotalTokens: 10}
			b := a
			b.RecordID, b.TimeEstimated = "host:b", true
			if scenario == "tokens" || scenario == "both" {
				b.Input, b.TotalTokens = 20, 20
			}
			if scenario == "identity" || scenario == "both" {
				b.ModelID, b.RawModelID = "other", "other"
			}
			if scenario == "correctable-missing" {
				a.ModelID, a.RawModelID = "unknown", ""
				a.IdentityUncertain, a.UsageIncomplete = true, true
				b = a
			}
			host := mergeConversationUsage(t.Context(), []ParsedEntry{a}, []ParsedEntry{b})
			wantUsageConflict := scenario == "tokens" || scenario == "both"
			wantIdentityConflict := scenario == "identity" || scenario == "both"
			if len(host) != 1 || host[0].UsageConflict != wantUsageConflict || host[0].IdentityConflict != wantIdentityConflict {
				t.Fatalf("host conflict evidence: %+v", host)
			}
			cache := UsageDiskCacheFile{Version: usageDiskCacheVersion, Conversations: []RawConversation{usageScanRawConversation(host)}}
			data, err := json.Marshal(cache)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte(`"usageConflict"`)) != wantUsageConflict || bytes.Contains(data, []byte(`"identityConflict"`)) != wantIdentityConflict {
				t.Fatalf("optional conflict JSON fields: %s", data)
			}
			if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), data, 0600); err != nil {
				t.Fatal(err)
			}
			loaded, loadErr := repo.loadDiskCacheEntries(usageWork{ctx: t.Context()})
			if loadErr != nil || len(loaded) != 1 || loaded[0].UsageIncomplete != host[0].UsageIncomplete || loaded[0].IdentityUncertain != host[0].IdentityUncertain || loaded[0].UsageConflict != wantUsageConflict || loaded[0].IdentityConflict != wantIdentityConflict {
				t.Fatalf("cache round trip: %+v, %v", loaded, loadErr)
			}
			usageQueryTestInsert(t, db, "log", at, 10)
			if _, err := db.Exec(`UPDATE activity_logs SET extra_metadata_json = '{"response_id":"response","usage_semantics_version":1,"usage_complete":true}'`); err != nil {
				t.Fatal(err)
			}
			stats, err := repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
			if err != nil {
				t.Fatal(err)
			}
			uncertain := int64(1)
			if scenario == "correctable-missing" {
				uncertain = 0
			}
			unpriced, cost := int64(0), 0.00001
			if wantIdentityConflict {
				// 确定模型冲突无法安全选定计价身份，现有汇总不为它估价。
				unpriced, cost = 1, 0
			}
			if stats.TotalCalls != 1 || stats.TotalTokens != 10 || stats.UncertainCalls != uncertain || stats.CostLowerBound != (uncertain > 0) || stats.UnpricedCalls != unpriced {
				t.Fatalf("conflict lost or missing observation not corrected: %+v", stats)
			}
			assertPricingAmount(t, stats.EstimatedCostUsd, cost)
		})
	}
}

func TestUsageLosingKnownModelSurvivesCacheAndLog(t *testing.T) {
	for _, tc := range []struct {
		name, logModel string
		conflict       bool
	}{{"different-model", "gemini-4-argon", true}, {"same-model", "gemini-3.8-flash", false}} {
		t.Run(tc.name, func(t *testing.T) {
			repo, db, _, custom, at := usageQueryTestRepository(t)
			pricing := store.NewPricingCatalogFromJSON([]byte(`{"gemini-3.8-flash":{"input":1},"gemini-4-argon":{"input":2}}`))
			unknown := ParsedEntry{RecordID: "host:a", ResponseID: "response", ConversationID: "log-session", AppSource: "ide", ModelID: "unknown", IdentityUncertain: true, EpochMillis: at, Input: 10, TotalTokens: 10}
			gemini := unknown
			gemini.RecordID, gemini.ModelID, gemini.RawModelID = "host:b", "gemini-3.8-flash", "gemini-3.8-flash"
			gemini.IdentityUncertain, gemini.UsageIncomplete = false, true
			host := mergeConversationUsage(t.Context(), []ParsedEntry{unknown, gemini}, nil)
			if len(host) != 1 || host[0].RecordID != "host:a" || host[0].IdentityConflict || host[0].UsageConflict || host[0].UsageIncomplete || host[0].ObservedModelID != gemini.ModelID {
				t.Fatalf("host winner or evidence: %+v", host)
			}
			cache := UsageDiskCacheFile{Version: usageDiskCacheVersion, Conversations: []RawConversation{usageScanRawConversation(host)}}
			data, err := json.Marshal(cache)
			if err != nil {
				t.Fatal(err)
			}
			var encoded UsageDiskCacheFile
			if err := json.Unmarshal(data, &encoded); err != nil || encoded.Conversations[0].Entries[0].ObservedModelID != gemini.ModelID {
				t.Fatalf("serialized model evidence: %s, %v", data, err)
			}
			if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), data, 0600); err != nil {
				t.Fatal(err)
			}
			loaded, loadErr := repo.loadDiskCacheEntries(usageWork{ctx: t.Context()})
			if loadErr != nil || len(loaded) != 1 || loaded[0].ObservedModelID != gemini.ModelID || loaded[0].ModelID != "unknown" {
				t.Fatalf("cache reload: %+v, %v", loaded, loadErr)
			}
			usageQueryTestInsert(t, db, "log", at, 10)
			if _, err := db.Exec(`UPDATE activity_logs SET model_id = ?, extra_metadata_json = '{"response_id":"response","usage_semantics_version":1,"usage_complete":true}'`, tc.logModel); err != nil {
				t.Fatal(err)
			}
			stats, err := repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
			if err != nil {
				t.Fatal(err)
			}
			var uncertain, unpriced int64
			cost := 0.00001
			if tc.conflict {
				uncertain, unpriced, cost = 1, 1, 0
			}
			if stats.TotalCalls != 1 || stats.TotalTokens != 10 || stats.UncertainCalls != uncertain || stats.CostLowerBound != tc.conflict || stats.UnpricedCalls != unpriced || len(stats.ModelBuckets) != 1 || stats.ModelBuckets[0].ID != tc.logModel {
				t.Fatalf("lost known model evidence or rewrote winning model: %+v", stats)
			}
			assertPricingAmount(t, stats.EstimatedCostUsd, cost)
		})
	}
}

func TestUsageV12ConflictCacheRescan(t *testing.T) {
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 0), usageTestBytes(11, []byte("response")))
	other := usageTestJoin(usageTestVarint(2, 20), usageTestVarint(10, 0), usageTestBytes(11, []byte("response")))
	path := usageTestDB(t, [][]byte{usageTestGen(usage, "m", ""), usageTestGen(other, "other", "")}, nil)
	paths := store.NewAppDataPaths(t.TempDir())
	old := []byte(`{"version":12,"conversations":[{"conversationId":"conversation","appSource":"cli","entries":[{"responseId":"response","rawModelId":"m","input":10,"totalTokens":10,"epochMillis":1000}]}]}`)
	if err := os.WriteFile(paths.DeepStatsCacheFile(), old, 0600); err != nil {
		t.Fatal(err)
	}
	repo := NewUsageRepository(session.NewReader(), paths, store.NewPricingCatalogFromJSON([]byte(`{}`)), nil)
	defer repo.Close()
	repo.conversationRoots = []conversationScanRoot{{dir: filepath.Dir(path), appSource: "cli"}}
	if _, _, err := repo.ScanHostConversations(); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(paths.DeepStatsCacheFile() + ".v12.bak")
	if err != nil || !bytes.Equal(backup, old) {
		t.Fatalf("v12 backup: %s, %v", backup, err)
	}
	data, err := os.ReadFile(paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	var disk UsageDiskCacheFile
	if err := json.Unmarshal(data, &disk); err != nil {
		t.Fatal(err)
	}
	if disk.Version != 13 || len(disk.Conversations) != 1 || len(disk.Conversations[0].Entries) != 1 {
		t.Fatalf("rebuilt cache: %s", data)
	}
	entry := disk.Conversations[0].Entries[0]
	if !entry.UsageConflict || !entry.IdentityConflict || !entry.UsageIncomplete || !entry.IdentityUncertain || entry.Input != 10 {
		t.Fatalf("rescan did not recover conflict evidence: %+v", entry)
	}
}

func TestUsageReconciliationConflictEvidence(t *testing.T) {
	best := ParsedEntry{RecordID: "best", ResponseID: "response", ConversationID: "conversation", AppSource: "ide", ModelID: "m", RawModelID: "m", Input: 10, TotalTokens: 10}
	for _, scenario := range []string{"tokens", "identity", "both", "unattributed", "losing-model-evidence"} {
		t.Run(scenario, func(t *testing.T) {
			old, other, worse := best, best, best
			old.RecordID, old.TimeEstimated = "old", true
			other.RecordID, other.TimeEstimated = "other", true
			worse.RecordID, worse.TimeEstimated = "worse", true
			want := best
			if scenario == "tokens" || scenario == "both" {
				other.Input, other.TotalTokens = 20, 20
				want.UsageIncomplete = true
			}
			if scenario == "identity" || scenario == "both" {
				other.ModelID, other.RawModelID = "other", "other"
				want.IdentityUncertain = true
			}
			if scenario == "unattributed" {
				other.Unattributed = 1
				want.UsageIncomplete = true
			}
			if scenario == "losing-model-evidence" {
				old.ModelID, old.RawModelID, old.IdentityUncertain = "unknown", "", true
				other.UsageIncomplete, worse.UsageIncomplete = true, true
				worse.ModelID, worse.RawModelID = "other", "other"
				want.IdentityUncertain = true
			}
			want.UsageConflict, want.IdentityConflict = want.UsageIncomplete, want.IdentityUncertain
			want.ObservedModelID = best.ModelID
			// 最后一个低质量副本不能靠已附加的冲突标记击败 best，也不再提供新冲突。
			last := best
			last.RecordID, last.TimeEstimated = "last", true
			entries, excluded := mustReconcileUsage(t, []ParsedEntry{old}, []ParsedEntry{other, worse, best, last})
			if len(entries) != 1 || len(excluded) != 0 || !reflect.DeepEqual(entries[0], want) {
				t.Fatalf("cumulative evidence/whole winner: %+v, excluded %+v, want %+v", entries, excluded, want)
			}
		})
	}
}

func TestUsageHoursAndDSTConserveTotals(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, kind string
		start, end time.Time
		location   *time.Location
		want       int
	}{
		{"rolling", "24h", time.Date(2026, 10, 22, 17, 30, 0, 0, time.UTC), time.Date(2026, 10, 23, 17, 30, 0, 0, time.UTC), time.UTC, 25},
		{"fall-back", "today", time.Date(2026, 11, 1, 0, 0, 0, 0, newYork), time.Date(2026, 11, 1, 23, 59, 59, 0, newYork), newYork, 25},
		{"spring-forward", "today", time.Date(2026, 3, 8, 0, 0, 0, 0, newYork), time.Date(2026, 3, 8, 23, 59, 59, 0, newYork), newYork, 23},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var entries []ParsedEntry
			for at := tc.start; !at.After(tc.end); at = at.Add(time.Hour) {
				entries = append(entries, ParsedEntry{ModelID: "m", EpochMillis: at.UnixMilli(), Input: 1, TotalTokens: 1})
			}
			stats, aggregateErr := (&UsageRepository{}).aggregateUsageEntries(usageWork{ctx: t.Context()}, entries, nil, tc.start.UnixMilli(), tc.end.UnixMilli(), tc.location, tc.kind, nil, store.NewPricingCatalogFromJSON(nil), 7.25)
			if aggregateErr != nil {
				t.Fatal(aggregateErr)
			}
			var total int64
			seen := map[string]bool{}
			for _, bucket := range stats.DailyBuckets {
				if seen[bucket.Date] {
					t.Fatalf("duplicate bucket %q", bucket.Date)
				}
				seen[bucket.Date] = true
				total += bucket.TotalTokens
			}
			if len(stats.DailyBuckets) != tc.want || total != int64(len(entries)) || total != stats.TotalTokens {
				t.Fatalf("hour conservation: buckets=%d total=%d stats=%d", len(stats.DailyBuckets), total, stats.TotalTokens)
			}
		})
	}
}

func pricingTestCatalog(t *testing.T, raw string) *store.PricingCatalog {
	t.Helper()
	if _, err := store.ValidatePricingJSON([]byte(raw)); err != nil {
		t.Fatal(err)
	}
	return store.NewPricingCatalogFromJSON([]byte(raw))
}

func assertPricingAmount(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-want) > 1e-10*math.Max(1, math.Abs(want)) {
		t.Fatalf("amount = %.12g, want %.12g", got, want)
	}
}

func TestUsageLegacyCacheAndReadFailure(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	cache := `{"version":11,"conversations":[{"conversationId":"old","appSource":"cli","entries":[{"input":10,"epochMillis":1700000000000,"modelObservation":{"canonical_model_id":"gemini-3.8-flash"}}]}]}`
	if err := os.WriteFile(paths.DeepStatsCacheFile(), []byte(cache), 0600); err != nil {
		t.Fatal(err)
	}
	repo := NewUsageRepository(session.NewReader(), paths, store.NewPricingCatalogFromJSON([]byte(`{"gemini-3.8-flash":{"input":1}}`)), nil)
	entries, loadErr := repo.loadDiskCacheEntries(usageWork{ctx: t.Context()})
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if len(entries) != 1 || !entries[0].IdentityUncertain || entries[0].ModelID != "unresolved:gemini-3.8-flash" {
		t.Fatalf("legacy identity fabricated: %+v", entries)
	}
	stats, aggregateErr := (&UsageRepository{}).aggregateUsageEntries(usageWork{ctx: t.Context()}, entries, nil, 1699999999999, 1700000000001, time.UTC, "custom", nil, repo.pricingCatalog.Snapshot(), 7.25)
	if aggregateErr != nil {
		t.Fatal(aggregateErr)
	}
	if stats.UnpricedCalls != 1 || stats.EstimatedCostUsd != 0 || stats.UncertainCalls != 1 {
		t.Fatalf("legacy silently repriced: %+v", stats)
	}
	if err := os.WriteFile(paths.DeepStatsCacheFile(), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	repo.conversationRoots = []conversationScanRoot{}
	if _, _, err := repo.ScanHostConversations(); err == nil {
		t.Fatal("corrupt cache silently overwritten")
	}
	data, err := os.ReadFile(paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "broken" {
		t.Fatal("scanner overwrote failed cache")
	}
}

func usageQueryTestRepository(t testing.TB) (*UsageRepository, *sql.DB, *store.PricingCatalog, *model.CustomDateRange, int64) {
	t.Helper()
	paths := store.NewAppDataPaths(t.TempDir())
	activity, err := store.NewActivityStore(paths, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = activity.Close() })
	pricing := store.NewPricingCatalogFromJSON([]byte(`{"m":{"input":1,"output":2,"tiers":[{"threshold_tokens":200000,"input":10}]}}`)).Snapshot()
	repo := NewUsageRepository(session.NewReader(), paths, pricing, nil)
	// Explicitly isolated, missing roots preserve synthetic committed host data.
	repo.conversationRoots = []conversationScanRoot{{filepath.Join(paths.RootDir(), "no-host"), "cli"}}
	repo.SetDB(activity.DB())
	t.Cleanup(func() { _ = repo.Close() })
	day := time.Now().AddDate(0, 0, -2)
	at := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	custom := &model.CustomDateRange{StartDate: at.Format("2006-01-02"), EndDate: at.Format("2006-01-02")}
	return repo, activity.DB(), pricing, custom, at.UnixMilli()
}

func usageQueryTestInsert(t testing.TB, db *sql.DB, id string, at, input int64) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO activity_logs
		(id,timestamp,method,path,status_code,duration_ms,session_id,client_source,model_id,input_tokens,output_tokens,cache_read_tokens,total_tokens,extra_metadata_json)
		VALUES (?,?,'POST','/generate',200,1,'log-session','ide','m',?,0,0,?, '{"usage_semantics_version":1,"usage_complete":true}')`, id, at, input, input)
	if err != nil {
		t.Fatal(err)
	}
}

func TestUsageQueryCacheHistoryPricingForce(t *testing.T) {
	repo, db, pricing, custom, at := usageQueryTestRepository(t)
	usageQueryTestInsert(t, db, "one", at, 150000)
	usageQueryTestInsert(t, db, "two", at, 150000)
	filter := &model.UsageFilter{Sources: []string{"Antigravity IDE", "cli", "ide"}, Model: " M "}
	query := func(p *store.PricingCatalog, force bool) *model.UsageStats {
		t.Helper()
		stats, err := repo.QueryUsageStatsWithPricing("custom", custom, filter, p, force)
		if err != nil {
			t.Fatal(err)
		}
		return stats
	}
	first := query(pricing, false)
	if first.TotalCalls != 2 || math.Abs(first.EstimatedCostUsd-0.3) > 1e-10 {
		t.Fatalf("per-request tiers changed: %+v", first)
	}
	first.ModelBuckets[0].ID = "caller mutation"
	*first.PromptCacheHitRatio = 1
	usageQueryTestInsert(t, db, "late", at, 150000)
	usageQueryTestInsert(t, db, "today", time.Now().UnixMilli(), 10)
	repo.queryMu.Lock()
	repo.query.lastScan = time.Now().Add(-2 * usageScanInterval)
	lastScan := repo.query.lastScan
	repo.queryMu.Unlock()
	filter = &model.UsageFilter{Sources: []string{"CLI", "ide"}, Models: []string{"m"}}
	hit := query(pricing, false)
	if hit.TotalCalls != 2 || hit.ModelBuckets[0].ID != "m" || *hit.PromptCacheHitRatio != 0 || repo.query.lastScan != lastScan {
		t.Fatalf("history/normalized key/owned response did not hit: %+v", hit)
	}
	if err := os.WriteFile(repo.paths.ExchangeRateCacheFile(), []byte(`{"usdToCny":8.5}`), 0600); err != nil {
		t.Fatal(err)
	}
	if hit := query(pricing, false); hit.CnyRate != 8.5 || hit.TotalCalls != 2 {
		t.Fatalf("FX should update without recomputing history: %+v", hit)
	}
	// A second key must also be removed when the price revision changes.
	if _, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	newPricing := store.NewPricingCatalogFromJSON([]byte(`{"m":{"input":2,"output":2}}`)).Snapshot()
	if got := query(newPricing, false); got.TotalCalls != 3 || math.Abs(got.EstimatedCostUsd-0.9) > 1e-10 || len(repo.query.entries) != 1 {
		t.Fatalf("price revision did not invalidate all summaries: %+v", got)
	}
	usageQueryTestInsert(t, db, "later", at, 150000)
	lastScan = repo.query.lastScan
	if got := query(newPricing, true); got.TotalCalls != 4 || !repo.query.lastScan.After(lastScan) {
		t.Fatalf("force did not scan/recompute: %+v", got)
	}
	usageQueryTestInsert(t, db, "strong", at, 150000)
	if got, err := repo.GetUsageStatsWithPricing("custom", custom, filter, pricing); err != nil || got.TotalCalls != 5 {
		t.Fatalf("legacy strong query reused summary: %+v, %v", got, err)
	}
	usageQueryTestInsert(t, db, "strong-default", at, 150000)
	if got, err := repo.GetUsageStats("custom", custom, filter); err != nil || got.TotalCalls != 6 {
		t.Fatalf("legacy default query reused summary: %+v, %v", got, err)
	}
	query(pricing, false)
	if _, err := db.Exec("DROP TABLE activity_logs"); err != nil {
		t.Fatal(err)
	}
	for _, force := range []bool{true, false} {
		if got, err := repo.QueryUsageStatsWithPricing("custom", custom, filter, pricing, force); got != nil || err == nil || len(repo.query.entries) != 0 {
			t.Fatalf("failed query returned/cached old success: %+v, %v", got, err)
		}
	}
}

func TestUsageQueryCacheTTLAndCalendar(t *testing.T) {
	if usageModelFilterKey("İ") == usageModelFilterKey("i") || usageModelFilterKey("Σ") != usageModelFilterKey("ς") {
		t.Fatal("model key disagrees with EqualFold filtering")
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, loc)
	lastScan := now.Add(-55 * time.Second)
	if expiry := usageQueryExpiry(now, lastScan, usageHistoricalTTL); expiry != lastScan.Add(usageHistoricalTTL) {
		t.Fatal("reused scan extended historical staleness beyond five minutes")
	}
	if expiry := usageQueryExpiry(now, lastScan, usageDynamicTTL); expiry != lastScan.Add(usageScanInterval) {
		t.Fatal("dynamic summary hid the next due scan")
	}
	key := func(kind string, custom *model.CustomDateRange, at time.Time) (string, time.Duration) {
		start, end, valid := store.UsageTimeRange(kind, custom, at)
		if !valid {
			t.Fatal("invalid test range")
		}
		return usageQueryKey(kind, custom, nil, "price", at, start, end)
	}
	for _, tc := range []struct {
		kind   string
		custom *model.CustomDateRange
		ttl    time.Duration
	}{
		{"custom", &model.CustomDateRange{StartDate: "2026-10-18", EndDate: "2026-10-19"}, usageHistoricalTTL},
		{"custom", &model.CustomDateRange{StartDate: "2026-10-19", EndDate: "2026-10-20"}, usageDynamicTTL},
		{"custom", &model.CustomDateRange{StartDate: "2026-10-19", EndDate: "2026-10-20T00:00:00-04:00"}, usageDynamicTTL},
		{"custom", &model.CustomDateRange{StartDate: "2026-10-18", EndDate: "2026-10-19", FollowNow: true}, usageDynamicTTL},
		{"custom", &model.CustomDateRange{StartDate: "2026-10-18"}, usageDynamicTTL},
		{"today", nil, usageDynamicTTL}, {"24h", nil, usageDynamicTTL}, {"7d", nil, usageDynamicTTL},
	} {
		first, ttl := key(tc.kind, tc.custom, now)
		next, _ := key(tc.kind, tc.custom, now.Add(time.Millisecond))
		if ttl != tc.ttl || first != next {
			t.Fatalf("unstable key/TTL: %s %+v %v", tc.kind, tc.custom, ttl)
		}
	}
	before := time.Date(2026, 10, 20, 23, 59, 59, 0, loc)
	first, _ := key("24h", nil, before)
	second, _ := key("24h", nil, before.Add(2*time.Second))
	if first == second {
		t.Fatal("local midnight did not change rolling key")
	}
	// Fall-back repeats 01:30 on the same local date, with a different offset.
	before, _ = time.Parse(time.RFC3339, "2026-11-01T05:30:00Z")
	first, _ = key("24h", nil, before.In(loc))
	second, _ = key("24h", nil, before.Add(time.Hour).In(loc))
	if first == second {
		t.Fatal("DST offset did not change rolling key")
	}
	first, _ = key("7d", nil, now)
	second, _ = key("7d", nil, now.In(time.FixedZone("other-zone", -4*3600)))
	if first == second {
		t.Fatal("zone identity did not change key")
	}

	for _, kind := range []string{"custom", "24h"} {
		t.Run(kind, func(t *testing.T) {
			repo, db, pricing, custom, at := usageQueryTestRepository(t)
			if kind != "custom" {
				at = time.Now().Add(-time.Minute).UnixMilli()
			}
			usageQueryTestInsert(t, db, "one", at, 10)
			first, err := repo.QueryUsageStatsWithPricing(kind, custom, nil, pricing, false)
			if err != nil || first.TotalCalls != 1 {
				t.Fatalf("first: %+v, %v", first, err)
			}
			usageQueryTestInsert(t, db, "late", at, 20)
			hit, err := repo.QueryUsageStatsWithPricing(kind, custom, nil, pricing, false)
			if err != nil || hit.TotalCalls != 1 {
				t.Fatalf("hit: %+v, %v", hit, err)
			}
			repo.queryMu.Lock()
			repo.query.entries[0].expires = time.Now().Add(-time.Nanosecond)
			lastScan := repo.query.lastScan
			repo.queryMu.Unlock()
			fresh, err := repo.QueryUsageStatsWithPricing(kind, custom, nil, pricing, false)
			if err != nil || fresh.TotalCalls != 2 || repo.query.lastScan != lastScan {
				t.Fatalf("TTL miss must reload logs without early scan: %+v, %v", fresh, err)
			}
		})
	}
}

func TestUsageQueryCacheCommittedFileAndScanInterval(t *testing.T) {
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	path := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
	repo, _, pricing, _, _ := usageQueryTestRepository(t)
	repo.conversationRoots = []conversationScanRoot{{filepath.Dir(path), "cli"}}
	query := func(filters *model.UsageFilter, force bool) *model.UsageStats {
		t.Helper()
		stats, err := repo.QueryUsageStatsWithPricing("7d", nil, filters, pricing, force)
		if err != nil {
			t.Fatal(err)
		}
		return stats
	}
	if got := query(nil, false); got.TotalCalls != 1 || len(repo.scannedMtimes) != 1 {
		t.Fatalf("first query did not scan: %+v", got)
	}
	// A cold repository with the same disk cache must restore scannedMtimes and
	// skip reparsing unchanged conversation databases without rewriting the file.
	firstCacheInfo, err := os.Stat(repo.paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	coldRepo := NewUsageRepository(session.NewReader(), repo.paths, pricing, nil)
	defer coldRepo.Close()
	coldRepo.conversationRoots = repo.conversationRoots
	if count, tokens, err := coldRepo.ScanHostConversations(); err != nil || count != 1 || tokens != 0 || len(coldRepo.scannedMtimes) != 1 {
		t.Fatalf("cold scan did not reuse persisted mtimes: count=%d tokens=%d mtimes=%d err=%v", count, tokens, len(coldRepo.scannedMtimes), err)
	}
	afterColdInfo, err := os.Stat(repo.paths.DeepStatsCacheFile())
	if err != nil || !sameUsageCacheFile(firstCacheInfo, afterColdInfo) {
		t.Fatal("cold scan rewrote unchanged disk cache")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	add := func(idx int) {
		t.Helper()
		if _, err := db.Exec("INSERT INTO gen_metadata VALUES (?, ?)", idx, usageTestGen(usage, "m", "m")); err != nil {
			t.Fatal(err)
		}
	}
	add(1)
	if got := query(&model.UsageFilter{Model: "m"}, false); got.TotalCalls != 1 {
		t.Fatalf("ordinary miss scanned before interval: %+v", got)
	}
	if got := query(nil, true); got.TotalCalls != 2 {
		t.Fatalf("force skipped changed conversation: %+v", got)
	}
	// A same-size, same-mtime atomic replacement must invalidate summaries AND
	// the raw cache; it is still a new committed file identity.
	cachePath := repo.paths.DeepStatsCacheFile()
	info, err := os.Stat(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.ReplaceAll(data, []byte(`"input":10`), []byte(`"input":20`))
	data = bytes.ReplaceAll(data, []byte(`"totalTokens":12`), []byte(`"totalTokens":22`))
	if err := store.WriteFileAtomically(cachePath, data, true); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(cachePath, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := query(nil, false); got.TotalTokens != 44 {
		t.Fatalf("committed replacement was not loaded: %+v", got)
	}
	checkpoint := repo.scannedMtimes[path]
	repo.queryMu.Lock()
	repo.query.rawUsed = time.Now().Add(-usageRawIdle)
	generation := repo.query.generation
	repo.queryMu.Unlock()
	repo.runUsageCleanup(generation)
	if repo.cachedEntries != nil || repo.scannedMtimes[path] != checkpoint {
		t.Fatal("raw eviction lost checkpoints or retained details")
	}
	if got := query(&model.UsageFilter{Sources: []string{"cli"}}, false); got.TotalTokens != 44 || repo.cachedEntries == nil {
		t.Fatalf("miss did not reload committed data after idle release: %+v", got)
	}
	if _, _, err := repo.ScanHostConversations(); err != nil {
		t.Fatal(err)
	}
	if got := query(nil, false); got.TotalTokens != 44 {
		t.Fatalf("idle release caused unchanged host databases to be reparsed: %+v", got)
	}
	add(2)
	repo.queryMu.Lock()
	repo.query.lastScan = time.Now().Add(-usageScanInterval)
	repo.queryMu.Unlock()
	if got := query(&model.UsageFilter{Sources: []string{"cli", "ide"}}, false); got.TotalCalls != 3 || got.TotalTokens != 36 {
		t.Fatalf("due miss did not rescan: %+v", got)
	}
	if err := os.WriteFile(cachePath, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, true); stats != nil || err == nil || len(repo.query.entries) != 0 || !repo.query.lastScan.IsZero() {
		t.Fatalf("failed force retained success: %+v, %v", stats, err)
	}
}

func TestUsageQueryCacheDeletedFileRebuild(t *testing.T) {
	for _, evictRaw := range []bool{false, true} {
		for _, failRead := range []bool{false, true} {
			t.Run(fmt.Sprintf("evicted=%t/readFailure=%t", evictRaw, failRead), func(t *testing.T) {
				repo, db, pricing, custom, at := usageQueryTestRepository(t)
				usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
				path := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
				repo.conversationRoots = []conversationScanRoot{{filepath.Dir(path), "cli"}}
				source, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				stamp := time.UnixMilli(at)
				if err := os.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
				usageQueryTestInsert(t, db, "log", at, 7)
				query := func() (*model.UsageStats, error) {
					return repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false)
				}
				if stats, err := query(); err != nil || stats.TotalCalls != 2 || stats.TotalTokens != 19 {
					t.Fatalf("warm-up: %+v, %v", stats, err)
				}
				repo.queryMu.Lock()
				lastScan := repo.query.lastScan
				if evictRaw {
					repo.query.rawUsed = time.Now().Add(-usageRawIdle)
					repo.expireUsageIdleLocked(time.Now())
				}
				repo.queryMu.Unlock()
				if err := os.Remove(repo.paths.DeepStatsCacheFile()); err != nil {
					t.Fatal(err)
				}
				if failRead {
					if err := os.WriteFile(path, []byte("broken database"), 0600); err != nil {
						t.Fatal(err)
					}
					// A second ordinary query must retry too, not accept the partial
					// disk snapshot or fall back to activity-only history for five minutes.
					for i := 0; i < 2; i++ {
						stats, err := query()
						if err == nil || stats != nil || !strings.Contains(err.Error(), path) || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
							t.Fatalf("failed rebuild returned/cached success: %+v, %v", stats, err)
						}
					}
					if err := os.WriteFile(path, source, 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Chtimes(path, stamp, stamp); err != nil {
						t.Fatal(err)
					}
				}
				stats, err := query()
				if err != nil || stats.TotalCalls != 2 || stats.TotalTokens != 19 || !repo.query.lastScan.After(lastScan) {
					t.Fatalf("deleted cache was not rebuilt immediately: %+v, %v", stats, err)
				}
				if _, err := os.Stat(repo.paths.DeepStatsCacheFile()); err != nil {
					t.Fatalf("successful rebuild did not restore disk cache: %v", err)
				}
				usageQueryTestInsert(t, db, "late", at, 5)
				if stats, err := query(); err != nil || stats.TotalTokens != 19 {
					t.Fatalf("rebuilt complete result was not cached: %+v, %v", stats, err)
				}
			})
		}
	}
}

func TestUsageScannerPartialFailureCommitsAndRetries(t *testing.T) {
	repo, _, pricing, _, _ := usageQueryTestRepository(t)
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	failedPath := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
	dir := filepath.Dir(failedPath)
	repo.conversationRoots = []conversationScanRoot{{dir, "cli"}}
	source, err := os.ReadFile(failedPath)
	if err != nil {
		t.Fatal(err)
	}
	goodPath := filepath.Join(dir, "healthy.db")
	if err := os.WriteFile(goodPath, source, 0600); err != nil {
		t.Fatal(err)
	}
	if stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false); err != nil || stats.TotalCalls != 2 {
		t.Fatalf("warm-up: %+v, %v", stats, err)
	}
	oldCheckpoint := repo.scannedMtimes[failedPath]
	db, err := sql.Open("sqlite", goodPath)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := db.Exec("INSERT INTO gen_metadata VALUES (1, ?)", usageTestGen(usage, "m", "m"))
	closeErr := db.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().Add(-time.Minute)
	if err := os.Chtimes(goodPath, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failedPath, []byte("broken database"), 0600); err != nil {
		t.Fatal(err)
	}
	// ENOTDIR is deterministic even when tests run with privileges that bypass
	// permission bits; a missing (uninstalled) root is tested after repair below.
	badRoot := filepath.Join(repo.paths.RootDir(), "not-a-directory")
	if err := os.WriteFile(badRoot, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	repo.conversationRoots = append(repo.conversationRoots, conversationScanRoot{badRoot, "ide"})
	count, tokens, err := repo.ScanHostConversations()
	var pathErr *os.PathError
	if err == nil || !strings.Contains(err.Error(), failedPath) || !strings.Contains(err.Error(), badRoot) || !errors.As(err, &pathErr) {
		t.Fatalf("partial scan lost underlying errors: %v", err)
	}
	if count != 2 || tokens != 36 || len(repo.cachedEntries) != 3 || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
		t.Fatalf("partial commit was not published or was marked fresh: count=%d tokens=%d", count, tokens)
	}
	if repo.scannedMtimes[failedPath] != oldCheckpoint || repo.scannedMtimes[goodPath] != conversationChangeSignatureWithInfo(goodPath, nil) {
		t.Fatal("failed target advanced checkpoint or successful target lost checkpoint")
	}
	data, err := os.ReadFile(repo.paths.DeepStatsCacheFile())
	if err != nil {
		t.Fatal(err)
	}
	var committed UsageDiskCacheFile
	if err := json.Unmarshal(data, &committed); err != nil {
		t.Fatal(err)
	}
	lengths := map[string]int{}
	for _, conv := range committed.Conversations {
		lengths[conv.ConversationID] = len(conv.Entries)
	}
	if lengths["conversation"] != 1 || lengths["healthy"] != 2 || committed.UpdatedAt != repo.diskCacheUpdatedAt {
		t.Fatalf("disk and memory did not publish the same partial commit: %+v", committed)
	}
	for _, force := range []bool{false, true} {
		stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, force)
		if err == nil || stats != nil || !strings.Contains(err.Error(), failedPath) || !strings.Contains(err.Error(), badRoot) || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
			t.Fatalf("query accepted partial refresh (force=%t): %+v, %v", force, stats, err)
		}
	}
	if stats, err := repo.GetUsageStatsWithPricing("7d", nil, nil, pricing); err == nil || stats != nil {
		t.Fatalf("strong query swallowed partial scan error: %+v, %v", stats, err)
	}
	if err := os.Remove(badRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failedPath, source, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(failedPath, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false)
	if err != nil || stats.TotalCalls != 3 || stats.TotalTokens != 36 || repo.query.lastScan.IsZero() || len(repo.query.entries) != 1 {
		t.Fatalf("repaired scan / missing optional root did not recover: %+v, %v", stats, err)
	}
	// Discovery errors must also survive the all-unchanged fast path.
	if err := os.WriteFile(badRoot, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.ScanHostConversations(); err == nil || !strings.Contains(err.Error(), badRoot) || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
		t.Fatalf("unchanged scan hid discovery failure: %v", err)
	}
}

func TestUsageScannerEmptyPlaceholderLifecycle(t *testing.T) {
	for _, emptyWAL := range []bool{false, true} {
		t.Run(fmt.Sprintf("emptyWAL=%t", emptyWAL), func(t *testing.T) {
			repo, _, pricing, _, _ := usageQueryTestRepository(t)
			usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
			validPath := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
			data, err := os.ReadFile(validPath)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(validPath)
			placeholder := filepath.Join(dir, "uninitialized.db")
			if err := os.WriteFile(placeholder, nil, 0600); err != nil {
				t.Fatal(err)
			}
			if emptyWAL {
				if err := os.WriteFile(placeholder+"-wal", nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			repo.conversationRoots = []conversationScanRoot{{dir, "cli"}}
			for _, force := range []bool{false, true} {
				stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, force)
				if err != nil || stats.TotalCalls != 1 || stats.TotalTokens != 12 {
					t.Fatalf("new empty placeholder blocked usage: %+v, %v", stats, err)
				}
				if _, exists := repo.scannedMtimes[placeholder]; exists {
					t.Fatal("uninitialized placeholder acquired a success checkpoint")
				}
			}
			if err := os.WriteFile(placeholder, data, 0600); err != nil {
				t.Fatal(err)
			}
			stamp := time.Now().Add(-time.Minute)
			if err := os.Chtimes(placeholder, stamp, stamp); err != nil {
				t.Fatal(err)
			}
			stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, true)
			if err != nil || stats.TotalCalls != 2 || stats.TotalTokens != 24 {
				t.Fatalf("initialized placeholder was not discovered: %+v, %v", stats, err)
			}
			checkpoint, exists := repo.scannedMtimes[placeholder]
			if !exists {
				t.Fatal("initialized conversation has no checkpoint")
			}
			if err := os.WriteFile(placeholder, nil, 0600); err != nil {
				t.Fatal(err)
			}
			stats, err = repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, true)
			if err == nil || stats != nil || !strings.Contains(err.Error(), placeholder) || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
				t.Fatalf("known conversation truncation was hidden: %+v, %v", stats, err)
			}
			if len(repo.cachedEntries) != 2 || repo.scannedMtimes[placeholder] != checkpoint {
				t.Fatal("failed known conversation lost old records or advanced checkpoint")
			}
		})
	}
}

func TestUsageScannerEmptyPlaceholderRejectsAmbiguousFiles(t *testing.T) {
	for _, failure := range []string{"nonempty-wal", "wal-stat", "db-stat", "db-permission", "wal-permission", "nonzero-corrupt"} {
		t.Run(failure, func(t *testing.T) {
			repo, _, pricing, _, _ := usageQueryTestRepository(t)
			dir := t.TempDir()
			path := filepath.Join(dir, "placeholder.db")
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			switch failure {
			case "nonempty-wal":
				// Do not attempt to classify nonempty WAL bytes as disposable.
				if err := os.WriteFile(path+"-wal", []byte("possibly committed frames"), 0600); err != nil {
					t.Fatal(err)
				}
			case "db-stat", "wal-stat":
				target := path + "-wal"
				if failure == "db-stat" {
					target = path
					if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Symlink(target, target); err != nil {
					t.Fatal(err)
				}
			case "db-permission", "wal-permission":
				target := path
				if failure == "wal-permission" {
					target += "-wal"
					if err := os.WriteFile(target, nil, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Chmod(target, 0); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(target, 0600) })
				if file, err := os.Open(target); err == nil {
					_ = file.Close()
					t.Skip("current user bypasses file read permissions")
				} else if !os.IsPermission(err) {
					t.Fatal(err)
				}
			case "nonzero-corrupt":
				if err := os.WriteFile(path, []byte("broken database"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			repo.conversationRoots = []conversationScanRoot{{dir, "cli"}}
			stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false)
			if err == nil || stats != nil || !repo.query.lastScan.IsZero() || len(repo.query.entries) != 0 {
				t.Fatalf("ambiguous/failed target was skipped: %+v, %v", stats, err)
			}
			if _, exists := repo.scannedMtimes[path]; exists {
				t.Fatal("failed target acquired a checkpoint")
			}
			if strings.HasSuffix(failure, "stat") || strings.HasSuffix(failure, "permission") {
				if _, ok := errors.AsType[*os.PathError](err); !ok {
					t.Fatalf("underlying filesystem error was lost: %v", err)
				}
			}
		})
	}
}

func TestUsageQueryCacheLimitsIdleAndClose(t *testing.T) {
	repo, _, pricing, custom, _ := usageQueryTestRepository(t)
	stats := emptyUsageStats(7.25, pricing.Revision())
	repo.queryMu.Lock()
	now := time.Now()
	repo.query.used = now
	for i := 0; i < usageQueryMaxEntries; i++ {
		repo.storeUsageQueryLocked(fmt.Sprint(i), stats, now.Add(usageHistoricalTTL))
	}
	repo.query.sequence++
	repo.query.entries[0].used = repo.query.sequence
	repo.storeUsageQueryLocked("new", stats, now.Add(usageHistoricalTTL))
	if len(repo.query.entries) != usageQueryMaxEntries {
		t.Error("entry bound not enforced")
	}
	for _, entry := range repo.query.entries {
		if entry.key == "1" {
			t.Error("LRU did not evict oldest unused entry")
		}
	}
	repo.clearUsageQueriesLocked()
	stats.ModelBuckets = []model.UsageModelBucket{{ID: "large", DisplayName: strings.Repeat("x", 300<<10)}}
	for i := 0; i < usageQueryMaxEntries; i++ {
		repo.storeUsageQueryLocked(fmt.Sprint(i), stats, now.Add(usageHistoricalTTL))
		if repo.query.bytes > usageQueryMaxBytes {
			t.Error("byte budget exceeded")
		}
	}
	if len(repo.query.entries) >= usageQueryMaxEntries {
		t.Error("byte budget did not evict entries")
	}
	count, size := len(repo.query.entries), repo.query.bytes
	stats.ModelBuckets[0].DisplayName = strings.Repeat("x", usageQueryMaxBytes)
	repo.storeUsageQueryLocked("oversize", stats, now.Add(usageHistoricalTTL))
	if len(repo.query.entries) != count || repo.query.bytes != size {
		t.Error("oversized summary admitted/evicted valid entries")
	}
	repo.cachedEntries = []ParsedEntry{{RecordID: "raw"}}
	repo.scannedMtimes = map[string]int64{"checkpoint": 123}
	repo.query.rawUsed = now.Add(-usageRawIdle)
	repo.scheduleUsageCleanupLocked()
	generation := repo.query.generation
	repo.queryMu.Unlock()
	repo.runUsageCleanup(generation)
	repo.queryMu.Lock()
	if repo.cachedEntries != nil || repo.scannedMtimes["checkpoint"] != 123 || len(repo.query.entries) != count {
		t.Error("raw cleanup affected summaries/checkpoints")
	}
	repo.query.used = now.Add(-usageSummaryIdle)
	generation = repo.query.generation
	repo.queryMu.Unlock()
	repo.runUsageCleanup(generation - 1)
	repo.queryMu.Lock()
	if len(repo.query.entries) != count {
		t.Error("stale timer generation cleaned current state")
	}
	repo.queryMu.Unlock()
	repo.runUsageCleanup(generation)
	repo.queryMu.Lock()
	if repo.query.entries != nil || repo.query.bytes != 0 || repo.query.timer != nil {
		t.Error("summary idle cleanup retained memory/timer")
	}
	repo.queryMu.Unlock()
	if err := repo.Close(); err != nil {
		t.Fatal(err)
	}
	repo.runUsageCleanup(generation)
	repo.queryMu.Lock()
	repo.scheduleUsageCleanupLocked()
	if repo.query.timer != nil {
		t.Error("closed repository restarted timer")
	}
	repo.queryMu.Unlock()
	if _, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false); !errors.Is(err, errUsageRepositoryClosed) {
		t.Fatalf("query after close: %v", err)
	}
	if _, err := repo.GetUsageStats("today", nil, nil); !errors.Is(err, errUsageRepositoryClosed) {
		t.Fatalf("strong query after close: %v", err)
	}
	if _, _, err := repo.ScanHostConversations(); !errors.Is(err, errUsageRepositoryClosed) {
		t.Fatalf("scan after close: %v", err)
	}
}

func TestUsageQueryCacheConcurrentScanQueryClose(t *testing.T) {
	repo, db, pricing, custom, at := usageQueryTestRepository(t)
	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	path := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
	repo.conversationRoots = []conversationScanRoot{{filepath.Dir(path), "cli"}}
	usageQueryTestInsert(t, db, "one", at, 10)
	if _, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false); err != nil {
		t.Fatal(err)
	}
	repo.queryMu.Lock()
	generation := repo.query.generation
	repo.queryMu.Unlock()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			var err error
			switch i % 4 {
			case 0:
				_, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, i%8 == 0)
			case 1:
				_, _, err = repo.ScanHostConversations()
			case 2:
				repo.runUsageCleanup(generation)
			case 3:
				err = repo.Close()
			}
			if err != nil && !errors.Is(err, errUsageRepositoryClosed) {
				t.Errorf("concurrent operation: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	repo.queryMu.Lock()
	defer repo.queryMu.Unlock()
	if !repo.query.closed || repo.query.timer != nil || repo.cachedEntries != nil || len(repo.query.entries) != 0 {
		t.Fatal("Close did not leave terminal, released state")
	}
}

func TestUsageCrossDayReconciliation(t *testing.T) {
	for _, scenario := range []string{"host-after-log", "host-before-log", "logs-only"} {
		t.Run(scenario, func(t *testing.T) {
			repo, db, pricing, _, at := usageQueryTestRepository(t)
			boundary := time.UnixMilli(at).UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
			logAt, hostAt := boundary.Add(-time.Second).UnixMilli(), boundary.Add(time.Second).UnixMilli()
			if scenario == "host-before-log" {
				logAt, hostAt = hostAt, logAt
			}
			if scenario != "logs-only" {
				cache := UsageDiskCacheFile{Version: usageDiskCacheVersion, Conversations: []RawConversation{{
					ConversationID: "log-session", AppSource: "ide", Entries: []RawEntry{{
						ResponseID: "response", RecordID: "host", RawModelID: "m", EpochMillis: hostAt,
						Input: 10, TotalTokens: 10, TimeEstimated: true,
					}},
				}}}
				data, err := json.Marshal(cache)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			usageQueryTestInsert(t, db, "log", logAt, 20)
			if scenario == "logs-only" {
				usageQueryTestInsert(t, db, "duplicate", hostAt, 20)
			}
			if _, err := db.Exec(`UPDATE activity_logs SET extra_metadata_json = '{"response_id":"response","usage_semantics_version":1,"usage_complete":true}'`); err != nil {
				t.Fatal(err)
			}
			query := func(start, end time.Time) *model.UsageStats {
				t.Helper()
				stats, err := repo.GetUsageStatsWithPricing("custom", &model.CustomDateRange{
					StartDate: start.Format(time.RFC3339Nano), EndDate: end.Format(time.RFC3339Nano),
				}, nil, pricing)
				if err != nil {
					t.Fatal(err)
				}
				return stats
			}
			start, end := boundary.Add(-24*time.Hour), boundary.Add(24*time.Hour-time.Millisecond)
			whole := query(start, end)
			left, right := query(start, boundary.Add(-time.Millisecond)), query(boundary, end)
			if whole.TotalCalls != 1 || whole.TotalTokens != 20 || left.TotalCalls+right.TotalCalls != whole.TotalCalls || left.TotalTokens+right.TotalTokens != whole.TotalTokens {
				t.Fatalf("cross-day accounting: whole=%+v left=%+v right=%+v", whole, left, right)
			}
			assertPricingAmount(t, left.EstimatedCostUsd+right.EstimatedCostUsd, whole.EstimatedCostUsd)
			if scenario == "host-before-log" && left.TotalCalls != 0 || scenario != "host-before-log" && right.TotalCalls != 0 {
				t.Fatal("query boundary changed the winning observation's date")
			}
		})
	}
}

func TestUsageCurrentPricingAliasesOverrideRecordedKey(t *testing.T) {
	repo, db, _, custom, at := usageQueryTestRepository(t)
	usageQueryTestInsert(t, db, "recorded", at, 1000000)
	if _, err := db.Exec(`UPDATE activity_logs SET extra_metadata_json = '{"pricing_key":"vendor/old","usage_semantics_version":1,"usage_complete":true}'`); err != nil {
		t.Fatal(err)
	}
	pricing := pricingTestCatalog(t, `{"vendor/old":{"input":1},"vendor/new":{"input":3},"other/m":{"input":9}}`)
	for _, tc := range []struct {
		alias string
		cost  float64
	}{{"vendor/old", 1}, {"vendor/new", 3}, {"missing", 0}} {
		if err := pricing.Configure("", map[string][]string{"m": {tc.alias}}); err != nil {
			t.Fatal(err)
		}
		stats, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
		if err != nil {
			t.Fatal(err)
		}
		assertPricingAmount(t, stats.EstimatedCostUsd, tc.cost)
		if stats.CostLowerBound != (tc.cost == 0) {
			t.Fatalf("missing current alias reused a recorded price: %+v", stats)
		}
	}
	// A saved foreign price key or global alias cannot escape the executed BYOK namespace.
	if _, err := db.Exec(`UPDATE activity_logs SET model_identity_json = '{"provider_config_id":"actual","provider_model_id":"m","canonical_model_id":"m"}'`); err != nil {
		t.Fatal(err)
	}
	if err := pricing.Configure("", map[string][]string{"m": {"other/m"}}); err != nil {
		t.Fatal(err)
	}
	stats, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), true)
	if err != nil || stats.EstimatedCostUsd != 0 || !stats.CostLowerBound {
		t.Fatalf("BYOK crossed provider boundary: %+v, %v", stats, err)
	}
	if err := pricing.Configure("", map[string][]string{"actual/m": {"vendor/new"}}); err != nil {
		t.Fatal(err)
	}
	stats, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
	if err != nil {
		t.Fatal(err)
	}
	assertPricingAmount(t, stats.EstimatedCostUsd, 3)
}

func TestUsageBrainTranscriptDiscoveryAndMultiRangeSwitch(t *testing.T) {
	paths := store.NewAppDataPaths(t.TempDir())
	repo := NewUsageRepository(session.NewReader(), paths, pricingTestCatalog(t, `{"gemini-3-flash":{"input":1,"output":2}}`), nil)
	t.Cleanup(func() { _ = repo.Close() })

	hostRoot := filepath.Join(t.TempDir(), "antigravity")
	convDir := filepath.Join(hostRoot, "conversations")
	if err := os.MkdirAll(convDir, 0755); err != nil {
		t.Fatal(err)
	}
	repo.conversationRoots = []conversationScanRoot{{dir: convDir, appSource: "standalone"}}

	now := time.Now()
	todayTs := now.UTC().Format(time.RFC3339Nano)
	threeDaysAgoTs := now.AddDate(0, 0, -3).UTC().Format(time.RFC3339Nano)
	tenDaysAgoTs := now.AddDate(0, 0, -10).UTC().Format(time.RFC3339Nano)
	twentyDaysAgoTs := now.AddDate(0, 0, -20).UTC().Format(time.RFC3339Nano)

	// 1) Brain-only conversation (no .db in conversations/, e.g. IDE / VS Code .pb + transcript.jsonl)
	convo1 := "11111111-1111-4111-8111-111111111111"
	logsDir1 := filepath.Join(hostRoot, "brain", convo1, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir1, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostRoot, "brain", convo1, "custom-meta.json"), []byte(`{"title":"IDE Session","hostClient":"vscode"}`), 0600); err != nil {
		t.Fatal(err)
	}
	transcript1 := strings.Join([]string{
		fmt.Sprintf(`{"created_at":%q,"metadata":{"model":"gemini-3-flash","usage":{"response_id":"resp-today","input_tokens":100,"output_tokens":50,"total_tokens":150}}}`, todayTs),
		fmt.Sprintf(`{"created_at":%q,"metadata":{"model":"gemini-3-flash","usage":{"response_id":"resp-3d","input_tokens":200,"output_tokens":100,"total_tokens":300}}}`, threeDaysAgoTs),
		fmt.Sprintf(`{"created_at":%q,"metadata":{"model":"gemini-3-flash","usage":{"response_id":"resp-10d","input_tokens":400,"output_tokens":200,"total_tokens":600}}}`, tenDaysAgoTs),
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(logsDir1, "transcript.jsonl"), []byte(transcript1), 0600); err != nil {
		t.Fatal(err)
	}

	// 2) Corrupt/unreadable .db in conversations/ backed by a valid sibling brain/<id> transcript
	convo2 := "22222222-2222-4222-8222-222222222222"
	if err := os.WriteFile(filepath.Join(convDir, convo2+".db"), []byte("corrupt-sqlite-header"), 0600); err != nil {
		t.Fatal(err)
	}
	logsDir2 := filepath.Join(hostRoot, "brain", convo2, ".system_generated", "logs")
	if err := os.MkdirAll(logsDir2, 0755); err != nil {
		t.Fatal(err)
	}
	transcript2 := fmt.Sprintf(`{"created_at":%q,"usage":{"response_id":"resp-20d","model":"gemini-3-flash","input_tokens":800,"output_tokens":200,"total_tokens":1000}}`+"\n", twentyDaysAgoTs)
	if err := os.WriteFile(filepath.Join(logsDir2, "transcript.jsonl"), []byte(transcript2), 0600); err != nil {
		t.Fatal(err)
	}

	assertRange := func(kind string, custom *model.CustomDateRange, wantCalls, wantTokens int64, minBuckets int) {
		t.Helper()
		stats, err := repo.QueryUsageStatsWithPricing(kind, custom, nil, repo.pricingCatalog, false)
		if err != nil {
			t.Fatalf("QueryUsageStatsWithPricing(%s) failed: %v", kind, err)
		}
		if stats.TotalCalls != wantCalls || stats.TotalTokens != wantTokens {
			t.Fatalf("range %s: got calls=%d tokens=%d, want calls=%d tokens=%d", kind, stats.TotalCalls, stats.TotalTokens, wantCalls, wantTokens)
		}
		if len(stats.DailyBuckets) < minBuckets {
			t.Fatalf("range %s: got %d buckets, want >= %d", kind, len(stats.DailyBuckets), minBuckets)
		}
	}

	assertRange("today", nil, 1, 150, 24)
	assertRange("1d", nil, 1, 150, 24)
	assertRange("7d", nil, 2, 450, 7)
	assertRange("14d", nil, 3, 1050, 14)
	assertRange("30d", nil, 4, 2050, 30)
	assertRange("custom", &model.CustomDateRange{
		StartDate: now.AddDate(0, 0, -25).Format("2006-01-02"),
		EndDate:   now.AddDate(0, 0, -15).Format("2006-01-02"),
	}, 1, 1000, 10)
}

func BenchmarkUsageQueryCache(b *testing.B) {
	for _, cached := range []bool{false, true} {
		name := "strong"
		if cached {
			name = "hit"
		}
		b.Run(name, func(b *testing.B) {
			repo, db, pricing, custom, at := usageQueryTestRepository(b)
			usageQueryTestInsert(b, db, "log", at, 150000)
			raw := RawConversation{ConversationID: "synthetic-host", AppSource: "cli"}
			for i := 0; i < 256; i++ {
				raw.Entries = append(raw.Entries, RawEntry{RecordID: fmt.Sprint(i), ResponseID: fmt.Sprint(i), RawModelID: "m", Input: 150000, TotalTokens: 150000, EpochMillis: at})
			}
			data, err := json.Marshal(UsageDiskCacheFile{Version: usageDiskCacheVersion, Conversations: []RawConversation{raw}})
			if err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), data, 0600); err != nil {
				b.Fatal(err)
			}
			query := func() (*model.UsageStats, error) {
				if cached {
					return repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing, false)
				}
				return repo.GetUsageStatsWithPricing("custom", custom, nil, pricing)
			}
			if stats, err := query(); err != nil || stats.TotalCalls != 257 {
				b.Fatalf("warm-up: %+v, %v", stats, err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := query(); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
		})
	}
}

func TestUsageFilterZeroTokenPlaceholders(t *testing.T) {
	at := time.Now().UnixMilli()
	entries := []ParsedEntry{
		{
			RecordID:       "host:valid",
			ResponseID:     "resp-1",
			ConversationID: "conv-1",
			AppSource:      "ide",
			ModelID:        "gemini-3.8-flash",
			RawModelID:     "gemini-3.8-flash",
			DisplayName:    "Gemini 3.8 Flash",
			EpochMillis:    at,
			Input:          80,
			Output:         20,
			TotalTokens:    100,
		},
		{
			RecordID:          "host:dirty-placeholder",
			ResponseID:        "resp-dirty",
			ConversationID:    "conv-2",
			AppSource:         "standalone",
			ModelID:           "MODEL_PLACEHOLDER_M821",
			RawModelID:        "MODEL_PLACEHOLDER_M821",
			DisplayName:       "MODEL_PLACEHOLDER_M821",
			IdentityUncertain: true,
			UsageIncomplete:   true,
			EpochMillis:       at,
			Input:             0,
			Output:            0,
			TotalTokens:       0,
		},
		{
			RecordID:          "host:dirty-unknown",
			ResponseID:        "resp-unknown",
			ConversationID:    "conv-3",
			AppSource:         "standalone",
			ModelID:           "unknown",
			RawModelID:        "unknown",
			DisplayName:       "未知模型",
			IdentityUncertain: true,
			UsageIncomplete:   true,
			EpochMillis:       at,
			Input:             0,
			Output:            0,
			TotalTokens:       0,
		},
	}

	stats, aggregateErr := (&UsageRepository{}).aggregateUsageEntries(usageWork{ctx: t.Context()}, entries, nil, at-1000, at+1000, time.UTC, "today", nil, store.NewPricingCatalogFromJSON(nil), 7.25)
	if aggregateErr != nil {
		t.Fatal(aggregateErr)
	}
	if stats.TotalCalls != 1 || stats.TotalTokens != 100 {
		t.Fatalf("expected 1 call and 100 tokens, got calls=%d tokens=%d", stats.TotalCalls, stats.TotalTokens)
	}
	if len(stats.ModelBuckets) != 1 || stats.ModelBuckets[0].ID != "gemini-3.8-flash" {
		t.Fatalf("expected only gemini-3.8-flash in ModelBuckets, got: %+v", stats.ModelBuckets)
	}
	if len(stats.AvailableModels) != 1 || stats.AvailableModels[0].ID != "gemini-3.8-flash" {
		t.Fatalf("expected only gemini-3.8-flash in AvailableModels, got: %+v", stats.AvailableModels)
	}
}

func TestUsageRepositoryTrimMemory(t *testing.T) {
	// 验证 nil 安全
	(*UsageRepository)(nil).TrimMemory()

	usage := usageTestJoin(usageTestVarint(2, 10), usageTestVarint(10, 2))
	path := usageTestDB(t, [][]byte{usageTestGen(usage, "m", "m")}, nil)
	repo, _, pricing, _, _ := usageQueryTestRepository(t)
	repo.conversationRoots = []conversationScanRoot{{filepath.Dir(path), "cli"}}

	stats, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false)
	if err != nil || stats.TotalCalls != 1 {
		t.Fatalf("query failed: stats=%+v err=%v", stats, err)
	}

	repo.mu.RLock()
	hasCachedEntries := len(repo.cachedEntries) > 0
	repo.mu.RUnlock()
	if !hasCachedEntries {
		t.Fatal("expected cachedEntries to be populated after query")
	}

	repo.queryMu.Lock()
	hasQueryEntries := len(repo.query.entries) > 0
	scannedMtimesCount := len(repo.scannedMtimes)
	repo.queryMu.Unlock()
	if !hasQueryEntries {
		t.Fatal("expected query.entries to be populated after query")
	}
	if scannedMtimesCount != 1 {
		t.Fatalf("expected 1 scannedMtime, got %d", scannedMtimesCount)
	}

	// 执行 TrimMemory
	repo.TrimMemory()

	repo.mu.RLock()
	cachedNil := repo.cachedEntries == nil
	repo.mu.RUnlock()
	if !cachedNil {
		t.Fatal("expected cachedEntries to be nil after TrimMemory")
	}

	repo.queryMu.Lock()
	queryEmpty := len(repo.query.entries) == 0
	scannedMtimesKept := len(repo.scannedMtimes) == 1
	rawUsedZero := repo.query.rawUsed.IsZero()
	usedZero := repo.query.used.IsZero()
	repo.queryMu.Unlock()

	if !queryEmpty {
		t.Fatal("expected query.entries to be cleared after TrimMemory")
	}
	if !scannedMtimesKept {
		t.Fatal("expected scannedMtimes to be preserved across TrimMemory")
	}
	if !rawUsedZero || !usedZero {
		t.Fatal("expected rawUsed and used timestamps to be reset")
	}

	// 内存修剪后，后续查询仍能正常返回正确统计结果
	statsAfter, err := repo.QueryUsageStatsWithPricing("7d", nil, nil, pricing, false)
	if err != nil || statsAfter.TotalCalls != 1 {
		t.Fatalf("query after trim failed: stats=%+v err=%v", statsAfter, err)
	}
}

func TestGenMetadataIncrementalAndLatencyFields(t *testing.T) {
	reader := &UsageRepository{sessions: session.NewReader()}

	usage1 := usageTestJoin(usageTestVarint(2, 100), usageTestVarint(10, 50))
	ttft1 := usageTestJoin(usageTestVarint(1, 1), usageTestVarint(2, 250_000_000)) // 1250ms
	dur1 := usageTestJoin(usageTestVarint(1, 3), usageTestVarint(2, 500_000_000))  // 3500ms
	chatModel1 := usageTestJoin(
		usageTestBytes(4, usage1),
		usageTestBytes(11, ttft1),
		usageTestBytes(12, dur1),
		usageTestBytes(19, []byte("gemini-3.8-flash")),
		usageTestBytes(21, []byte("Gemini 3.8 Flash")),
	)
	row1 := usageTestBytes(1, chatModel1)

	path := usageTestDB(t, [][]byte{row1}, nil)
	entries, _, err := reader.ReadConversationEntries(path, "conv-inc", "ide")
	if err != nil || len(entries) != 1 {
		t.Fatalf("initial read failed: err=%v entries=%+v", err, entries)
	}
	if entries[0].FirstTokenMs != 1250 || entries[0].StreamDurationMs != 3500 || entries[0].TotalTokens != 150 {
		t.Fatalf("unexpected latency/token fields: %+v", entries[0])
	}
	if gotTokens := reader.sessions.ReadSessionDBTokenStats(path).TotalTokens; gotTokens != 150 {
		t.Fatalf("ReadSessionDBTotalTokens = %d, want 150", gotTokens)
	}

	// 追加第 2 行，验证增量游标合并
	usage2 := usageTestJoin(usageTestVarint(2, 200), usageTestVarint(10, 80))
	chatModel2 := usageTestJoin(
		usageTestBytes(4, usage2),
		usageTestBytes(19, []byte("gemini-3.8-flash")),
		usageTestBytes(21, []byte("Gemini 3.8 Flash")),
	)
	row2 := usageTestBytes(1, chatModel2)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO gen_metadata VALUES (1, ?)`, row2); err != nil {
		t.Fatal(err)
	}

	entries2, _, err := reader.ReadConversationEntries(path, "conv-inc", "ide")
	if err != nil || len(entries2) != 2 || entries2[0].TotalTokens != 150 || entries2[1].TotalTokens != 280 {
		t.Fatalf("incremental append read failed: err=%v entries=%+v", err, entries2)
	}

	// 模拟 Undo 回撤：删除第 2 行并修改第 1 行，验证锚点失配后自动回退全量扫描
	if _, err := db.Exec(`DELETE FROM gen_metadata WHERE idx = 1; UPDATE gen_metadata SET data = ? WHERE idx = 0`, row2); err != nil {
		t.Fatal(err)
	}
	entries3, _, err := reader.ReadConversationEntries(path, "conv-inc", "ide")
	if err != nil || len(entries3) != 1 || entries3[0].TotalTokens != 280 {
		t.Fatalf("undo fallback read failed: err=%v entries=%+v", err, entries3)
	}
}

func TestUsageOrchestratorOfficialFallbackAndBYOKRouterOverrides(t *testing.T) {
	reg := store.NewOfficialIdentityRegistry("")
	reg.LearnFromCatalogModels([]model.OfficialCatalogModel{
		{CatalogModelID: "gemini-4-hydrogen-xhigh", CanonicalModelID: "gemini-4-hydrogen", DisplayName: "Gemini 4 Hydrogen"},
		{CatalogModelID: "gemini-4-hydrogen-sonar", CanonicalModelID: "gemini-4-hydrogen-sonar", DisplayName: "Gemini 4 Hydrogen Sonar"},
		{CatalogModelID: "gemini-flash-worker-agy", CanonicalModelID: "gemini-flash-worker-agy", DisplayName: "Gemini 4 Hydrogen (Orchestrator)"},
		{CatalogModelID: "gemini-4-argon-high", CanonicalModelID: "gemini-4-argon", DisplayName: "Gemini 4 Argon"},
		{CatalogModelID: "gemini-pro-orchestrator-g1-pro", CanonicalModelID: "gemini-pro-orchestrator-g1-pro", DisplayName: "Orchestrator (Argon)"},
		{CatalogModelID: "gemini-4-neon-xhigh", CanonicalModelID: "gemini-4-neon", DisplayName: "Gemini 4 Neon"},
		{CatalogModelID: "gemini-pro-orchestrator-neon", CanonicalModelID: "gemini-pro-orchestrator-neon", DisplayName: "Orchestrator (Neon)"},
		{CatalogModelID: "gemini-3-flash", CanonicalModelID: "gemini-3-flash", DisplayName: "Gemini 3 Flash"},
	})
	repo, db, _, custom, at := usageQueryTestRepository(t)
	repo.identities = reg
	pricing := pricingTestCatalog(t, `{
		"google":{"models":{
			"gemini-4-hydrogen":{"cost":{"input":1.5,"output":7.5,"cache_read":0.075}},
			"gemini-4-argon":{"cost":{"input":2,"output":10,"cache_read":0.1}},
			"gemini-4-neon":{"cost":{"input":3,"output":15,"cache_read":0.15}},
			"gemini-3-flash-preview":{"cost":{"input":0.5,"output":3,"cache_read":0.05}}
		}},
		"deepseek":{"models":{
			"deepseek-v4-flash":{"cost":{"input":0.15,"output":0.6,"reasoning":0.6,"cache_read":0.003}}
		}}
	}`)
	if _, err := db.Exec(`DELETE FROM activity_logs`); err != nil {
		t.Fatal(err)
	}
	insert := func(id, modelID, identityJSON string, official int) {
		t.Helper()
		_, err := db.Exec(`INSERT INTO activity_logs (
			id, timestamp, method, path, status_code, duration_ms, session_id, client_source,
			input_tokens, output_tokens, total_tokens,
			model_id, model_identity_json, is_official_passthrough, extra_metadata_json
		) VALUES (?, ?, 'POST', '/v1/chat/completions', 200, 1, 'log-session', 'ide', 1000000, 0, 1000000, ?, ?, ?, '{"usage_semantics_version":1,"usage_complete":true}')`,
			id, at, modelID, identityJSON, official)
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("w1", "gemini-flash-worker-agy", `{"requested_model_id":"gemini-flash-worker-agy","response_model_id":"gemini-flash-worker-agy"}`, 1)
	insert("o1", "gemini-pro-orchestrator-g1-pro", `{"requested_model_id":"gemini-pro-orchestrator-g1-pro","response_model_id":"gemini-pro-orchestrator-g1-pro"}`, 1)
	insert("on1", "gemini-pro-orchestrator-neon", `{"requested_model_id":"gemini-pro-orchestrator-neon","response_model_id":"gemini-pro-orchestrator-neon"}`, 1)
	insert("hs1", "gemini-4-hydrogen-sonar", `{"requested_model_id":"gemini-4-hydrogen-sonar","response_model_id":"gemini-4-hydrogen-sonar"}`, 1)
	insert("g3", "gemini-3-flash", `{"requested_model_id":"gemini-3-flash","response_model_id":"gemini-3-flash"}`, 1)
	insert("b1", "byok-group-auto-deepseek", `{"provider_config_id":"p_mvm7111v","provider_model_id":"group/auto-deepseek","response_model_id":"raccoon/sn-deepseek-v4-1-flash"}`, 0)
	insert("b2", "byok-group-auto-deepseek", `{"provider_config_id":"p_mvm7111v","provider_model_id":"group/auto-deepseek","response_model_id":"workbuddy/deepseek-v4.1-flash"}`, 0)
	// 官方与 BYOK 优化日志仍参与真实用量和费用，不以辅助用途过滤。
	if _, err := db.Exec(`UPDATE activity_logs SET compression_state = 'prompt_optimize',
		path = CASE WHEN is_official_passthrough = 1 THEN '/studio/prompt-optimize' ELSE '/v1/chat/completions' END,
		extra_metadata_json = json_set(extra_metadata_json, '$.purpose_subtype', 'prompt_optimize', '$.prompt_optimize_operation_id', id)
		WHERE id IN ('g3', 'b1')`); err != nil {
		t.Fatal(err)
	}

	stats, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), true)
	if err != nil {
		t.Fatal(err)
	}
	// 官方 5 条自动计价：1.5 + 2 + 3 (orchestrator-neon) + 1.5 (hydrogen-sonar) + 0.5 = 8.5；BYOK 2 条未配置暂未计价
	assertPricingAmount(t, stats.EstimatedCostUsd, 8.5)
	if stats.UnpricedCalls != 2 {
		t.Fatalf("expected 2 unpriced BYOK calls, got %+v", stats)
	}
	for _, b := range stats.ModelBuckets {
		if b.ID == "raccoon/sn-deepseek-v4-1-flash" {
			if b.PricingTargetKey != "p_mvm7111v/group/auto-deepseek" || b.PricingResponseKey != "p_mvm7111v/raccoon/sn-deepseek-v4-1-flash" {
				t.Fatalf("unexpected BYOK target/response keys: %+v", b)
			}
		}
	}

	// 配置绑定级别名覆盖 -> 两个 BYOK 分流模型同时计价（0.15 + 0.15 = 0.30）
	if err := pricing.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"p_mvm7111v/group/auto-deepseek": {Mode: "alias", AliasKey: "deepseek/deepseek-v4-flash"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	stats, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
	if err != nil {
		t.Fatal(err)
	}
	assertPricingAmount(t, stats.EstimatedCostUsd, 8.8)
	if stats.UnpricedCalls != 0 || stats.CostLowerBound {
		t.Fatalf("expected all calls priced after binding override: %+v", stats)
	}

	// 追加响应级免费覆盖 -> 仅 raccoon/sn-deepseek-v4-1-flash 变 $0，workbuddy 仍沿用绑定费率
	if err := pricing.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"p_mvm7111v/group/auto-deepseek":            {Mode: "alias", AliasKey: "deepseek/deepseek-v4-flash"},
		"p_mvm7111v/raccoon/sn-deepseek-v4-1-flash": {Mode: "free"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	stats, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
	if err != nil {
		t.Fatal(err)
	}
	assertPricingAmount(t, stats.EstimatedCostUsd, 8.65)
	if stats.UnpricedCalls != 0 || stats.CostLowerBound {
		t.Fatalf("expected complete pricing with free override: %+v", stats)
	}

	// 宿主 gen_metadata (gemini-4-argon-trial) 与 steps 占位符 (gemini-4-argon) 产生身份冲突时：
	// 未配置覆盖规则保持 unpriced（且不串味吃另一方覆盖），显式配置覆盖规则后立即按规则重算成本。
	genTrial := ParsedEntry{
		RecordID: "standalone:c-trial:gen_metadata:0", ResponseID: "resp-trial-1",
		ConversationID: "c-trial", AppSource: "standalone",
		ModelID: "gemini-4-argon-trial", DisplayName: "gemini-4-argon-trial",
		RawModelID: "gemini-4-argon-trial", RawDisplayName: "Gemini 4 Argon (High)",
		EpochMillis: at, Input: 1_000_000, Output: 100_000, CacheRead: 2_000_000, TotalTokens: 3_100_000,
	}
	stepArgon := genTrial
	stepArgon.RecordID, stepArgon.ModelID, stepArgon.DisplayName = "standalone:c-trial:steps:0", "gemini-4-argon", "Gemini 4 Argon"
	stepArgon.RawModelID, stepArgon.RawDisplayName = "MODEL_PLACEHOLDER_M419", ""
	hostConflicted := mergeConversationUsage(t.Context(), []ParsedEntry{genTrial}, []ParsedEntry{stepArgon})
	if len(hostConflicted) != 1 || !hostConflicted[0].IdentityConflict || !hostConflicted[0].IdentityUncertain {
		t.Fatalf("expected conflicted trial host entry, got %+v", hostConflicted)
	}
	trialCache, err := json.Marshal(UsageDiskCacheFile{
		Version:       usageDiskCacheVersion,
		Conversations: []RawConversation{usageScanRawConversation(hostConflicted)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repo.paths.DeepStatsCacheFile(), trialCache, 0600); err != nil {
		t.Fatal(err)
	}
	if err := pricing.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"p_mvm7111v/group/auto-deepseek":            {Mode: "alias", AliasKey: "deepseek/deepseek-v4-flash"},
		"p_mvm7111v/raccoon/sn-deepseek-v4-1-flash": {Mode: "free"},
		"gemini-4-argon":                            {Mode: "free"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	stats, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
	if err != nil {
		t.Fatal(err)
	}
	// o1 因 gemini-4-argon 免费减 $2 -> 6.65；c-trial 未配自身覆盖仍保持 unpriced，不误用 gemini-4-argon 覆盖。
	assertPricingAmount(t, stats.EstimatedCostUsd, 6.65)
	if stats.UnpricedCalls != 1 || !stats.CostLowerBound {
		t.Fatalf("expected conflicted trial entry to stay unpriced without direct override: %+v", stats)
	}

	if err := pricing.ConfigureWithOverrides("", nil, map[string]model.ModelPricingOverride{
		"p_mvm7111v/group/auto-deepseek":            {Mode: "alias", AliasKey: "deepseek/deepseek-v4-flash"},
		"p_mvm7111v/raccoon/sn-deepseek-v4-1-flash": {Mode: "free"},
		"gemini-4-argon-trial":                      {Mode: "alias", AliasKey: "google/gemini-4-argon"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	stats, err = repo.QueryUsageStatsWithPricing("custom", custom, nil, pricing.Snapshot(), false)
	if err != nil {
		t.Fatal(err)
	}
	// 原 8.65 + c-trial (1M*$2 + 0.1M*$10 + 2M*$0.1 = 3.2) = 11.85
	assertPricingAmount(t, stats.EstimatedCostUsd, 11.85)
	if stats.UnpricedCalls != 0 || stats.CostLowerBound {
		t.Fatalf("expected conflicted trial entry priced after explicit override: %+v", stats)
	}
	foundTrial := false
	for _, b := range stats.ModelBuckets {
		if b.ID == "gemini-4-argon-trial" {
			foundTrial = true
			if !b.PricingMatched || b.PricingStatus != "complete" || b.PricingMatchedKey != "google/gemini-4-argon" || b.PricingOverrideKey != "gemini-4-argon-trial" {
				t.Fatalf("unexpected trial bucket pricing state: %+v", b)
			}
			assertPricingAmount(t, b.CostUsd, 3.2)
		}
	}
	if !foundTrial {
		t.Fatalf("missing gemini-4-argon-trial bucket: %+v", stats.ModelBuckets)
	}
}

func TestUsageCrossSessionSideQuestionAndDualSourceDedup(t *testing.T) {
	t.Run("side-question-clones-dedup-and-parent-ownership", func(t *testing.T) {
		at := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC).UnixMilli()
		parentID := "ffffffff-parent"
		childA := "00000000-side-a" // 字典序排在父会话之前，验证不会抢占归属
		childB := "11111111-side-b"

		parentHist := ParsedEntry{
			RecordID: "standalone:" + parentID + ":gen_metadata:0", ResponseID: "resp-hist-1",
			ConversationID: parentID, AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: at, Input: 20000, Output: 500, Reasoning: 300, TotalTokens: 20800,
		}
		parentExtra := ParsedEntry{
			RecordID: "standalone:" + parentID + ":gen_metadata:1", ResponseID: "resp-parent-2",
			ConversationID: parentID, AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: at + 1000, Input: 10000, Output: 200, TotalTokens: 10200,
		}
		cloneA := parentHist
		cloneA.RecordID = "standalone:" + childA + ":gen_metadata:0"
		cloneA.ConversationID = childA
		cloneB := parentHist
		cloneB.RecordID = "standalone:" + childB + ":gen_metadata:0"
		cloneB.ConversationID = childB

		entries, excluded := mustReconcileUsage(t, []ParsedEntry{cloneA, cloneB, parentHist, parentExtra}, nil)
		if len(excluded) != 0 || len(entries) != 2 {
			t.Fatalf("expected 2 entries without excluded, got entries=%d excluded=%d", len(entries), len(excluded))
		}
		for _, e := range entries {
			if e.UsageConflict || e.IdentityConflict || e.UsageIncomplete {
				t.Fatalf("unexpected conflict/incomplete flag on cloned entry: %+v", e)
			}
			if e.ConversationID != parentID {
				t.Fatalf("expected parent ownership %q, got %q", parentID, e.ConversationID)
			}
		}

		stats, aggregateErr := (&UsageRepository{}).aggregateUsageEntries(usageWork{ctx: t.Context()}, entries, excluded, at-1000, at+5000, time.UTC, "today", nil, store.NewPricingCatalogFromJSON(nil), 7.25)
		if aggregateErr != nil {
			t.Fatal(aggregateErr)
		}
		if stats.TotalCalls != 2 || stats.TotalTokens != 31000 || stats.TotalConversations != 1 {
			t.Fatalf("unexpected stats after side question dedup: %+v", stats)
		}
	})

	t.Run("activity-parent-wins-over-larger-child-clone", func(t *testing.T) {
		at := time.Date(2026, 12, 3, 11, 0, 0, 0, time.UTC).UnixMilli()
		parentID := "parent-with-log"
		childID := "0000-larger-child"

		childClone := ParsedEntry{
			RecordID: "standalone:" + childID + ":gen_metadata:0", ResponseID: "resp-shared",
			ConversationID: childID, AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: at, Input: 1000, Output: 100, TotalTokens: 1100,
		}
		childExtra := ParsedEntry{
			RecordID: "standalone:" + childID + ":gen_metadata:1", ResponseID: "resp-child-only",
			ConversationID: childID, AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: at + 2000, Input: 500, Output: 50, TotalTokens: 550,
		}
		parentHost := childClone
		parentHost.RecordID = "standalone:" + parentID + ":gen_metadata:0"
		parentHost.ConversationID = parentID

		parentLog := ParsedEntry{
			RecordID: "activity:log-1", ResponseID: "resp-shared",
			ConversationID: parentID, AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: at - 500, Input: 1000, Output: 100, TotalTokens: 1100,
		}

		entries, excluded := mustReconcileUsage(t, []ParsedEntry{childClone, childExtra, parentHost}, []ParsedEntry{parentLog})
		if len(excluded) != 0 || len(entries) != 2 {
			t.Fatalf("expected 2 entries, got entries=%d excluded=%d", len(entries), len(excluded))
		}
		var shared ParsedEntry
		for _, e := range entries {
			if e.ResponseID == "resp-shared" {
				shared = e
			}
		}
		if shared.ConversationID != parentID || shared.UsageConflict {
			t.Fatalf("expected shared entry bound to activity parent %q without conflict, got %+v", parentID, shared)
		}
	})

	t.Run("dual-source-same-conversation-dedup", func(t *testing.T) {
		at := time.Date(2026, 8, 1, 9, 0, 0, 0, time.UTC).UnixMilli()
		ideHost := ParsedEntry{
			RecordID: "ide:conv-dual:gen_metadata:0", ResponseID: "resp-dual-1",
			ConversationID: "conv-dual", AppSource: "ide",
			ModelID: "gemini-4-hydrogen", RawModelID: "gemini-4-hydrogen",
			EpochMillis: at, Input: 300, Output: 100, TotalTokens: 400,
		}
		standaloneHost := ideHost
		standaloneHost.RecordID = "standalone:conv-dual:gen_metadata:0"
		standaloneHost.AppSource = "standalone"

		entries, excluded := mustReconcileUsage(t, []ParsedEntry{ideHost, standaloneHost}, nil)
		if len(excluded) != 0 || len(entries) != 1 || entries[0].TotalTokens != 400 {
			t.Fatalf("dual-source host entries not deduped: entries=%+v excluded=%+v", entries, excluded)
		}

		activityStandalone := standaloneHost
		activityStandalone.RecordID = "activity:dual-1"
		entries, excluded = mustReconcileUsage(t, []ParsedEntry{ideHost}, []ParsedEntry{activityStandalone})
		if len(excluded) != 0 || len(entries) != 1 || entries[0].TotalTokens != 400 {
			t.Fatalf("dual-source host/activity not reconciled: entries=%+v excluded=%+v", entries, excluded)
		}
	})

	t.Run("static-response-id-collision-guard-and-mixed-clone", func(t *testing.T) {
		at := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC).UnixMilli()
		convA := ParsedEntry{
			RecordID: "standalone:conv-a:gen_metadata:0", ResponseID: "chatcmpl-static",
			ConversationID: "conv-a", AppSource: "standalone",
			ModelID: "deepseek-v4", RawModelID: "deepseek-v4",
			EpochMillis: at, Input: 100, Output: 20, TotalTokens: 120,
		}
		diffTokens := convA
		diffTokens.RecordID, diffTokens.ConversationID = "standalone:conv-b-tok:gen_metadata:0", "conv-b-tok"
		diffTokens.Output, diffTokens.TotalTokens = 21, 121

		diffTime := convA
		diffTime.RecordID, diffTime.ConversationID = "standalone:conv-b-time:gen_metadata:0", "conv-b-time"
		diffTime.EpochMillis = at + 1000

		diffModel := convA
		diffModel.RecordID, diffModel.ConversationID = "standalone:conv-b-model:gen_metadata:0", "conv-b-model"
		diffModel.ModelID, diffModel.RawModelID = "qwen-3", "qwen-3"

		cloneOfA := convA
		cloneOfA.RecordID, cloneOfA.ConversationID = "standalone:conv-c-clone:gen_metadata:0", "conv-c-clone"

		entries, excluded := mustReconcileUsage(t, []ParsedEntry{convA, diffTokens, diffTime, diffModel, cloneOfA}, nil)
		if len(excluded) != 0 || len(entries) != 4 {
			t.Fatalf("expected 4 distinct entries (clone merged, collisions preserved), got entries=%d excluded=%d", len(entries), len(excluded))
		}
	})

	t.Run("estimated-time-clone-and-large-host-cross-day-filter", func(t *testing.T) {
		boundary := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
		before := boundary.Add(-time.Minute).UnixMilli()
		after := boundary.Add(time.Minute).UnixMilli()

		var host []ParsedEntry
		for i := 0; i < 300; i++ {
			host = append(host, ParsedEntry{
				RecordID: fmt.Sprintf("standalone:noise-%d:gen_metadata:0", i), ResponseID: fmt.Sprintf("resp-noise-%d", i),
				ConversationID: fmt.Sprintf("noise-%d", i), AppSource: "standalone",
				ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
				EpochMillis: boundary.Add(-48*time.Hour - time.Duration(i)*time.Second).UnixMilli(),
				Input:       10, TotalTokens: 10,
			})
		}
		parent := ParsedEntry{
			RecordID: "standalone:z-parent:gen_metadata:0", ResponseID: "resp-cross-day",
			ConversationID: "z-parent", AppSource: "standalone",
			ModelID: "gemini-4-neon", RawModelID: "gemini-4-neon",
			EpochMillis: before, Input: 500, Output: 50, TotalTokens: 550,
		}
		childEst := parent
		childEst.RecordID = "standalone:a-child:gen_metadata:0"
		childEst.ConversationID = "a-child"
		childEst.EpochMillis = after
		childEst.TimeEstimated = true
		host = append(host, parent, childEst)

		filtered, filterErr := (usageWork{ctx: t.Context()}).filterUsageHostEntries(host, nil, boundary.UnixMilli(), boundary.Add(24*time.Hour-time.Millisecond).UnixMilli())
		if filterErr != nil {
			t.Fatal(filterErr)
		}
		entries, _ := mustReconcileUsage(t, filtered, nil)
		if len(entries) != 1 || entries[0].ConversationID != "z-parent" || entries[0].EpochMillis != before || entries[0].TimeEstimated {
			t.Fatalf("expected non-estimated parent entry to win across day boundary, got %+v", entries)
		}
	})
}

func TestConversationChangeSignatureIgnoresSHMChanges(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "conversations", "11111111-1111-4111-8111-111111111111.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte("sqlite-db-content"), 0600); err != nil {
		t.Fatal(err)
	}

	baseSig := conversationChangeSignatureWithInfo(dbPath, nil)
	shmPath := dbPath + "-shm"
	if err := os.WriteFile(shmPath, []byte("shm-index-1"), 0600); err != nil {
		t.Fatal(err)
	}
	afterSHMCreate := conversationChangeSignatureWithInfo(dbPath, nil)
	if afterSHMCreate != baseSig {
		t.Fatalf("creating -shm changed signature: got %d want %d", afterSHMCreate, baseSig)
	}

	if err := os.WriteFile(shmPath, []byte("shm-index-updated-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	afterSHMUpdate := conversationChangeSignatureWithInfo(dbPath, nil)
	if afterSHMUpdate != baseSig {
		t.Fatalf("updating -shm changed signature: got %d want %d", afterSHMUpdate, baseSig)
	}

	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, []byte("wal-commit-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	afterWAL := conversationChangeSignatureWithInfo(dbPath, nil)
	if afterWAL == baseSig {
		t.Fatalf("updating -wal did not change signature: %d", afterWAL)
	}
}

func TestUsageBYOKFastSeparatesConfirmedAndUnconfirmedRates(t *testing.T) {
	repo, db, _, custom, at := usageQueryTestRepository(t)
	for _, tier := range []string{"priority", "fast", "default", "mixed", ""} {
		id := "request-" + tier
		usageQueryTestInsert(t, db, id, at, 1_000_000)
		identity, _ := json.Marshal(model.ActivityModelIdentity{
			ProviderConfigID: new("p"), ProviderModelID: new("gpt-5.4"),
			RequestedServiceTier: "priority", ResponseServiceTier: tier,
		})
		if _, err := db.Exec(`UPDATE activity_logs SET model_identity_json=?, is_official_passthrough=0 WHERE id=?`, string(identity), id); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		rates    string
		cost     float64
		unpriced int
	}{
		{`{"p/gpt-5.4":{"input":2,"output":10}}`, 2, 4},
		{`{"p/gpt-5.4":{"input":2,"output":10},"p/gpt-5.4#fast":{"input":4,"output":20}}`, 10, 2},
	} {
		stats, err := repo.QueryUsageStatsWithPricing("custom", custom, nil, pricingTestCatalog(t, tc.rates).Snapshot(), true)
		if err != nil {
			t.Fatal(err)
		}
		if len(stats.ModelBuckets) != 3 || stats.EstimatedCostUsd != tc.cost || int(stats.UnpricedCalls) != tc.unpriced {
			t.Fatalf("Fast price isolation: cost=%v unpriced=%v buckets=%+v", stats.EstimatedCostUsd, stats.UnpricedCalls, stats.ModelBuckets)
		}
	}
}
