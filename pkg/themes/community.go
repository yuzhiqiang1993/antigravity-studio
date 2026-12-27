package themes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	DefaultCommunityRepoURL     = model.ThemesRepositoryURL
	DefaultCommunitySubmitURL   = DefaultCommunityRepoURL + "/blob/main/CONTRIBUTING.md"
	DefaultCommunitySubmitURLEN = DefaultCommunityRepoURL + "/blob/main/CONTRIBUTING.en.md"
	EnvCommunityRegistryBaseURL = "ANTIGRAVITY_THEMES_REGISTRY_BASE_URL"

	maxCommunityRegistryBytes = 2 << 20
	communityRegistryTimeout  = 15 * time.Second
	communityDownloadTimeout  = 45 * time.Second
)

var defaultCommunityRegistryBases = []string{
	"https://cdn.jsdelivr.net/gh/yuzhiqiang1993/antigravity-themes@main",
	"https://raw.githubusercontent.com/yuzhiqiang1993/antigravity-themes/main",
}

// CommunityRegistryRecord 保留社区主题条目的展示摘要与完整 BCP 47 多语言字典，供按需安装与工坊预览复用。
type CommunityRegistryRecord struct {
	Item         model.CommunityThemeItem
	I18n         map[string]model.ThemeLocaleEntry
	SourcePath   string
	PrimaryBase  string
	FallbackBase string
	DefaultCover string
	// 仅在服务准备预览和安装时注入。缓存读出的字节同样需要校验。
	ArchiveCache interface {
		Load(limit int64) []byte
		Save(data []byte)
	} `json:"-"`
}

type rawCommunityAuthor struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	GitHub string `json:"github"`
	Avatar string `json:"avatar"`
}

func (a *rawCommunityAuthor) UnmarshalJSON(data []byte) error {
	var plain string
	if err := json.Unmarshal(data, &plain); err == nil {
		a.Name = strings.TrimSpace(plain)
		return nil
	}
	type alias rawCommunityAuthor
	var obj alias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	a.Name = strings.TrimSpace(obj.Name)
	a.URL = strings.TrimSpace(obj.URL)
	a.GitHub = strings.TrimSpace(obj.GitHub)
	a.Avatar = strings.TrimSpace(obj.Avatar)
	return nil
}

type rawCommunityContributor struct {
	Rank          int      `json:"rank"`
	CommunityRank int      `json:"community_rank"`
	IsOfficial    bool     `json:"is_official"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	GitHub        string   `json:"github"`
	URL           string   `json:"url"`
	AvatarURL     string   `json:"avatar_url"`
	ThemeCount    int      `json:"theme_count"`
	Downloads     int64    `json:"downloads"`
	Likes         int64    `json:"likes"`
	Favorites     int64    `json:"favorites"`
	Score         int64    `json:"score"`
	Themes        []string `json:"themes"`
}

type rawCommunityRegistry struct {
	SchemaVersion    int                       `json:"schema_version"`
	GeneratedAt      string                    `json:"generated_at"`
	Repository       string                    `json:"repository"`
	AvailableLocales []string                  `json:"available_locales,omitempty"`
	Contributors     []rawCommunityContributor `json:"contributors"`
	Themes           []rawCommunityThemeRow    `json:"themes"`
}

type rawCommunityThemeRow struct {
	ID              string                            `json:"id"`
	UID             string                            `json:"uid"`
	Slug            string                            `json:"slug"`
	LegacyID        string                            `json:"legacy_id"`
	AuthorKey       string                            `json:"author_key"`
	SourcePath      string                            `json:"source_path"`
	Name            string                            `json:"name"`
	DisplayName     string                            `json:"display_name"`
	DisplayNameZH   string                            `json:"display_name_zh"`
	Description     string                            `json:"description"`
	DescriptionZH   string                            `json:"description_zh"`
	I18n            map[string]model.ThemeLocaleEntry `json:"i18n,omitempty"`
	Version         string                            `json:"version"`
	Author          rawCommunityAuthor                `json:"author"`
	Homepage        string                            `json:"homepage"`
	Repository      string                            `json:"repository"`
	Tags            []string                          `json:"tags"`
	HasLight        bool                              `json:"has_light"`
	HasDark         bool                              `json:"has_dark"`
	HasWallpaper    bool                              `json:"has_wallpaper"`
	HasComposerPet  bool                              `json:"has_composer_pet"`
	CoverPath       string                            `json:"cover_path"`
	CoverRendering  string                            `json:"cover_rendering"`
	CoverBackground string                            `json:"cover_background"`
	ArchivePath     string                            `json:"archive_path"`
	SHA256          string                            `json:"sha256"`
	SizeBytes       int64                             `json:"size_bytes"`
	Downloads       int64                             `json:"downloads"`
	RecentDownloads int64                             `json:"recent_downloads"`
	Likes           int64                             `json:"likes"`
	Favorites       int64                             `json:"favorites"`
	PublishedAt     string                            `json:"published_at"`
	UpdatedAt       string                            `json:"updated_at"`
	Variants        []rawCommunityVariantRow          `json:"variants"`
}

type rawCommunityVariantRow struct {
	ID           string                    `json:"id"`
	Label        string                    `json:"label"`
	LabelZH      string                    `json:"label_zh"`
	Mode         string                    `json:"mode"`
	HasWallpaper bool                      `json:"has_wallpaper"`
	Preview      model.ThemePreviewPalette `json:"preview"`
}

// CommunityRegistryBases 返回当前生效的社区主题索引源列表（优先支持环境变量覆写，便于测试与自建镜像）。
func CommunityRegistryBases() []string {
	raw := strings.TrimSpace(os.Getenv(EnvCommunityRegistryBaseURL))
	if raw == "" {
		out := make([]string, len(defaultCommunityRegistryBases))
		copy(out, defaultCommunityRegistryBases)
		return out
	}
	var bases []string
	for _, part := range strings.Split(raw, ",") {
		cleaned := model.NormalizeHTTPBaseURL(part)
		if cleaned != "" {
			bases = append(bases, cleaned)
		}
	}
	if len(bases) == 0 {
		out := make([]string, len(defaultCommunityRegistryBases))
		copy(out, defaultCommunityRegistryBases)
		return out
	}
	return bases
}

// FetchCommunityRegistry 从公开社区仓库（带多源容灾）拉取主题广场清单，并按目标 BCP 47 语言完成本地化解析。
// 当仓库声明了按语种拆分的静态语言包（available_locales + i18n/<locale>.json）且主索引未内联该语种时，自动按需补拉该语言包。
func FetchCommunityRegistry(
	ctx context.Context,
	transport http.RoundTripper,
	targetLocale string,
	forceRefresh bool,
) (model.CommunityThemeCatalog, map[string]CommunityRegistryRecord, error) {
	bases, urls := buildRegistryCandidateURLs(CommunityRegistryBases(), forceRefresh)

	reqCtx, cancel := withDefaultTimeout(ctx, communityRegistryTimeout)
	defer cancel()

	// 实时统计接口与社区索引源完全独立，从第 0ms 并行拉取以省去整轮串行 RTT。
	type liveStatsResult struct {
		stats StudioThemeStats
		ok    bool
	}
	statsCh := make(chan liveStatsResult, 1)
	go func() {
		stats, ok := FetchCommunityLiveStats(reqCtx, transport, forceRefresh)
		statsCh <- liveStatsResult{stats: stats, ok: ok}
	}()

	_, parsed, hitIndex, err := fetchRegistryFromMirrors(reqCtx, transport, bases, urls, forceRefresh)
	if err != nil {
		cancel()
		return emptyCommunityCatalog(err.Error(), targetLocale), nil, err
	}

	primaryBase := bases[hitIndex]
	fallbackBase := ""
	for i, b := range bases {
		if i != hitIndex {
			fallbackBase = b
			break
		}
	}

	repoURL := sanitizeExternalURL(parsed.Repository)
	if repoURL == "" {
		repoURL = DefaultCommunityRepoURL
	}
	items := make([]model.CommunityThemeItem, 0, len(parsed.Themes))
	records := make(map[string]CommunityRegistryRecord, len(parsed.Themes)*2)
	seenKeys := make(map[string]bool, len(parsed.Themes))
	for _, row := range parsed.Themes {
		rec, ok := buildCommunityRecord(row, primaryBase, fallbackBase, targetLocale)
		if !ok {
			continue
		}
		dedupeKey := strings.ToLower(rec.Item.UID)
		if dedupeKey == "" {
			dedupeKey = strings.ToLower(rec.Item.ID)
		}
		if seenKeys[dedupeKey] {
			continue
		}
		seenKeys[dedupeKey] = true
		// v2 索引省略零计数。实时统计不可用时仍保留榜单、计数和排序。
		if parsed.SchemaVersion >= 2 && rec.Item.UID != "" {
			rec.Item.Reactions = &model.ThemeReactionCounts{Likes: max(0, row.Likes), Favorites: max(0, row.Favorites)}
		}
		items = append(items, rec.Item)
		records[strings.ToLower(rec.Item.ID)] = rec
		if rec.Item.UID != "" {
			records[strings.ToLower(rec.Item.UID)] = rec
		}
	}

	availableLocales := normalizeAvailableLocales(parsed.AvailableLocales)
	if matchedLocale := matchAvailableLocaleTag(availableLocales, targetLocale); matchedLocale != "" && needsLocalePatch(records, matchedLocale) {
		if patch := fetchCommunityLocalePatch(ctx, transport, primaryBase, fallbackBase, matchedLocale, forceRefresh); len(patch) > 0 {
			applyLocalePatchToCommunityItems(items, records, matchedLocale, patch, targetLocale)
		}
	}

	contributors := resolveCommunityContributors(parsed.Contributors, items)
	attachContributorRanks(items, contributors)
	statsRes := <-statsCh
	var liveDownloads map[string]int64
	if statsRes.ok {
		contributors = ApplyCommunityLiveStats(items, contributors, statsRes.stats)
		liveDownloads = statsRes.stats.Themes
	}

	return model.CommunityThemeCatalog{
		Repository:       repoURL,
		SubmitURL:        resolveCommunitySubmitURL(repoURL, targetLocale),
		SourceBase:       primaryBase,
		GeneratedAt:      strings.TrimSpace(parsed.GeneratedAt),
		FetchedAt:        time.Now().UTC().Format(time.RFC3339),
		AvailableLocales: availableLocales,
		LiveDownloads:    liveDownloads,
		Contributors:     contributors,
		Themes:           items,
	}, records, nil
}

// DownloadAndInstallCommunityTheme 下载社区 .agtheme、核对 SHA-256 并安全安装到 Antigravity 插件目录。
// 同时将多语言 i18n 字典合并落盘到 plugin.json，并按当前宿主语言写入单语 preset label。
func DownloadAndInstallCommunityTheme(
	ctx context.Context,
	transport http.RoundTripper,
	pluginsRoot string,
	rec CommunityRegistryRecord,
	hostLocale string,
) (model.ThemePackActionResult, error) {
	tmpArchive, cleanup, err := downloadVerifiedCommunityArchive(ctx, transport, rec)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	defer cleanup()

	res, err := InstallHostThemePluginWithIdentity(tmpArchive, pluginsRoot, rec.Item.ID, rec.Item.UID, rec.Item.Slug)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	cleanupMigratedLegacyPlugin(pluginsRoot, res.PackID, rec.Item)
	if len(rec.I18n) > 0 {
		_, _ = SyncPackHostLabelsForLocale(res.Directory, hostLocale, rec.I18n, false)
	}
	return res, nil
}

// DownloadAndPreviewCommunityTheme 下载社区 .agtheme、核对 SHA-256 并加载为只读可编辑结构，供 1:1 工坊预览与二创。
func DownloadAndPreviewCommunityTheme(
	ctx context.Context,
	transport http.RoundTripper,
	rec CommunityRegistryRecord,
	targetLocale string,
) (model.EditableThemePack, error) {
	tmpArchive, cleanupArchive, err := downloadVerifiedCommunityArchive(ctx, transport, rec)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	defer cleanupArchive()

	extractDir, err := os.MkdirTemp("", "studio-community-preview-*")
	if err != nil {
		return model.EditableThemePack{}, err
	}
	defer func() { _ = os.RemoveAll(extractDir) }()

	if err := ExtractArchive(tmpArchive, extractDir); err != nil {
		return model.EditableThemePack{}, err
	}
	report := ValidateDirectory(extractDir)
	if err := EnsureErrInvalidPack(report); err != nil {
		return model.EditableThemePack{}, err
	}
	packID := report.PackID
	if packID == "" {
		packID = rec.Item.ID
	}
	if len(rec.I18n) > 0 {
		_, _ = SyncPackHostLabelsForLocale(extractDir, targetLocale, rec.I18n, false)
	}
	pack, err := LoadEditableDirectory(extractDir, model.ThemeSourceCommunity, packID)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	pack.Directory = ""
	if pack.Manifest.UID == "" && rec.Item.UID != "" {
		pack.Manifest.UID = rec.Item.UID
	}
	if pack.Manifest.Slug == "" && rec.Item.Slug != "" {
		pack.Manifest.Slug = rec.Item.Slug
	}
	LocalizeEditablePack(&pack, targetLocale, rec.I18n)
	return pack, nil
}

func downloadVerifiedCommunityArchive(
	ctx context.Context,
	transport http.RoundTripper,
	rec CommunityRegistryRecord,
) (string, func(), error) {
	item := rec.Item
	expectedHash := strings.ToLower(strings.TrimSpace(item.SHA256))
	if !isValidSHA256Hex(expectedHash) {
		return "", nil, fmt.Errorf("社区主题 %q 缺少有效的 SHA-256 校验值，已拒绝下载", item.ID)
	}
	urls := collectCandidateURLs(item.ArchiveURL, item.ArchiveFallback)
	if len(urls) == 0 {
		return "", nil, fmt.Errorf("社区主题 %q 缺少有效的归档下载地址", item.ID)
	}

	reqCtx, cancel := withDefaultTimeout(ctx, communityDownloadTimeout)
	defer cancel()

	data, hashMismatch, err := verifiedArchiveBytes(reqCtx, transport, urls, expectedHash, rec)
	if err != nil {
		if hashMismatch {
			return "", nil, fmt.Errorf("社区主题 %q 校验失败（SHA-256 不匹配，镜像可能尚未同步最新版本）", item.ID)
		}
		return "", nil, fmt.Errorf("下载社区主题 %q 失败: %w", item.ID, err)
	}

	tmpDir, err := os.MkdirTemp("", "studio-community-dl-*")
	if err != nil {
		return "", nil, err
	}
	archivePath := filepath.Join(tmpDir, item.ID+ArchiveExtension)
	if err := os.WriteFile(archivePath, data, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", nil, err
	}
	return archivePath, func() { _ = os.RemoveAll(tmpDir) }, nil
}

func buildCommunityRecord(
	row rawCommunityThemeRow,
	primaryBase, fallbackBase, targetLocale string,
) (CommunityRegistryRecord, bool) {
	id := SanitizePackID(row.ID)
	if id == "" {
		id = SanitizePackID(row.Name)
	}
	archiveRel, ok := validateRelativeRegistryPath(row.ArchivePath)
	if id == "" || !ok || !isValidSHA256Hex(row.SHA256) {
		return CommunityRegistryRecord{}, false
	}

	baseDisplay := strings.TrimSpace(row.DisplayName)
	if baseDisplay == "" {
		baseDisplay = id
	}
	baseDesc := strings.TrimSpace(row.Description)
	i18n := buildCommunityRowI18n(row, baseDisplay, baseDesc)
	variants := buildCommunityVariants(row.Variants, i18n, targetLocale)

	coverPath := resolveCommunityLocalizedCoverPath(row.SourcePath, row.CoverPath, i18n, targetLocale)
	coverURL, coverFallback := buildAssetMirrorURLs(primaryBase, fallbackBase, coverPath)
	archiveURL, archiveFallback := buildAssetMirrorURLs(primaryBase, fallbackBase, archiveRel)
	authorName, authorURL, authorGH, authorAvatar := resolveAuthorFields(row.Author)
	authorKey := sanitizeSlugSegment(row.AuthorKey, 48)
	if authorKey == "" {
		authorKey = ResolveAuthorKey(authorName, authorURL, authorGH)
	}
	slug := SanitizePackID(row.Slug)
	if slug == "" {
		slug = id
	}
	uid := NormalizeThemeUID(row.UID)
	if uid == "" {
		uid, _, _ = BuildCanonicalThemeIdentity(authorKey, slug)
	}
	legacyID := SanitizePackID(row.LegacyID)
	downloads := row.Downloads
	if downloads < 0 {
		downloads = 0
	}

	item := model.CommunityThemeItem{
		ID:              id,
		UID:             uid,
		Slug:            slug,
		LegacyID:        legacyID,
		AuthorKey:       authorKey,
		Name:            id,
		DisplayName:     baseDisplay,
		Description:     baseDesc,
		Version:         strings.TrimSpace(row.Version),
		AuthorName:      authorName,
		AuthorURL:       authorURL,
		AuthorGitHub:    authorGH,
		AuthorAvatar:    authorAvatar,
		IsOfficial:      isOfficialCommunityAuthor(authorKey, authorGH),
		Homepage:        sanitizeExternalURL(row.Homepage),
		Repository:      sanitizeExternalURL(row.Repository),
		Tags:            cleanTagSlice(row.Tags),
		HasLight:        row.HasLight,
		HasDark:         row.HasDark,
		HasWallpaper:    row.HasWallpaper,
		HasComposerPet:  row.HasComposerPet,
		CoverURL:        coverURL,
		CoverFallback:   coverFallback,
		CoverRendering:  normalizeRendering(row.CoverRendering),
		CoverBackground: strings.TrimSpace(row.CoverBackground),
		ArchiveURL:      archiveURL,
		ArchiveFallback: archiveFallback,
		SHA256:          strings.ToLower(strings.TrimSpace(row.SHA256)),
		SizeBytes:       row.SizeBytes,
		Downloads:       downloads,
		RecentDownloads: max(0, row.RecentDownloads),
		PublishedAt:     strings.TrimSpace(row.PublishedAt),
		UpdatedAt:       strings.TrimSpace(row.UpdatedAt),
		I18n:            CloneThemeI18n(i18n),
		Variants:        variants,
	}
	applyLocalizedCommunityItem(&item, targetLocale)
	return CommunityRegistryRecord{
		Item:         item,
		I18n:         i18n,
		SourcePath:   strings.TrimSpace(row.SourcePath),
		PrimaryBase:  primaryBase,
		FallbackBase: fallbackBase,
		DefaultCover: strings.TrimSpace(row.CoverPath),
	}, true
}

func buildCommunityRowI18n(row rawCommunityThemeRow, baseDisplay, baseDesc string) map[string]model.ThemeLocaleEntry {
	legacy := make(map[string]model.ThemeLocaleEntry, 2)
	enLabels := make(map[string]string, len(row.Variants))
	zhLabels := make(map[string]string, len(row.Variants))
	for _, v := range row.Variants {
		mode := normalizeThemeModeValue(v.Mode)
		if lbl := strings.TrimSpace(v.Label); lbl != "" {
			enLabels[mode] = lbl
		}
		if lblZH := strings.TrimSpace(v.LabelZH); lblZH != "" {
			zhLabels[mode] = lblZH
		}
	}
	legacy["en"] = model.ThemeLocaleEntry{
		DisplayName: baseDisplay,
		Description: baseDesc,
		Labels:      enLabels,
	}
	if strings.TrimSpace(row.DisplayNameZH) != "" || strings.TrimSpace(row.DescriptionZH) != "" || len(zhLabels) > 0 {
		legacy["zh-CN"] = model.ThemeLocaleEntry{
			DisplayName: strings.TrimSpace(row.DisplayNameZH),
			Description: strings.TrimSpace(row.DescriptionZH),
			Labels:      zhLabels,
		}
	}
	return MergeThemeI18n(SanitizeThemeI18n(legacy), row.I18n)
}

func buildCommunityVariants(
	rows []rawCommunityVariantRow,
	i18n map[string]model.ThemeLocaleEntry,
	targetLocale string,
) []model.ThemeVariantSummary {
	variants := make([]model.ThemeVariantSummary, 0, len(rows))
	for _, v := range rows {
		mode := normalizeThemeModeValue(v.Mode)
		id := strings.TrimSpace(v.ID)
		fallback := strings.TrimSpace(v.Label)
		shown := ResolveLocalizedVariantLabel(i18n, id, mode, fallback, targetLocale)
		variants = append(variants, model.ThemeVariantSummary{
			ID:           id,
			Label:        shown,
			Mode:         mode,
			HasWallpaper: v.HasWallpaper,
			Preview:      v.Preview,
		})
	}
	return variants
}

func resolveCommunitySubmitURL(repoURL, targetLocale string) string {
	base := strings.TrimRight(strings.TrimSpace(repoURL), "/")
	if base == "" {
		if isChineseLocaleTag(targetLocale) {
			return DefaultCommunitySubmitURL
		}
		return DefaultCommunitySubmitURLEN
	}
	if isChineseLocaleTag(targetLocale) {
		return base + "/blob/main/CONTRIBUTING.md"
	}
	return base + "/blob/main/CONTRIBUTING.en.md"
}

func emptyCommunityCatalog(errMsg, targetLocale string) model.CommunityThemeCatalog {
	return model.CommunityThemeCatalog{
		Repository: DefaultCommunityRepoURL,
		SubmitURL:  resolveCommunitySubmitURL(DefaultCommunityRepoURL, targetLocale),
		Error:      strings.TrimSpace(errMsg),
		Themes:     []model.CommunityThemeItem{},
	}
}
