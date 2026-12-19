package proxy

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/sse"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func TestDetectRequestPurposeIgnoresKeywordsQuotedInHistory(t *testing.T) {
	sessionID := "104f95d5-f086-4235-94f1-6b4f4b257c91"
	subID := "5f538708-1689-4652-a48f-a0fb6ba467a3"
	quotedHistory := strings.Repeat("discussion log padding; ", 900) +
		"\n<PENDING_TOOL_CALL>\nTool: run_command\n</PENDING_TOOL_CALL>\n" +
		"Act as a safety and security rater.\n" +
		"You are a conversation title generator.\n" +
		"You title chapters of a conversation.\n" +
		"You are a search engine bot.\n"

	t.Run("5-segment checkpoint compression never hijacked by history text", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"requestId": "checkpoint/" + sessionID + "/1794406592697/" + subID + "/2072",
			"request": map[string]any{
				"contents": []map[string]any{
					{
						"role": "user",
						"parts": []map[string]any{
							{"text": "<CONTEXT_SUMMARY>\nPrevious summary\n</CONTEXT_SUMMARY>\n" + quotedHistory},
						},
					},
				},
				"systemInstruction": map[string]any{
					"parts": []map[string]any{
						{"text": "Write a continuation summary for the conversation."},
					},
				},
			},
		})
		info := requestctx.DetectRequestPurpose(body, "/v1internal:streamGenerateContent", "gemini-3.8-flash-high")
		if info.CompressionState != requestctx.CompressionStateCompressionTask {
			t.Fatalf("CompressionState = %q, want %q", info.CompressionState, requestctx.CompressionStateCompressionTask)
		}
		if info.ParentSessionID != sessionID {
			t.Fatalf("ParentSessionID = %q, want %q", info.ParentSessionID, sessionID)
		}
		if info.StepNumber == nil || *info.StepNumber != 2072 {
			t.Fatalf("StepNumber = %v, want 2072", info.StepNumber)
		}
	})

	t.Run("main agent request never hijacked by safety rater keywords inside history", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"requestId": "agent/" + sessionID + "/1794407759019/" + subID + "/457",
			"request": map[string]any{
				"contents": []map[string]any{
					{
						"role": "user",
						"parts": []map[string]any{
							{"text": "<CONTEXT_SUMMARY>\nCompressed history\n</CONTEXT_SUMMARY>\n" + quotedHistory},
						},
					},
				},
			},
		})
		info := requestctx.DetectRequestPurpose(body, "/v1internal:streamGenerateContent", "gemini-3.8-flash-high")
		if info.CompressionState != requestctx.CompressionStateCompressed {
			t.Fatalf("CompressionState = %q, want %q", info.CompressionState, requestctx.CompressionStateCompressed)
		}
		if info.StepNumber == nil || *info.StepNumber != 457 {
			t.Fatalf("StepNumber = %v, want 457", info.StepNumber)
		}
	})

	t.Run("2-segment checkpoint only classifies as title_generation via systemInstruction", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"requestId":   "checkpoint/22222222-3333-4444-5555-666666666666",
			"requestType": "checkpoint",
			"request": map[string]any{
				"contents": []map[string]any{
					{
						"role": "user",
						"parts": []map[string]any{
							{"text": quotedHistory},
						},
					},
				},
			},
		})
		info := requestctx.DetectRequestPurpose(body, "/v1internal:generateContent", "gemini-3.5-flash-lite")
		if info.CompressionState == requestctx.CompressionStateTitleGeneration || info.CompressionState == requestctx.CompressionStateChapterTitle {
			t.Fatalf("unexpected title classification when systemInstruction is absent: %q", info.CompressionState)
		}
	})

	t.Run("explicit agent_monitoring still classified via requestId", func(t *testing.T) {
		body, _ := json.Marshal(map[string]any{
			"requestId":   "agent_monitoring/1b01e7a9-3dbe-4daf-8765-e807e9d079f3",
			"requestType": "agent_monitoring",
			"request": map[string]any{
				"contents": []map[string]any{
					{
						"role": "user",
						"parts": []map[string]any{
							{"text": "You are a safety and security rater.\n<STEP_2>Verify</STEP_2>\n<PENDING_TOOL_CALL>\nTool: run_command\nArguments: {\"CommandLine\":\"git status\"}\n</PENDING_TOOL_CALL>"},
						},
					},
				},
			},
		})
		info := requestctx.DetectRequestPurpose(body, "/v1internal:generateContent", "gemini-3.5-flash-lite")
		if info.CompressionState != requestctx.CompressionStateAgentMonitoring {
			t.Fatalf("CompressionState = %q, want %q", info.CompressionState, requestctx.CompressionStateAgentMonitoring)
		}
		if info.PendingTool != "run_command" || info.PendingTarget != "git status" {
			t.Fatalf("unexpected pending tool details: %+v", info)
		}
	})
}

func TestSessionCompressionTrackerAndStoreBackfill(t *testing.T) {
	tempDir := t.TempDir()
	activityStore, err := store.NewActivityStore(store.NewAppDataPaths(tempDir), nil)
	if err != nil {
		t.Fatalf("NewActivityStore failed: %v", err)
	}
	t.Cleanup(func() { _ = activityStore.Close() })

	var (
		mu        sync.Mutex
		emitted   = make(map[string][]string)
		patchedCh = make(chan model.ActivityLog, 1)
	)
	activityStore.SetRecordListener(func(l *model.ActivityLog) {
		if l == nil {
			return
		}
		mu.Lock()
		meta := ""
		if l.ExtraMetadataJSON != nil {
			meta = *l.ExtraMetadataJSON
		}
		emitted[l.ID] = append(emitted[l.ID], meta)
		mu.Unlock()
		if l.ID == "req_compress_1" && strings.Contains(meta, `"compression_after_tokens":33833`) {
			select {
			case patchedCh <- *l:
			default:
			}
		}
	})

	srv := &Server{activityStore: activityStore}
	sessionID := "104f95d5-f086-4235-94f1-6b4f4b257c91"

	recordCompressionTask(t, srv, sessionID)

	// 4. 紧接着的首条成功压缩续接请求应立即记录 before/after 并异步回填压缩任务
	afterMeta := map[string]any{}
	afterState := string(requestctx.CompressionStateCompressed)
	backfill := srv.applySessionCompressionMetadata(
		afterMeta, "req_after_1",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressed},
		sessionID, false, false,
		&sse.SSEMetrics{InputTokens: 33833, OutputTokens: 124}, true,
	)
	if backfill == nil || backfill.logID != "req_compress_1" {
		t.Fatalf("expected backfill patch for req_compress_1, got %+v", backfill)
	}
	if afterMeta["compression_just_happened"] != true ||
		afterMeta["compression_before_tokens"] != int64(259073) ||
		afterMeta["compression_after_tokens"] != int64(33833) ||
		afterMeta["compression_saved_tokens"] != int64(225240) {
		t.Fatalf("unexpected post-compression metadata: %+v", afterMeta)
	}
	afterMetaRaw, _ := json.Marshal(afterMeta)
	afterMetaStr := string(afterMetaRaw)
	activityStore.Enqueue(&model.ActivityLog{
		ID:                "req_after_1",
		Timestamp:         time.Now().Add(time.Second).UnixMilli(),
		Method:            http.MethodPost,
		Path:              "/v1internal:streamGenerateContent",
		StatusCode:        200,
		SessionID:         &sessionID,
		CompressionState:  &afterState,
		InputTokens:       intPtr(33833),
		OutputTokens:      intPtr(124),
		ExtraMetadataJSON: &afterMetaStr,
	}, nil)
	srv.commitCompressionTaskPatch(backfill)

	// 5. 再下一轮普通续接不再重复标记 just_happened 或覆盖压缩后大小
	turn2Meta := map[string]any{}
	if p := srv.applySessionCompressionMetadata(
		turn2Meta, "req_after_2",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressed},
		sessionID, false, false,
		&sse.SSEMetrics{InputTokens: 45000}, true,
	); p != nil {
		t.Fatalf("second turn after compression must not emit backfill patch: %+v", p)
	}
	if _, exists := turn2Meta["compression_just_happened"]; exists {
		t.Fatalf("second turn must not mark compression_just_happened: %+v", turn2Meta)
	}

	checkPersistedCompression(t, activityStore, patchedCh)
}

func intPtr(v int) *int {
	return &v
}

func recordCompressionTask(t *testing.T, srv *Server, sessionID string) {
	t.Helper()
	// 1. 失败的压缩任务仅参考上一次已知上下文，不误登记挂起压缩
	_ = srv.applySessionCompressionMetadata(
		map[string]any{}, "req_main_pre",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateNone},
		sessionID, false, false,
		&sse.SSEMetrics{InputTokens: 200000, CacheReadTokens: 47955}, true,
	)
	failedMeta := map[string]any{}
	patch := srv.applySessionCompressionMetadata(
		failedMeta, "req_compress_fail",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressionTask, ParentSessionID: sessionID},
		sessionID, true, false, nil, false,
	)
	if patch != nil {
		t.Fatalf("failed compression must not emit backfill patch: %+v", patch)
	}
	if failedMeta["compression_before_tokens"] != int64(247955) || failedMeta["compression_before_estimated"] != true {
		t.Fatalf("failed compression should record estimated before tokens, got %+v", failedMeta)
	}

	// 2. 真实成功的压缩任务执行，写入 compression_before_tokens 并入库
	compMeta := map[string]any{"purpose_subtype": "compression", "provider_revision": int64(9007199254740993)}
	compState := string(requestctx.CompressionStateCompressionTask)
	compPatch := srv.applySessionCompressionMetadata(
		compMeta, "req_compress_1",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressionTask, ParentSessionID: sessionID},
		sessionID, true, false,
		&sse.SSEMetrics{InputTokens: 15073, CacheReadTokens: 244000, OutputTokens: 5121}, true,
	)
	if compPatch != nil {
		t.Fatalf("initial compression task should not have after patch yet")
	}
	if compMeta["compression_before_tokens"] != int64(259073) || compMeta["compression_summary_tokens"] != int64(5121) {
		t.Fatalf("unexpected compression task meta: %+v", compMeta)
	}
	compMetaRaw, _ := json.Marshal(compMeta)
	compMetaStr := string(compMetaRaw)
	srv.activityStore.Enqueue(&model.ActivityLog{
		ID:                "req_compress_1",
		Timestamp:         time.Now().UnixMilli(),
		Method:            http.MethodPost,
		Path:              "/v1internal:streamGenerateContent",
		StatusCode:        200,
		SessionID:         &sessionID,
		CompressionState:  &compState,
		InputTokens:       intPtr(15073),
		CacheReadTokens:   intPtr(244000),
		OutputTokens:      intPtr(5121),
		ExtraMetadataJSON: &compMetaStr,
	}, nil)

	// 3. 中间若插一条失败无 usage 的主请求，不得消费挂起压缩
	zeroMeta := map[string]any{}
	if p := srv.applySessionCompressionMetadata(
		zeroMeta, "req_zero_err",
		requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressed},
		sessionID, false, false, nil, false,
	); p != nil {
		t.Fatalf("zero-usage request must not consume pending compression")
	}

}

func checkPersistedCompression(t *testing.T, activityStore *store.ActivityStore, patchedCh <-chan model.ActivityLog) {
	t.Helper()
	select {
	case updated := <-patchedCh:
		var parsed map[string]any
		if updated.ExtraMetadataJSON == nil || json.Unmarshal([]byte(*updated.ExtraMetadataJSON), &parsed) != nil {
			t.Fatalf("failed to decode patched metadata: %v", updated.ExtraMetadataJSON)
		}
		if !strings.Contains(*updated.ExtraMetadataJSON, `"provider_revision":9007199254740993`) {
			t.Fatal("compression patch changed opaque provider revision")
		}
		if parsed["compression_before_tokens"] != float64(259073) ||
			parsed["compression_after_tokens"] != float64(33833) ||
			parsed["compression_saved_tokens"] != float64(225240) ||
			parsed["compression_summary_tokens"] != float64(5121) {
			t.Fatalf("unexpected backfilled metadata in DB update: %+v", parsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for ActivityStore compression_task backfill update")
	}

	// 验证落盘查询也可以直接读到回填字段
	page, err := activityStore.QueryLogs(1, 10, "", "", 0)
	if err != nil {
		t.Fatalf("QueryLogs failed: %v", err)
	}
	foundComp := false
	for _, row := range page.Items {
		if row.ID == "req_compress_1" {
			foundComp = true
			if row.ExtraMetadataJSON == nil || !strings.Contains(*row.ExtraMetadataJSON, `"compression_after_tokens":33833`) {
				t.Fatalf("persisted req_compress_1 missing backfilled compression_after_tokens: %v", row.ExtraMetadataJSON)
			}
		}
	}
	if !foundComp {
		t.Fatal("req_compress_1 missing from ActivityStore query")
	}

}
