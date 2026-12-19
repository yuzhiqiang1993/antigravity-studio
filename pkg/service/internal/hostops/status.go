package hostops

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// GetHosts 扫描并返回宿主环境探测状态
func (s *Service) GetHosts() []model.HostDetailedStatus {
	return s.getHosts(false)
}

// RefreshHosts 强制重新扫描宿主环境探测状态（绕过缓存，保证实时一致性）
func (s *Service) RefreshHosts() []model.HostDetailedStatus {
	return s.getHosts(true)
}

// getHosts 探测宿主状态；fresh 为 true 时绕过探测缓存（强一致场景）。
func (s *Service) getHosts(fresh bool) []model.HostDetailedStatus {
	return s.Detect(s.Tasks.OperationContext(), fresh)
}

func (s *Service) syncPaths() {
	if s.Manager != nil && s.Config != nil {
		if snap := s.Config.ReadOnlySnapshot(); snap != nil {
			s.Manager.SetCustomPaths(snap.CustomHostPaths)
		}
	}
}

func (s *Service) Detect(ctx context.Context, fresh bool) []model.HostDetailedStatus {
	if s.Manager == nil {
		return nil
	}
	s.syncPaths()
	port := s.GatewayPort()
	var hosts []model.HostDetailedStatus
	var err error
	if fresh {
		hosts, err = s.Manager.DetectAllFreshContext(ctx, port)
	} else {
		hosts, err = s.Manager.DetectAllContext(ctx, port)
	}
	if len(hosts) > 0 {
		if err != nil && ctx.Err() == nil {
			log.Printf("[Host] detect: %v", err)
		}
		s.Routes.EnrichAndSync(hosts, port)
		s.Observe(hosts)
		return hosts
	}
	if ctx.Err() == nil {
		if fallback := s.Supervisor.ObservedSnapshot(); len(fallback) > 0 {
			log.Printf("[Host] detect: %v (fallback to last observed snapshot)", err)
			return fallback
		}
		if err != nil {
			log.Printf("[Host] detect: %v", err)
		}
	}
	return hosts
}

// HostPathExists 判定自定义宿主路径是否真实存在（文件或目录）。
//
// 供设置页在用户手输路径时给三态提示，避免保存后才在探测阶段静默失效。
func (s *Service) HostPathExists(targetPath string) bool {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return false
	}
	_, err := os.Stat(trimmed)
	return err == nil
}

func versionKey(ht model.HostType) string {
	if ht == model.HostTypeVSCode {
		return model.HostTypeExtension
	}
	return string(ht)
}

const versionCheckTimeout = 10 * time.Second

// CheckHostVersions 强制或非强制检测所有宿主组件最新版本
func (s *Service) CheckHostVersions(force bool) []model.HostDetailedStatus {
	// 强制刷新时绕过探测缓存，避免拿到上一次采样的版本号做比较。
	hosts := s.getHosts(force)
	if s.Manager != nil && s.Manager.GetVersionChecker() != nil {
		versions := make(map[string]string, len(hosts))
		for _, h := range hosts {
			key := versionKey(h.Type)
			versions[key] = h.Version
		}
		ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), versionCheckTimeout)
		defer cancel()
		results := s.Manager.GetVersionChecker().CheckAll(ctx, versions, force)
		for i := range hosts {
			key := versionKey(hosts[i].Type)
			if verInfo, ok := results[key]; ok && verInfo.LatestVersion != "" {
				hosts[i].LatestVersion = verInfo.LatestVersion
				hosts[i].HasUpdate = verInfo.HasUpdate
				hosts[i].RolloutPercent = verInfo.RolloutPercent
				hosts[i].VersionUpdateURL = verInfo.ReleaseURL
			}
		}
		s.Manager.InvalidateDetectCache()
	}
	return hosts
}

func StatusEvent(item model.HostDetailedStatus, port int) model.HostStatusEvent {
	localKeyActive := item.LocalGeminiApiKeyActive
	return model.HostStatusEvent{
		HostType:                item.Type,
		Name:                    item.Name,
		IsInstalled:             item.IsInstalled,
		InstallPath:             item.InstallPath,
		Version:                 item.Version,
		IsRunning:               item.IsRunning,
		IntegrationState:        string(item.IntegrationState),
		RuntimeRouteState:       string(item.RuntimeRouteState),
		RestartRequired:         item.RestartRequired,
		PassthroughActive:       item.PassthroughActive,
		LocalGeminiApiKeyActive: &localKeyActive,
		LocalGeminiApiKeySource: item.LocalGeminiApiKeySource,
		Port:                    port,
	}
}
