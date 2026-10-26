package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

type refreshContextTransport func(*http.Request) (*http.Response, error)

func (f refreshContextTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRefreshAccessTokenContextCancelsRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	previous := http.DefaultTransport
	http.DefaultTransport = refreshContextTransport(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
	result := make(chan error, 1)
	go func() {
		_, _, err := (&OAuthFlowManager{}).RefreshAccessTokenContext(ctx, "fixture-refresh")
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh did not reach the fake transport")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("refresh lost cancellation: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("refresh request outlived cancellation")
	}
}

func TestClaudeScreeningCancellationDoesNotCommitStatus(t *testing.T) {
	for _, stage := range []string{"429", "network", "refresh"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			t.Setenv("ANTIGRAVITY_CLOUD_CODE_URL", "https://screening.invalid")
			previous := defaultHTTPClient
			defaultHTTPClient = &http.Client{Transport: refreshContextTransport(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "loadCodeAssist") {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"cloudaicompanionProject":"fixture"}`))}, nil
				}
				cancel()
				if stage == "network" {
					return nil, req.Context().Err()
				}
				return &http.Response{StatusCode: http.StatusTooManyRequests, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
			})}
			t.Cleanup(func() { defaultHTTPClient = previous })
			commits := 0
			s := NewClaudeScreeningService(ClaudeScreeningDeps{
				UpdateClaudeStatus: func(string, model.ProviderStatus) error { commits++; return nil },
				RefreshAccessToken: func(refreshCtx context.Context, _ string) (string, int64, error) {
					if refreshCtx != ctx {
						t.Fatal("refresh context was not propagated")
					}
					cancel()
					return "", 0, refreshCtx.Err()
				},
			})
			var probeErr error
			s.deps.ScreenAccount = func(ctx context.Context, acc model.AccountInfo, models []ClaudeModelOption, rounds int, progress func(int, int, string)) error {
				_, probeErr = s.testAccountClaude(ctx, acc, models, rounds, progress)
				return probeErr
			}
			account := model.AccountInfo{ID: "fixture", Tokens: model.OAuthTokens{
				AccessToken: "access", RefreshToken: "refresh", ExpiryTimestamp: time.Now().Add(time.Hour).Unix(),
			}}
			if stage == "refresh" {
				account.Tokens.AccessToken = ""
			}
			s.PrepareScreening([]model.AccountInfo{account}, 1, 1)
			s.screenOne(ctx, account, []ClaudeModelOption{{DisplayName: "Claude", CandidateIDs: []string{"claude"}}}, 1, 1)
			if !errors.Is(probeErr, context.Canceled) || commits != 0 || s.GetProgress().States[account.ID].Status != ClaudeScreeningPending {
				t.Fatalf("cancellation error=%v commits=%d state=%+v", probeErr, commits, s.GetProgress().States[account.ID])
			}
		})
	}
}

// 浏览器地址栏里的回调地址被原样粘贴时，必须提取出 code，
// 否则整串 URL 会被当作授权码发给 Google，返回 Malformed auth code。
func TestExtractAuthCode(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "完整回调 URL",
			input: "http://127.0.0.1:41321/oauth2callback?state=abc&code=4/0AX%2Fdef&scope=email",
			want:  "4/0AX/def",
		},
		{
			name:  "仅查询串",
			input: "?code=4/0AX-def&state=abc",
			want:  "4/0AX-def",
		},
		{
			name:  "纯授权码",
			input: "  4/0AX_def-123  ",
			want:  "4/0AX_def-123",
		},
		{
			name:  "带换行的 URL",
			input: "http://127.0.0.1:41321/oauth2callback?code=4/0AX\n",
			want:  "4/0AX",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExtractAuthCode(tc.input)
			if err != nil {
				t.Fatalf("ExtractAuthCode(%q) 返回错误: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("ExtractAuthCode(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}

	if _, err := ExtractAuthCode("   "); err == nil {
		t.Fatal("空输入应当报错")
	}
}

// 换票成功后流程会立即关闭，等待方必须仍然拿到账号，
// 否则浏览器授权成功而 Studio 静默丢失该账号。
func TestWaitForOAuthResultKeepsAccountWhenFlowCloses(t *testing.T) {
	for i := 0; i < 50; i++ {
		manager := &OAuthFlowManager{}
		ctx, cancel := context.WithCancel(context.Background())
		flow := &activeOAuthFlow{
			codeChan:    make(chan string, 1),
			errChan:     make(chan error, 1),
			accountChan: make(chan *model.AccountInfo, 1),
			ctx:         ctx,
			cancel:      cancel,
		}
		manager.activeFlow = flow

		want := &model.AccountInfo{Profile: model.AccountProfile{Email: "user@example.com"}}
		go func() {
			// 与 StartOAuthFlow 中的换票闭环一致：先投递结果，再关闭流程
			flow.accountChan <- want
			manager.finishFlow(flow)
		}()

		got, err := manager.WaitForOAuthResult(2 * time.Second)
		if err != nil {
			t.Fatalf("第 %d 次等待返回错误: %v", i, err)
		}
		if got == nil || got.Profile.Email != want.Profile.Email {
			t.Fatalf("第 %d 次等待丢失账号: got %+v", i, got)
		}
	}
}
