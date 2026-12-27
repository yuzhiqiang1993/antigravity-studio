package customize

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

const snapshotFile = "theme_gallery.v1.json"

func (g *gallery) saveSnapshot(cloud model.CommunityThemeCatalog) {
	svc, lang := g.Svc, g.Lang
	g.Load("theme-snapshot", func() error {
		saveCatalog(svc.GetAppInfo().DataDir, lang, cloud)
		return nil
	}, nil)
}

type snapshot struct {
	Language string                      `json:"language"`
	Saved    time.Time                   `json:"saved"`
	Catalog  model.CommunityThemeCatalog `json:"catalog"`
}

// 冷启动快照只用于展示。去掉镜像地址及安装状态，安装与更新仍由服务重新匹配并校验摘要。
func saveCatalog(dir, lang string, cloud model.CommunityThemeCatalog) {
	if !filepath.IsAbs(dir) || cloud.Error != "" || len(cloud.Themes) == 0 {
		return
	}
	cloud.SourceBase = ""
	cloud.Themes = slices.Clone(cloud.Themes)
	for i := range cloud.Themes {
		item := &cloud.Themes[i]
		item.ArchiveURL, item.ArchiveFallback, item.CoverURL, item.CoverFallback = "", "", "", ""
		clearInstallation(item)
	}
	data, err := json.Marshal(snapshot{lang, time.Now(), cloud})
	if err == nil && len(data) <= 4<<20 {
		_ = store.WriteFileAtomically(filepath.Join(dir, snapshotFile), data, true)
	}
}
func clearInstallation(item *model.CommunityThemeItem) {
	item.InstalledPackID, item.InstalledVersion, item.ActiveHostMode = "", "", ""
	item.InstalledInApp, item.ActiveInHost, item.HasUpdate = false, false, false
}

func readCatalog(root *os.Root, lang string) *model.CommunityThemeCatalog {
	var snap snapshot
	if json.Unmarshal(readAsset(root, snapshotFile, 4<<20), &snap) != nil || snap.Language != lang || len(snap.Catalog.Themes) == 0 {
		return nil
	}
	if age := time.Since(snap.Saved); age < -time.Minute || age > 7*24*time.Hour {
		return nil
	}
	for i := range snap.Catalog.Themes {
		clearInstallation(&snap.Catalog.Themes[i])
	}
	snap.Catalog.FromCache = true
	return &snap.Catalog
}
