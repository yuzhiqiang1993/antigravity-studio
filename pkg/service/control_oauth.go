package service

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	controlOAuthBackgroundTimeoutSec = 300
	controlOAuthMaxWaitSec           = 180
)

type controlOAuthCoordinator struct {
	mu     sync.Mutex
	status model.ControlOAuthStatus
	doneCh chan struct{}
}

func (c *controlOAuthCoordinator) snapshot() model.ControlOAuthStatus {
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
func StartControlOAuth(s *StudioService, openBrowser bool, waitSeconds int) (model.ControlOAuthStatus, error) {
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
	s.controlOAuth.mu.Lock()
	s.controlOAuth.status = model.ControlOAuthStatus{
		State:       "pending",
		FlowID:      flowID,
		AuthURL:     resp.AuthURL,
		RedirectURI: resp.RedirectURI,
		StartedAt:   time.Now().UnixMilli(),
	}
	s.controlOAuth.doneCh = doneCh
	s.controlOAuth.mu.Unlock()

	go awaitControlOAuthCompletion(s, flowID, doneCh)

	if waitSeconds > 0 {
		timer := time.NewTimer(time.Duration(waitSeconds) * time.Second)
		defer timer.Stop()
		select {
		case <-doneCh:
		case <-timer.C:
		}
	}
	return s.controlOAuth.snapshot(), nil
}

func awaitControlOAuthCompletion(s *StudioService, flowID string, doneCh chan struct{}) {
	defer close(doneCh)
	acc, err := s.WaitForOAuthResult(controlOAuthBackgroundTimeoutSec)

	s.controlOAuth.mu.Lock()
	defer s.controlOAuth.mu.Unlock()
	if s.controlOAuth.status.FlowID != flowID || s.controlOAuth.status.State != "pending" {
		return
	}
	s.controlOAuth.status.CompletedAt = time.Now().UnixMilli()
	if err != nil {
		s.controlOAuth.status.State = "failed"
		s.controlOAuth.status.Error = err.Error()
		return
	}
	if acc == nil {
		s.controlOAuth.status.State = "cancelled"
		return
	}
	summary := controlAccountSummaryForID(s, acc.ID, *acc)
	s.controlOAuth.status.State = "succeeded"
	s.controlOAuth.status.Account = &summary
	EmitExternalControlAction(s, "account_login", fmt.Sprintf("外部 AI 已登录账号 %s", acc.Profile.Email), "")
}

// GetControlOAuthStatus 返回最近一次外部 AI OAuth 流程状态。
func GetControlOAuthStatus(s *StudioService) model.ControlOAuthStatus {
	if s == nil {
		return model.ControlOAuthStatus{State: "idle"}
	}
	return s.controlOAuth.snapshot()
}

// SubmitControlOAuthCode 提交浏览器回调 URL 或授权码，完成外部 AI 发起的 OAuth 流程。
func SubmitControlOAuthCode(s *StudioService, rawInput string) (model.ControlOAuthStatus, error) {
	if s == nil {
		return model.ControlOAuthStatus{}, fmt.Errorf("服务未初始化")
	}
	acc, err := s.SubmitOAuthCode(rawInput)
	if err != nil {
		return model.ControlOAuthStatus{}, err
	}
	summary := controlAccountSummaryForID(s, acc.ID, *acc)
	s.controlOAuth.mu.Lock()
	s.controlOAuth.status.State = "succeeded"
	s.controlOAuth.status.CompletedAt = time.Now().UnixMilli()
	s.controlOAuth.status.Error = ""
	s.controlOAuth.status.Account = &summary
	out := s.controlOAuth.status
	s.controlOAuth.mu.Unlock()
	EmitExternalControlAction(s, "account_login", fmt.Sprintf("外部 AI 已登录账号 %s", acc.Profile.Email), "")
	return out, nil
}

// CancelControlOAuth 取消当前进行中的 Google OAuth 授权流程。
func CancelControlOAuth(s *StudioService) model.ControlOAuthStatus {
	if s == nil {
		return model.ControlOAuthStatus{State: "idle"}
	}
	s.CancelOAuthFlow()
	s.controlOAuth.mu.Lock()
	if s.controlOAuth.status.State == "pending" {
		s.controlOAuth.status.State = "cancelled"
		s.controlOAuth.status.CompletedAt = time.Now().UnixMilli()
	}
	out := s.controlOAuth.status
	s.controlOAuth.mu.Unlock()
	if out.State == "" {
		out.State = "idle"
	}
	return out
}

func controlAccountSummaryForID(s *StudioService, id string, fallback model.AccountInfo) model.ControlAccountSummary {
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
		HasUsableCredential: fallback.HasUsableCredential,
		HasRefreshToken:     fallback.HasRefreshToken,
	}
}
