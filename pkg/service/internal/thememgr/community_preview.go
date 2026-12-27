package thememgr

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"strings"
	"sync"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/themes"
)

// 每个主题只保存一张封面。快照命中时不等待索引、统计或插件扫描，网络地址只信任服务持有的索引。
func (s *Service) CommunityThemeCover(ctx context.Context, id, digest string) (string, error) {
	if len(digest) != 64 {
		return "", os.ErrNotExist
	}
	key := communityRegistryCacheKey(s.studioLocaleTag())
	id = normalizeCommunityLookupKey(id)
	file := s.themeCacheFile(key+"|"+id, ".cover")
	if cached := readThemeCover(file, digest); cached != "" {
		return cached, nil
	}
	communityCacheMu.RLock()
	rec, ok := communityCache.records[id]
	match := ok && communityCache.key == key && rec.Item.SHA256 == digest
	communityCacheMu.RUnlock()
	if !match {
		return "", os.ErrNotExist
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.opContext(), cancel)
	defer stop()
	data, mime, err := themes.FetchCommunityCover(ctx, s.HTTPTransport, rec.Item)
	if err != nil {
		return "", err
	}
	if file != "" {
		header := []byte(digest + "\n" + mime + "\n")
		file.Save(append(header, data...))
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func readThemeCover(file themeCacheFile, digest string) string {
	raw := file.Load(themes.MaxRasterWallpaperSize + 128)
	hash, rest, _ := bytes.Cut(raw, []byte("\n"))
	format, data, ok := bytes.Cut(rest, []byte("\n"))
	if !ok || string(hash) != digest || len(format) > 16 {
		return ""
	}
	ext := "." + strings.TrimPrefix(string(format), "image/")
	if string(format) == "image/svg+xml" {
		ext = ".svg"
	}
	mime, err := themes.ValidateWallpaperBytes(ext, data)
	if err != nil || mime != string(format) {
		return ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

const maxCommunityPreviewCache = 6

type communityPreviewCacheEntry struct {
	key  string
	pack model.EditableThemePack
}

var (
	communityPreviewCacheMu sync.Mutex
	communityPreviewCache   []communityPreviewCacheEntry
)

// PreviewCommunityTheme 加载社区主题的完整只读预览结构：
// 本机已安装同版本时直读插件目录；否则优先命中进程内预览缓存，最后再下载 .agtheme 解压。
func (s *Service) PreviewCommunityTheme(themeID string) (model.EditableThemePack, error) {
	lookupKey := normalizeCommunityLookupKey(themeID)
	if lookupKey == "" {
		return model.EditableThemePack{}, fmt.Errorf("无效的社区主题 ID %q", themeID)
	}
	rec, err := s.resolveCommunityRecord(lookupKey)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	targetLocale := s.studioLocaleTag()
	if pack, ok := s.loadInstalledCommunityPreview(rec, targetLocale); ok {
		return pack, nil
	}
	cacheKey := communityPreviewCacheKey(rec.Item.SHA256, targetLocale)
	if cached, ok := readCommunityPreviewCache(cacheKey); ok {
		return cached, nil
	}
	rec.ArchiveCache = s.themeCacheFile(rec.Item.ID, ".agtheme")
	pack, err := themes.DownloadAndPreviewCommunityTheme(s.opContext(), s.HTTPTransport, rec, targetLocale)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	writeCommunityPreviewCache(cacheKey, pack)
	return pack, nil
}

func (s *Service) loadInstalledCommunityPreview(
	rec themes.CommunityRegistryRecord,
	targetLocale string,
) (model.EditableThemePack, bool) {
	installed, ok := s.findInstalledCommunityPack(rec.Item)
	if !ok || installed.Directory == "" || themes.CompareThemeVersions(rec.Item.Version, installed.Version) != 0 {
		return model.EditableThemePack{}, false
	}
	packID := rec.Item.ID
	if packID == "" {
		packID = installed.PackID
	}
	pack, err := themes.LoadEditableDirectory(installed.Directory, model.ThemeSourceCommunity, packID)
	if err != nil {
		return model.EditableThemePack{}, false
	}
	pack.Directory = ""
	if pack.Manifest.UID == "" && rec.Item.UID != "" {
		pack.Manifest.UID = rec.Item.UID
	}
	if pack.Manifest.Slug == "" && rec.Item.Slug != "" {
		pack.Manifest.Slug = rec.Item.Slug
	}
	themes.LocalizeEditablePack(&pack, targetLocale, rec.I18n)
	return pack, true
}

func communityPreviewCacheKey(sha256Hex, targetLocale string) string {
	cleanHash := strings.ToLower(strings.TrimSpace(sha256Hex))
	if cleanHash == "" {
		return ""
	}
	locale := themes.NormalizeLocaleTag(targetLocale)
	if locale == "" {
		locale = "en"
	}
	return cleanHash + "|" + locale
}

func readCommunityPreviewCache(key string) (model.EditableThemePack, bool) {
	if key == "" {
		return model.EditableThemePack{}, false
	}
	communityPreviewCacheMu.Lock()
	defer communityPreviewCacheMu.Unlock()
	for i, entry := range communityPreviewCache {
		if entry.key != key {
			continue
		}
		if i > 0 {
			copy(communityPreviewCache[1:i+1], communityPreviewCache[0:i])
			communityPreviewCache[0] = entry
		}
		return cloneEditableThemePack(entry.pack), true
	}
	return model.EditableThemePack{}, false
}

func writeCommunityPreviewCache(key string, pack model.EditableThemePack) {
	if key == "" {
		return
	}
	communityPreviewCacheMu.Lock()
	defer communityPreviewCacheMu.Unlock()
	cloned := cloneEditableThemePack(pack)
	for i, entry := range communityPreviewCache {
		if entry.key == key {
			copy(communityPreviewCache[1:i+1], communityPreviewCache[0:i])
			communityPreviewCache[0] = communityPreviewCacheEntry{key: key, pack: cloned}
			return
		}
	}
	communityPreviewCache = append([]communityPreviewCacheEntry{{key: key, pack: cloned}}, communityPreviewCache...)
	if len(communityPreviewCache) > maxCommunityPreviewCache {
		communityPreviewCache = communityPreviewCache[:maxCommunityPreviewCache]
	}
}

func cloneEditableThemePack(src model.EditableThemePack) model.EditableThemePack {
	out := src
	out.Manifest.I18n = themes.CloneThemeI18n(src.Manifest.I18n)
	if len(src.Variants) > 0 {
		out.Variants = append([]model.EditableThemeVariant(nil), src.Variants...)
	}
	if len(src.WallpaperURLs) > 0 {
		out.WallpaperURLs = maps.Clone(src.WallpaperURLs)
	}
	if len(src.PetSpriteURLs) > 0 {
		out.PetSpriteURLs = maps.Clone(src.PetSpriteURLs)
	}
	if len(src.Warnings) > 0 {
		out.Warnings = append([]string(nil), src.Warnings...)
	}
	return out
}
