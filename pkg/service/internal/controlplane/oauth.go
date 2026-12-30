package controlplane

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// OAuthStartInput 控制外部 AI 发起新增登录或单账号补授权的选项。
type OAuthStartInput struct {
	Target          string                     `json:"target,omitempty"`
	OpenBrowser     bool                       `json:"open_browser"`
	WaitSeconds     int                        `json:"wait_seconds,omitempty"`
	BrowserTarget   *model.BrowserLaunchTarget `json:"browser_target,omitempty"`
	AutoBindBrowser bool                       `json:"auto_bind_browser,omitempty"`
}

const (
	controlOAuthBackgroundTimeoutSec = 300
	controlOAuthMaxWaitSec           = 180
)

type OAuthState struct {
	mu     sync.Mutex
	status model.ControlOAuthStatus
}

func (c *OAuthState) snapshot() model.ControlOAuthStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.status.State == "" {
		return model.ControlOAuthStatus{State: "idle"}
	}
	cp := c.status
	if c.status.Account != nil {
		acc := *c.status.Account
		cp.Account = &acc
	}
	if c.status.BrowserOpen != nil {
		bo := *c.status.BrowserOpen
		cp.BrowserOpen = &bo
	}
	return cp
}

// StartControlOAuth 启动 Google OAuth 流程供外部 AI 使用，支持可选阻塞等待，且超时后保留后台监听不中断。
func StartControlOAuth(s *Service, openBrowser bool, waitSeconds int) (model.ControlOAuthStatus, error) {
	return StartControlOAuthWithOptions(s, OAuthStartInput{OpenBrowser: openBrowser, WaitSeconds: waitSeconds})
}

// StartControlOAuthWithOptions 支持指定浏览器环境拉起登录、自动绑定新账号，或对指定账号发起补授权。
func StartControlOAuthWithOptions(s *Service, in OAuthStartInput) (model.ControlOAuthStatus, error) {
	if s == nil {
		return model.ControlOAuthStatus{}, fmt.Errorf("服务未初始化")
	}
	waitSeconds := min(max(in.WaitSeconds, 0), controlOAuthMaxWaitSec)
	opts := model.StartOAuthBrowserOptions{
		OpenBrowser:     in.OpenBrowser,
		Target:          normalizeControlOAuthBrowserTarget(in.BrowserTarget),
		AutoBindAccount: in.AutoBindBrowser && in.OpenBrowser && strings.TrimSpace(in.Target) == "",
	}
	var (
		resp     *auth.OAuthURLResponse
		err      error
		targetID string
	)
	if strings.TrimSpace(in.Target) != "" {
		acc, findErr := findControlAccount(s, in.Target)
		if findErr != nil {
			return model.ControlOAuthStatus{}, findErr
		}
		targetID = acc.ID
		resp, err = s.StartAccountReauthorizationWithOptions(acc.ID, opts)
	} else {
		resp, err = s.StartGoogleOAuthWithOptions(opts)
	}
	if err != nil {
		return model.ControlOAuthStatus{}, err
	}

	doneCh := make(chan struct{})
	flowID := resp.State
	s.OAuth.mu.Lock()
	s.OAuth.status = model.ControlOAuthStatus{
		State:           "pending",
		FlowID:          flowID,
		TargetAccountID: targetID,
		AuthURL:         resp.AuthURL,
		RedirectURI:     resp.RedirectURI,
		BrowserOpen:     sanitizeBrowserOpenResult(resp.BrowserOpen),
		StartedAt:       time.Now().UnixMilli(),
	}
	s.OAuth.mu.Unlock()

	if !s.Tasks.Spawn(false, true, func(context.Context) { awaitControlOAuthCompletion(s, flowID, doneCh) }) {
		return CancelControlOAuth(s), context.Canceled
	}

	if waitSeconds > 0 {
		timer := time.NewTimer(time.Duration(waitSeconds) * time.Second)
		defer timer.Stop()
		select {
		case <-doneCh:
		case <-timer.C:
		}
	}
	return s.OAuth.snapshot(), nil
}

func normalizeControlOAuthBrowserTarget(raw *model.BrowserLaunchTarget) *model.BrowserLaunchTarget {
	if raw == nil {
		return nil
	}
	cp := *raw
	if strings.TrimSpace(cp.Mode) == "" && strings.TrimSpace(cp.ProfileID) != "" {
		cp.Mode = model.BrowserTargetManagedProfile
	}
	return &cp
}

func sanitizeBrowserOpenResult(res *model.ExternalURLOpenResult) *model.ExternalURLOpenResult {
	if res == nil {
		return nil
	}
	return &model.ExternalURLOpenResult{
		Opened:         res.Opened,
		UsedFallback:   res.UsedFallback,
		ResolvedLabel:  res.ResolvedLabel,
		FallbackReason: res.FallbackReason,
	}
}

func awaitControlOAuthCompletion(s *Service, flowID string, doneCh chan struct{}) {
	defer close(doneCh)
	acc, err := s.WaitForOAuthResult(controlOAuthBackgroundTimeoutSec)

	s.OAuth.mu.Lock()
	if s.OAuth.status.FlowID != flowID || s.OAuth.status.State != "pending" {
		s.OAuth.mu.Unlock()
		return
	}
	s.OAuth.status.CompletedAt = time.Now().UnixMilli()
	switch {
	case err != nil:
		s.OAuth.status.State = "failed"
		s.OAuth.status.Error = err.Error()
	case acc == nil:
		s.OAuth.status.State = "cancelled"
	default:
		summary := controlAccountSummaryForID(s, acc.ID, *acc)
		s.OAuth.status.State = "succeeded"
		s.OAuth.status.Account = &summary
	}
	s.OAuth.mu.Unlock()
	if err != nil || acc == nil {
		return
	}
	s.EmitAction("account_login", fmt.Sprintf("外部 AI 已登录账号 %s", acc.Profile.Email), "")
}

// GetControlOAuthStatus 返回最近一次外部 AI OAuth 流程状态。
func GetControlOAuthStatus(s *Service) model.ControlOAuthStatus {
	if s == nil {
		return model.ControlOAuthStatus{State: "idle"}
	}
	return s.OAuth.snapshot()
}

// SubmitControlOAuthCode 提交浏览器回调 URL 或授权码，完成外部 AI 发起的 OAuth 流程。
func SubmitControlOAuthCode(s *Service, rawInput string) (model.ControlOAuthStatus, error) {
	if s == nil {
		return model.ControlOAuthStatus{}, fmt.Errorf("服务未初始化")
	}
	acc, err := s.SubmitOAuthCode(rawInput)
	if err != nil {
		return model.ControlOAuthStatus{}, err
	}
	summary := controlAccountSummaryForID(s, acc.ID, *acc)
	s.OAuth.mu.Lock()
	s.OAuth.status.State = "succeeded"
	s.OAuth.status.CompletedAt = time.Now().UnixMilli()
	s.OAuth.status.Error = ""
	s.OAuth.status.Account = &summary
	out := s.OAuth.status
	s.OAuth.mu.Unlock()
	s.EmitAction("account_login", fmt.Sprintf("外部 AI 已登录账号 %s", acc.Profile.Email), "")
	return out, nil
}

// CancelControlOAuth 取消当前进行中的 Google OAuth 授权流程。
func CancelControlOAuth(s *Service) model.ControlOAuthStatus {
	if s == nil {
		return model.ControlOAuthStatus{State: "idle"}
	}
	s.CancelOAuthFlow()
	s.OAuth.mu.Lock()
	if s.OAuth.status.State == "pending" {
		s.OAuth.status.State = "cancelled"
		s.OAuth.status.CompletedAt = time.Now().UnixMilli()
	}
	out := s.OAuth.status
	s.OAuth.mu.Unlock()
	if out.State == "" {
		out.State = "idle"
	}
	return out
}

func controlAccountSummaryForID(s *Service, id string, fallback model.AccountInfo) model.ControlAccountSummary {
	for _, item := range BuildControlAccounts(s) {
		if item.ID == id || strings.EqualFold(item.Email, fallback.Profile.Email) {
			return item
		}
	}
	return model.ControlAccountSummary{
		ID:                  fallback.ID,
		Email:               fallback.Profile.Email,
		Name:                fallback.Profile.Name,
		Tier:                fallback.Profile.Tier,
		Status:              fallback.Status,
		IsActive:            fallback.IsActive,
		Disabled:            fallback.Disabled,
		HasUsableCredential: fallback.HasUsableCredential,
		HasRefreshToken:     fallback.HasRefreshToken,
	}
}
