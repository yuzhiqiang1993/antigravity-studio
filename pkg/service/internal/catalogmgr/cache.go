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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

type Cache struct {
	Source catalog.Source `json:"source"`
	Body   string         `json:"body"`
}

// ReadCache 将磁盘快照绑定到本进程当前选择代次。
// 磁盘来源只比较宿主和账号；Generation 仅用于阻止本进程的在途旧请求提交。
func (s *Service) ReadCache() (Cache, bool) {
	if s == nil || s.Paths == nil {
		return Cache{}, false
	}
	current := s.Source()
	if current.AccountID == "" {
		return Cache{}, false
	}
	data, err := os.ReadFile(s.Paths.OfficialCatalogCacheFile())
	var cached Cache
	if err != nil || json.Unmarshal(data, &cached) != nil || strings.TrimSpace(cached.Body) == "" ||
		cached.Source.Host != current.Host || cached.Source.AccountID != current.AccountID {
		return Cache{}, false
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
	data, err := json.Marshal(Cache{Source: source, Body: rawBody})
	if err == nil {
		_ = store.WriteFileAtomically(cachePath, data, true)
	}
}

func (s *Service) LoadCache() {
	if s.Paths == nil || s.Probe == nil {
		return
	}
	if cached, ok := s.ReadCache(); ok {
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
		s.Events.EmitConfigChanged(s.GetConfig())
	}
	return nil
}

func (s *Service) LearnStoredQuotas() {
	reg, accountStore := s.Identities, s.Accounts
	if accountStore == nil || reg == nil {
		return
	}
	quotas := accountStore.GetQuotas()
	for _, key := range slices.Sorted(maps.Keys(quotas)) {
		reg.LearnFromQuotaSnapshot(quotas[key])
	}
}
