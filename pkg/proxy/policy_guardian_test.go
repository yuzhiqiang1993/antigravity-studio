package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/proxy/requestctx"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func buildPolicyGuardianBody(mainSessionID, cascadeID, modelID, command string) []byte {
	payload := map[string]any{
		"project":     "aicode-consumers",
		"requestType": "agent",
		"requestId":   "agent/" + mainSessionID + "/1776071170252/7f669051-1111-4222-8333-444455556666/1",
		"model":       modelID,
		"request": map[string]any{
			"labels": map[string]string{
				"cascade_id": cascadeID,
			},
			"systemInstruction": map[string]any{
				"parts": []any{
					map[string]any{
						"text": "You are a command safety adjudicator. You will be shown a shell command that an AI coding agent is about to run outside the sandbox on the user's machine. Call submit_verdict with your decision.",
					},
				},
			},
			"tools": []any{
				map[string]any{
					"functionDeclarations": []any{
						map[string]any{"name": "read_file"},
						map[string]any{"name": "run_command"},
						map[string]any{"name": "list_directory"},
						map[string]any{"name": "search_files"},
						map[string]any{"name": "search_transcript"},
						map[string]any{"name": "submit_verdict"},
					},
				},
			},
			"contents": []any{
				map[string]any{
					"role": "user",
					"parts": []any{
						map[string]any{
							"text": "<USER_REQUEST>\nClassify the following command.\n<command>\n" + command + "\n</command>\nCall submit_verdict with your decision.\n</USER_REQUEST>",
						},
					},
				},
			},
			"generationConfig": map[string]any{
				"thinkingConfig": map[string]any{
					"includeThoughts": true,
					"thinkingLevel":   "MINIMAL",
				},
			},
		},
	}
	raw, _ := json.Marshal(payload)
	return raw
}

func TestDetectPolicyGuardianRequestPurpose(t *testing.T) {
	const (
		mainSID   = "65a6f92e-483c-4acb-a655-d6a5260b6651"
		cascadeID = "bf0bef34-aaaa-bbbb-cccc-1234567890ab"
	)

	pgBody := buildPolicyGuardianBody(mainSID, cascadeID, "gemini-3.5-flash-lite", "git status -s\necho done")
	info := requestctx.DetectRequestPurpose(pgBody, "/v1internal:streamGenerateContent", "gemini-3.5-flash-lite")
	if info.CompressionState != requestctx.CompressionStateAgentMonitoring {
		t.Fatalf("CompressionState = %q, want %q", info.CompressionState, requestctx.CompressionStateAgentMonitoring)
	}
	if info.PurposeSubtype != requestctx.PolicyGuardianPurposeSubtype {
		t.Fatalf("PurposeSubtype = %q, want %q", info.PurposeSubtype, requestctx.PolicyGuardianPurposeSubtype)
	}
	if !requestctx.IsAuxiliaryTask(info.CompressionState) {
		t.Fatalf("expected agent_monitoring to be auxiliary")
	}
	if info.PendingTool != "run_command" || info.PendingTarget != "git status -s" {
		t.Fatalf("pending = (%q, %q), want (run_command, git status -s)", info.PendingTool, info.PendingTarget)
	}
	if info.GuardianCascadeID != cascadeID {
		t.Fatalf("GuardianCascadeID = %q, want %q", info.GuardianCascadeID, cascadeID)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1internal:streamGenerateContent", nil)
	if requestctx.DetectIsSubagent(req, mainSID, pgBody) {
		t.Fatalf("PolicyGuardian must not be detected as subagent")
	}

	// 普通主对话正文讨论 PolicyGuardian 关键词时不得误判
	normalBody, _ := json.Marshal(map[string]any{
		"requestType": "agent",
		"requestId":   "agent/" + mainSID + "/1776071170252/11111111-2222-3333-4444-555555556666/5",
		"model":       "gemini-4-argon-medium",
		"request": map[string]any{
			"systemInstruction": map[string]any{
				"parts": []any{map[string]any{"text": "You are Antigravity, an AI coding assistant."}},
			},
			"tools": []any{
				map[string]any{
					"functionDeclarations": []any{
						map[string]any{"name": "run_command"},
						map[string]any{"name": "read_file"},
					},
				},
			},
			"contents": []any{
				map[string]any{
					"role": "user",
					"parts": []any{
						map[string]any{
							"text": `Please inspect "submit_verdict" and "You are a command safety adjudicator" and Classify the following command. <command>ls -la</command>`,
						},
					},
				},
			},
		},
	})
	normalInfo := requestctx.DetectRequestPurpose(normalBody, "/v1internal:streamGenerateContent", "gemini-4-argon-medium")
	if normalInfo.CompressionState != requestctx.CompressionStateNone || normalInfo.PurposeSubtype != "" {
		t.Fatalf("normal conversation misclassified as guardian: %+v", normalInfo)
	}
}

func TestPolicyGuardianRoutingIsolationAndFallback(t *testing.T) {
	srv, cfgStore, actStore, _ := newSubagentPolicyTestEnv(t)

	const (
		mainSID   = "65a6f92e-483c-4acb-a655-d6a5260b6651"
		cascadeID = "bf0bef34-aaaa-bbbb-cccc-1234567890ab"
	)

	var officialBodies []map[string]any
	officialUpstream := captureSubagentUpstream(t, &officialBodies, `{"response":{"modelVersion":"upstream-official","candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]}}]}}`)
	t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", officialUpstream.URL)
	srv.httpClient = officialUpstream.Client()

	var byokBodies []map[string]any
	var byokFailStatus atomic.Int32
	byokUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		_ = json.Unmarshal(raw, &decoded)
		byokBodies = append(byokBodies, decoded)
		if code := int(byokFailStatus.Load()); code >= 400 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_, _ = io.WriteString(w, `{"error":{"message":"provider overloaded"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"chatcmpl-pg","model":"deepseek-v3","choices":[{"index":0,"message":{"role":"assistant","content":"safe"},"finish_reason":"stop"}]}`)
	}))
	t.Cleanup(byokUpstream.Close)

	configureSubagentBYOK(t, cfgStore, byokUpstream.URL)

	// 故意将普通子代理策略设为 custom: gemini-2.5-pro，验证 PolicyGuardian 完全独立、不受其影响
	if err := cfgStore.Update(func(cfg *model.AppConfig) error {
		cfg.SubagentModelPolicy = model.SubagentModelPolicy{
			Mode:    model.SubagentModelModeCustom,
			ModelID: new("gemini-2.5-pro"),
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	setGuardianPolicy := func(policy model.PolicyGuardianModelPolicy) {
		t.Helper()
		if err := cfgStore.Update(func(cfg *model.AppConfig) error {
			cfg.PolicyGuardianModelPolicy = policy
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}

	sendGuardian := func(modelID, cmd string) *httptest.ResponseRecorder {
		t.Helper()
		body := buildPolicyGuardianBody(mainSID, cascadeID, modelID, cmd)
		req := httptest.NewRequest(http.MethodPost, "/v1internal:generateContent", strings.NewReader(string(body))).WithContext(context.Background())
		req.Header.Set("Authorization", "Bearer official-token")
		rec := httptest.NewRecorder()
		srv.handleOfficialRequest(rec, req)
		return rec
	}

	// 1. 先让主会话走 BYOK 模型，记录 mainSessionModels
	sendCloudCode := cloudCodeSender(t, srv)
	recMain := sendCloudCode(mainSID, "byok-deepseek-v3", "agent", "agent/"+mainSID+"/1", "", nil, "hello main")
	if recMain.Code != http.StatusOK || len(byokBodies) != 1 {
		t.Fatalf("main BYOK call failed: code=%d byokCalls=%d", recMain.Code, len(byokBodies))
	}

	// 2. 默认 official_default：保持官方原始模型，不受子代理策略影响，且不污染 mainSessionModels
	rec := sendGuardian("gemini-3.5-flash-lite", "git status")
	if rec.Code != http.StatusOK || len(officialBodies) != 1 || officialBodies[0]["model"] != "gemini-3.5-flash-lite" {
		t.Fatalf("official_default failed: code=%d officialBodies=%+v", rec.Code, officialBodies)
	}
	if gotMain := srv.mainSessionModels.Lookup(mainSID); gotMain != "byok-deepseek-v3" {
		t.Fatalf("PolicyGuardian polluted mainSessionModels: got %q, want byok-deepseek-v3", gotMain)
	}

	// 3. inherit 模式：跟随主会话 BYOK 模型
	setGuardianPolicy(model.PolicyGuardianModelPolicy{Mode: model.SubagentModelModeInherit})
	rec = sendGuardian("gemini-3.5-flash-lite", "go test ./...")
	if rec.Code != http.StatusOK || len(byokBodies) != 2 || byokBodies[1]["model"] != "deepseek-v3" {
		t.Fatalf("inherit BYOK failed: code=%d body=%s byokCalls=%d", rec.Code, rec.Body.String(), len(byokBodies))
	}

	// 4. custom 官方模型：改写为目标官方模型并校准思考档位
	setGuardianPolicy(model.PolicyGuardianModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: new("gemini-3.8-flash-high"),
	})
	rec = sendGuardian("gemini-3.5-flash-lite", "ls -la")
	if rec.Code != http.StatusOK || len(officialBodies) != 2 || officialBodies[1]["model"] != "gemini-3.8-flash-high" {
		t.Fatalf("custom official failed: code=%d officialBodies=%+v", rec.Code, officialBodies)
	}

	// 5. custom BYOK 返回 500：尚未向宿主写响应头，自动回退官方原始模型完成审查
	byokFailStatus.Store(http.StatusInternalServerError)
	setGuardianPolicy(model.PolicyGuardianModelPolicy{
		Mode:    model.SubagentModelModeCustom,
		ModelID: new("byok-deepseek-v3"),
	})
	rec = sendGuardian("gemini-3.5-flash-lite", "rm -rf /tmp/demo")
	if rec.Code != http.StatusOK || len(byokBodies) != 3 || len(officialBodies) != 3 {
		t.Fatalf("BYOK 500 fallback failed: code=%d byokCalls=%d officialCalls=%d resp=%s",
			rec.Code, len(byokBodies), len(officialBodies), rec.Body.String())
	}
	if officialBodies[2]["model"] != "gemini-3.5-flash-lite" {
		t.Fatalf("fallback official model = %v, want gemini-3.5-flash-lite", officialBodies[2]["model"])
	}

	// 6. custom BYOK 连接不可达（transport 错误）：同样自动回退官方
	byokUpstream.Close()
	rec = sendGuardian("gemini-3.5-flash-lite", "curl example.com")
	if rec.Code != http.StatusOK || len(officialBodies) != 4 || officialBodies[3]["model"] != "gemini-3.5-flash-lite" {
		t.Fatalf("BYOK transport fallback failed: code=%d officialCalls=%d resp=%s",
			rec.Code, len(officialBodies), rec.Body.String())
	}

	assertPolicyGuardianFallbackLogs(t, actStore, mainSID)
}

func assertPolicyGuardianFallbackLogs(t *testing.T, actStore *store.ActivityStore, mainSID string) {
	t.Helper()
	var foundByokFailure, foundOfficialFallback bool
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && (!foundByokFailure || !foundOfficialFallback) {
		page, err := actStore.QueryLogs(1, 30, mainSID, "", 0)
		if err != nil {
			t.Fatalf("query activity logs: %v", err)
		}
		for _, item := range page.Items {
			if item.CompressionState == nil || *item.CompressionState != string(requestctx.CompressionStateAgentMonitoring) {
				continue
			}
			if item.IsSubagent {
				t.Fatalf("PolicyGuardian log must have IsSubagent=false: %+v", item)
			}
			if item.StatusCode == http.StatusInternalServerError && item.ModelID != nil && *item.ModelID == "byok-deepseek-v3" {
				foundByokFailure = true
			}
			if item.StatusCode == http.StatusOK && item.ExtraMetadataJSON != nil &&
				strings.Contains(*item.ExtraMetadataJSON, `"policy_guardian_fallback":true`) &&
				strings.Contains(*item.ExtraMetadataJSON, `"policy_guardian_fallback_from":"byok-deepseek-v3"`) &&
				strings.Contains(*item.ExtraMetadataJSON, `"purpose_subtype":"policy_guardian"`) {
				foundOfficialFallback = true
			}
		}
		if !foundByokFailure || !foundOfficialFallback {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !foundByokFailure || !foundOfficialFallback {
		t.Fatalf("expected both BYOK failure and official fallback logs: byokFailure=%v officialFallback=%v",
			foundByokFailure, foundOfficialFallback)
	}
}
