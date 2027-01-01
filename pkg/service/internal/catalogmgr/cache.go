package catalogmgr

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/catalog"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type catalogCache struct {
	Source catalog.Source `json:"source"`
	Body   string         `json:"body"`
}

// readCache 将磁盘快照绑定到本进程当前选择代次。
// 代次只对本进程有效。任一宿主识别出新构建号或补齐 CL 后须重拉，旧缓存可能只有部分对话模型。
func (s *Service) readCache() (catalogCache, bool) {
	if s == nil || s.Paths == nil {
		return catalogCache{}, false
	}
	current := s.Source()
	if current.AccountID == "" {
		return catalogCache{}, false
	}
	data, err := os.ReadFile(s.Paths.OfficialCatalogCacheFile())
	var cached catalogCache
	if err != nil || json.Unmarshal(data, &cached) != nil || strings.TrimSpace(cached.Body) == "" ||
		cached.Source.Host != current.Host || cached.Source.AccountID != current.AccountID ||
		(current.HostBuild.Version != "" && cached.Source.HostBuild != current.HostBuild) {
		return catalogCache{}, false
	}
	cached.Source = current
	return cached, current == s.Source()
}

func SaveCache(paths *store.AppDataPaths, rawBody string, source catalog.Source) {
	if paths == nil || strings.TrimSpace(rawBody) == "" {
		return
	}
	cachePath := paths.OfficialCatalogCacheFile()
	if err := os.MkdirAll(filepath.Dir(cachePath), 0700); err != nil {
		return
	}
	data, err := json.Marshal(catalogCache{Source: source, Body: rawBody})
	if err == nil {
		_ = store.WriteFileAtomically(cachePath, data, true)
	}
}

// IdentitySnapshot 只读当前来源的完整身份和角色信息。磁盘解析期间可能发生切号，返回前须复核来源。
func (s *Service) IdentitySnapshot() model.OfficialCatalogSnapshot {
	if s != nil && s.Probe != nil {
		snap, identities := s.Probe.ReadOnlySnapshot()
		if len(snap.Models) > 0 {
			snap.Models = identities // 包含隐藏条目，旧快照不得将其恢复为可选模型。
			return snap
		}
	}
	if cached, ok := s.readCache(); ok {
		snap, identities := catalog.ParseCatalog(cached.Body)
		snap.Models = identities
		if cached.Source == s.Source() {
			return snap
		}
	}
	return model.OfficialCatalogSnapshot{}
}

func (s *Service) LoadCache() {
	if s.Paths == nil || s.Probe == nil {
		return
	}
	if cached, ok := s.readCache(); ok {
		// 禁用名单不参与目录过滤：接口返回的官方模型（含用户已禁用的）都要保留在目录里。
		if _, err := s.Probe.LoadDiskCatalogForSource(cached.Body, nil, cached.Source); err != nil {
			return
		}
		if reg := s.Identities; reg != nil {
			reg.LearnFromCatalogModels(s.Probe.IdentityModels())
		}
		reconcileCustomRuntimeModelIDs(s)
	}
}

func reconcileCustomRuntimeModelIDs(s *Service) {
	if err := s.PersistRuntimeIDs(s.Probe.OfficialRuntimeModelIDs()); err != nil {
		log.Printf("[ModelCatalog] 保存自定义模型运行期槽位失败: %v", err)
	}
}

func (s *Service) PersistRuntimeIDs(officialIDs map[string]bool) error {
	if s.Config == nil || len(officialIDs) == 0 {
		return nil
	}
	s.Prices.CommitMu.Lock()
	defer s.Prices.CommitMu.Unlock()
	changed, err := s.Config.ReconcileCustomRuntimeModelIDs(officialIDs)
	if err != nil || !changed {
		return err
	}
	if s.Events != nil {
		s.Events.NotifyConfigChanged()
	}
	return nil
}

func (s *Service) LearnStoredQuotas() {
	reg, accountStore := s.Identities, s.Accounts
	if accountStore == nil || reg == nil {
		return
	}
	quotas := accountStore.QuotasSnapshotReadOnly()
	for _, key := range slices.Sorted(maps.Keys(quotas)) {
		reg.LearnFromQuotaSnapshot(quotas[key])
	}
}
