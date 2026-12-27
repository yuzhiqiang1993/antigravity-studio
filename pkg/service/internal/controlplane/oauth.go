package controlplane

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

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
	return cp
}

// StartControlOAuth 启动 Google OAuth 流程供外部 AI 使用，支持可选阻塞等待，且超时后保留后台监听不中断。
func StartControlOAuth(s *Service, openBrowser bool, waitSeconds int) (model.ControlOAuthStatus, error) {
	if s == nil {
		return model.ControlOAuthStatus{}, fmt.Errorf("服务未初始化")
	}
	if waitSeconds < 0 {
		waitSeconds = 0
	}
	if waitSeconds > controlOAuthMaxWaitSec {
		waitSeconds = controlOAuthMaxWaitSec
	}

	resp, err := s.StartGoogleOAuth(openBrowser)
	if err != nil {
		return model.ControlOAuthStatus{}, err
	}

	doneCh := make(chan struct{})
	flowID := resp.State
	s.OAuth.mu.Lock()
	s.OAuth.status = model.ControlOAuthStatus{
		State:       "pending",
		FlowID:      flowID,
		AuthURL:     resp.AuthURL,
		RedirectURI: resp.RedirectURI,
		StartedAt:   time.Now().UnixMilli(),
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
