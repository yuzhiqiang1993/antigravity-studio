package session

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/network"
)

func TestMain(m *testing.M) {
	network.SetCloudCodeHostVersion("2.34.0")
	os.Exit(m.Run())
}

func TestAuxiliaryProjectWriteFailureStopsGeneration(t *testing.T) {
	account := model.AccountInfo{ID: "selected", Profile: model.AccountProfile{Email: "selected@example.invalid"}, Tokens: model.OAuthTokens{AccessToken: "fixture"}}
	writeErr := errors.New("project write failed")
	for _, op := range []string{"title", "optimize"} {
		t.Run(op, func(t *testing.T) {
			loads, generations := 0, 0
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path != "/v1internal:loadCodeAssist" {
					generations++
					return nil, errors.New("unexpected generation request")
				}
				loads++
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"observed"}`))}, nil
			})}
			write := func(before model.AccountInfo, project string) error {
				if before.ID != account.ID || before.Profile.Email != account.Profile.Email || before.CloudCodeProjectID != "" || project != "observed" {
					t.Error("write did not receive the selected account snapshot and resolved project")
				}
				return writeErr
			}
			var err error
			if op == "title" {
				_, err = GenerateTitles(t.Context(), SessionTitleGenerationRequest{TitleRequest: TitleRequest{Conversation: "fixture"}, ModelID: "gemini-test", Account: &account, HTTPClient: client, WriteProjectID: write})
			} else {
				_, err = OptimizePrompt(t.Context(), PromptOptimizeRequest{Text: "fixture", ModelID: "gemini-test", Account: &account, HTTPClient: client, WriteProjectID: write})
			}
			if loads != 1 || generations != 0 || !errors.Is(err, writeErr) {
				t.Fatalf("loads=%d generations=%d err=%v, want one lookup, no generation and the storage error", loads, generations, err)
			}
		})
	}
}

func TestSessionStrictUserAgentAndProjectIDGuards(t *testing.T) {
	t.Run("auxiliary text and title generation reject empty user-agent", func(t *testing.T) {
		origProfiles := network.HostBuildProfileSnapshot()
		t.Cleanup(func() {
			network.ResetCloudCodeHostProfilesForTest()
			for k, p := range origProfiles {
				network.AdvanceHostBuildProfile(k, p.Subclient, p.Version, p.BuildCL)
			}
		})
		network.ResetCloudCodeHostProfilesForTest()

		var hits atomic.Int32
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			hits.Add(1)
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})}

		_, optErr := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text:       "improve prompt",
			ModelID:    "gemini-3-flash",
			Account:    &model.AccountInfo{ID: "acc-1", CloudCodeProjectID: "proj-1", Tokens: model.OAuthTokens{AccessToken: "tok"}},
			HTTPClient: client,
		})
		if !errors.Is(optErr, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected OptimizePrompt ErrCloudCodeUserAgentUnavailable, got %v", optErr)
		}

		_, titleErr := GenerateTitlesWithGemini(
			context.Background(),
			&model.AccountInfo{ID: "acc-1", CloudCodeProjectID: "proj-1", Tokens: model.OAuthTokens{AccessToken: "tok"}},
			"gemini-3-flash",
			TitleRequest{Conversation: "测试对话内容"},
			true,
			client,
		)
		if !errors.Is(titleErr, network.ErrCloudCodeUserAgentUnavailable) {
			t.Fatalf("expected GenerateTitlesWithGemini ErrCloudCodeUserAgentUnavailable, got %v", titleErr)
		}
		if hits.Load() != 0 {
			t.Fatalf("expected zero upstream requests without UA, got %d", hits.Load())
		}
	})

	t.Run("missing cloudaicompanionProject rejects auxiliary text and title generation", func(t *testing.T) {
		var generateHits atomic.Int32
		var seenProjects []string
		client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, "loadCodeAssist") {
				if r.Header.Get("Authorization") == "Bearer fail-load" {
					return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(`{"error":"denied"}`))}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			}
			generateHits.Add(1)
			raw, _ := io.ReadAll(r.Body)
			seenProjects = append(seenProjects, string(raw))
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"response":{"candidates":[{"content":{"parts":[{"text":"refined prompt"}]}}]}}`))}, nil
		})}

		optRes, optErr := OptimizePrompt(context.Background(), PromptOptimizeRequest{
			Text:             "improve prompt",
			ModelID:          "gemini-3-flash",
			Account:          &model.AccountInfo{ID: "acc-no-proj", Tokens: model.OAuthTokens{AccessToken: "tok"}},
			HTTPClient:       client,
			OfficialEndpoint: "https://session-no-proj.invalid/generate",
		})
		if optErr != nil || optRes == nil || optRes.OptimizedText != "refined prompt" || len(seenProjects) != 1 {
			t.Fatalf("expected OptimizePrompt to succeed with synthesized project, got res=%+v err=%v", optRes, optErr)
		}

		_, titleErr := GenerateTitlesWithGemini(
			context.Background(),
			&model.AccountInfo{ID: "acc-fail-load", Tokens: model.OAuthTokens{AccessToken: "fail-load"}},
			"gemini-3-flash",
			TitleRequest{Conversation: "测试对话内容"},
			true,
			client,
		)
		if titleErr == nil {
			t.Fatal("expected GenerateTitlesWithGemini error when loadCodeAssist returns 403")
		}
		if generateHits.Load() != 1 {
			t.Fatalf("generation endpoint must only be called once for valid JSON loadCodeAssist, got %d", generateHits.Load())
		}
	})
}
