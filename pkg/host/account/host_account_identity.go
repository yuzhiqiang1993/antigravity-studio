package account

import (
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func normalizeObservedHostType(hostType model.HostType) model.HostType {
	if hostType == model.HostTypeExtension {
		return model.HostTypeVSCode
	}
	switch hostType {
	case model.HostTypeApp, model.HostTypeIDE, model.HostTypeCLI, model.HostTypeVSCode:
		return hostType
	default:
		return ""
	}
}

func (s *HostAccountSyncService) canonicalObservedHost(hostType model.HostType) (model.HostType, bool) {
	if s == nil {
		return "", false
	}
	hostType = normalizeObservedHostType(hostType)
	if hostType == "" {
		return "", false
	}
	return hostType, true
}

// ObservedHostEmail 返回由网关真实流量或切号事务观测到的宿主运行态邮箱。
func (s *HostAccountSyncService) ObservedHostEmail(hostType model.HostType) string {
	hostType, ok := s.canonicalObservedHost(hostType)
	if !ok {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.observedByHost[hostType].email
}

// RecordObservedHostEmail 从网关入站请求补充宿主登录态。
func (s *HostAccountSyncService) RecordObservedHostEmail(hostType model.HostType, email string) {
	s.recordHostEmail(hostType, email, false)
}

// RecordConfirmedHostEmail 仅用于已核验宿主运行态的切号结果。
func (s *HostAccountSyncService) RecordConfirmedHostEmail(hostType model.HostType, email string) {
	s.recordHostEmail(hostType, email, true)
}

func (s *HostAccountSyncService) recordHostEmail(hostType model.HostType, email string, confirmed bool) {
	hostType, ok := s.canonicalObservedHost(hostType)
	email = strings.TrimSpace(email)
	if !ok || !model.IsValidAccountEmail(email) {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if s.syncBlockedErr != nil || s.switching {
		s.mu.Unlock()
		return
	}
	// 旧进程的请求和异步邮箱解析可能在切号结束后才到达。
	if confirmed {
		s.confirmedByHost[hostType] = hostAccountActivity{email: email, at: now}
	} else if last := s.confirmedByHost[hostType]; now.Sub(last.at) <= hostActiveGracePeriod && !strings.EqualFold(last.email, email) {
		s.mu.Unlock()
		return
	}
	if s.observedByHost == nil {
		s.observedByHost = make(map[model.HostType]hostAccountActivity)
	}
	if s.activeByHost == nil {
		s.activeByHost = make(map[model.HostType]hostAccountActivity)
	}
	prevObserved := s.observedByHost[hostType].email
	prevActive := s.activeByHost[hostType]
	prevIDE, prevAppCli := s.ideActiveEmail, s.appCliActiveEmail
	s.observedByHost[hostType] = hostAccountActivity{email: email, at: now}
	shouldPersist := s.recordPersistedObservedLocked(hostType, email, now)

	activeChanged := !strings.EqualFold(prevObserved, email)
	if hostType == model.HostTypeIDE {
		activeChanged = activeChanged || !strings.EqualFold(prevIDE, email) || now.Sub(s.ideActiveAt) > hostActiveGracePeriod
		s.ideActiveEmail = email
		s.ideActiveAt = now
	} else {
		activeChanged = activeChanged || !strings.EqualFold(prevActive.email, email) || now.Sub(prevActive.at) > hostActiveGracePeriod
		s.activeByHost[hostType] = hostAccountActivity{email: email, at: now}
		if hostType == model.HostTypeApp || (hostType == model.HostTypeCLI && s.activeByHost[model.HostTypeApp].email == "") {
			activeChanged = activeChanged || !strings.EqualFold(prevAppCli, email) || now.Sub(s.appCliActiveAt) > hostActiveGracePeriod
			s.appCliActiveEmail = email
			s.appCliActiveAt = now
		}
	}
	nextIDE, nextAppCli := s.ideActiveEmail, s.appCliActiveEmail
	onChanged := s.onActiveChanged
	hostManager := s.hostManager
	s.mu.Unlock()

	if shouldPersist {
		s.persistObservedState()
	}
	if activeChanged {
		if hostManager != nil {
			hostManager.InvalidateDetectCache()
		}
		if onChanged != nil {
			onChanged(nextIDE, nextAppCli)
		}
	}
}

// ActiveEmails 返回当前（含宽限期）的宿主活跃邮箱。
func (s *HostAccountSyncService) ActiveEmails() (ideEmail, appCliEmail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.activeEmailsLocked(time.Now())
}

func (s *HostAccountSyncService) activeEmailsLocked(now time.Time) (ideEmail, appCliEmail string) {
	ideEmail = s.ideActiveEmail
	appCliEmail = s.appCliActiveEmail
	if ideEmail != "" && !s.ideActiveAt.IsZero() && now.Sub(s.ideActiveAt) > hostActiveGracePeriod {
		ideEmail = ""
	}
	if appCliEmail != "" && !s.appCliActiveAt.IsZero() && now.Sub(s.appCliActiveAt) > hostActiveGracePeriod {
		appCliEmail = ""
	}
	return ideEmail, appCliEmail
}

// ActiveHostEmails 按实际宿主提供运行态邮箱；app_cli 仅保留为旧界面的聚合别名。
func (s *HostAccountSyncService) ActiveHostEmails() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	ide, appCli := s.activeEmailsLocked(now)
	result := map[string]string{"ide": ide, "app_cli": appCli, "app": "", "cli": "", "vscode": ""}
	for hostType, activity := range s.activeByHost {
		if now.Sub(activity.at) <= hostActiveGracePeriod {
			result[hostType] = activity.email
		}
	}
	return result
}
