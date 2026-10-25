package auth

import (
	"context"
	"errors"
	"net/http"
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
