package themes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	DefaultCommunityRepoURL     = "https://github.com/yuzhiqiang1993/antigravity-themes"
	DefaultCommunitySubmitURL   = "https://github.com/yuzhiqiang1993/antigravity-themes/issues/new?template=submit-theme.yml"
	EnvCommunityRegistryBaseURL = "ANTIGRAVITY_THEMES_REGISTRY_BASE_URL"

	maxCommunityRegistryBytes = 2 << 20
	communityRegistryTimeout  = 15 * time.Second
	communityDownloadTimeout  = 45 * time.Second
)

var defaultCommunityRegistryBases = []string{
	"https://cdn.jsdelivr.net/gh/yuzhiqiang1993/antigravity-themes@main",
	"https://raw.githubusercontent.com/yuzhiqiang1993/antigravity-themes/main",
}

// CommunityRegistryRecord 保留社区主题条目的展示摘要与双语元信息，供按需安装与工坊预览复用。
type CommunityRegistryRecord struct {
	Item          model.CommunityThemeItem
	LabelZH       string
	LabelEN       string
	DisplayNameZH string
	DisplayNameEN string
	DescriptionZH string
	DescriptionEN string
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
	Score         int64    `json:"score"`
	Themes        []string `json:"themes"`
}

type rawCommunityRegistry struct {
	SchemaVersion int                       `json:"schema_version"`
	GeneratedAt   string                    `json:"generated_at"`
	Repository    string                    `json:"repository"`
	Contributors  []rawCommunityContributor `json:"contributors"`
	Themes        []rawCommunityThemeRow    `json:"themes"`
}

type rawCommunityThemeRow struct {
	ID              string                   `json:"id"`
	UID             string                   `json:"uid"`
	Slug            string                   `json:"slug"`
	LegacyID        string                   `json:"legacy_id"`
	AuthorKey       string                   `json:"author_key"`
	Name            string                   `json:"name"`
	DisplayName     string                   `json:"display_name"`
	DisplayNameZH   string                   `json:"display_name_zh"`
	Description     string                   `json:"description"`
	DescriptionZH   string                   `json:"description_zh"`
	Version         string                   `json:"version"`
	Author          rawCommunityAuthor       `json:"author"`
	Homepage        string                   `json:"homepage"`
	Repository      string                   `json:"repository"`
	Tags            []string                 `json:"tags"`
	HasLight        bool                     `json:"has_light"`
	HasDark         bool                     `json:"has_dark"`
	HasWallpaper    bool                     `json:"has_wallpaper"`
	CoverPath       string                   `json:"cover_path"`
	CoverRendering  string                   `json:"cover_rendering"`
	CoverBackground string                   `json:"cover_background"`
	ArchivePath     string                   `json:"archive_path"`
	SHA256          string                   `json:"sha256"`
	SizeBytes       int64                    `json:"size_bytes"`
	Downloads       int64                    `json:"downloads"`
	Variants        []rawCommunityVariantRow `json:"variants"`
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
		cleaned := sanitizeBaseURL(part)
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

// FetchCommunityRegistry 从公开社区仓库（带多源容灾）拉取主题广场清单。
// forceRefresh=true 时优先使用非 CDN 实时源并附带防缓存参数与请求头，避免手动刷新读到滞后索引。
func FetchCommunityRegistry(
	ctx context.Context,
	transport http.RoundTripper,
	studioChinese bool,
	forceRefresh bool,
) (model.CommunityThemeCatalog, map[string]CommunityRegistryRecord, error) {
	bases, urls := buildRegistryCandidateURLs(CommunityRegistryBases(), forceRefresh)

	reqCtx, cancel := withDefaultTimeout(ctx, communityRegistryTimeout)
	defer cancel()

	body, hitIndex, err := fetchFromMirrorsWithOptions(reqCtx, transport, urls, maxCommunityRegistryBytes, forceRefresh)
	if err != nil {
		return emptyCommunityCatalog(err.Error()), nil, err
	}

	var parsed rawCommunityRegistry
	if err := json.Unmarshal(body, &parsed); err != nil {
		parseErr := fmt.Errorf("解析社区主题索引失败: %w", err)
		return emptyCommunityCatalog(parseErr.Error()), nil, parseErr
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
		rec, ok := buildCommunityRecord(row, primaryBase, fallbackBase, studioChinese)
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
		items = append(items, rec.Item)
		records[strings.ToLower(rec.Item.ID)] = rec
		if rec.Item.UID != "" {
			records[strings.ToLower(rec.Item.UID)] = rec
		}
	}

	contributors := resolveCommunityContributors(parsed.Contributors, items)
	attachContributorRanks(items, contributors)
	liveStats := FetchCommunityThemeStats(ctx, transport)
	if len(liveStats) > 0 {
		contributors = MergeCommunityThemeStats(items, contributors, liveStats)
	}

	return model.CommunityThemeCatalog{
		Repository:    repoURL,
		SubmitURL:     DefaultCommunitySubmitURL,
		SourceBase:    primaryBase,
		GeneratedAt:   strings.TrimSpace(parsed.GeneratedAt),
		FetchedAt:     time.Now().UTC().Format(time.RFC3339),
		LiveDownloads: liveStats,
		Contributors:  contributors,
		Themes:        items,
	}, records, nil
}

// DownloadAndInstallCommunityTheme 下载社区 .agtheme、核对 SHA-256 并安全安装到 Antigravity 插件目录。
func DownloadAndInstallCommunityTheme(
	ctx context.Context,
	transport http.RoundTripper,
	pluginsRoot string,
	rec CommunityRegistryRecord,
	hostChinese bool,
) (model.ThemePackActionResult, error) {
	tmpArchive, cleanup, err := downloadVerifiedCommunityArchive(ctx, transport, rec.Item)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	defer cleanup()

	res, err := InstallHostThemePluginWithIdentity(tmpArchive, pluginsRoot, rec.Item.ID, rec.Item.UID, rec.Item.Slug)
	if err != nil {
		return model.ThemePackActionResult{}, err
	}
	cleanupMigratedLegacyPlugin(pluginsRoot, res.PackID, rec.Item)
	if meta, ok := buildCommunityLocaleMeta(rec); ok {
		_, _ = applyLocalizedPresetMetadata(res.Directory, meta, hostChinese, false)
	}
	return res, nil
}

// DownloadAndPreviewCommunityTheme 下载社区 .agtheme、核对 SHA-256 并加载为只读可编辑结构，供 1:1 工坊预览与二创。
func DownloadAndPreviewCommunityTheme(
	ctx context.Context,
	transport http.RoundTripper,
	rec CommunityRegistryRecord,
	hostChinese bool,
) (model.EditableThemePack, error) {
	tmpArchive, cleanupArchive, err := downloadVerifiedCommunityArchive(ctx, transport, rec.Item)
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
	pack, err := LoadEditableDirectory(extractDir, model.ThemeSourceCommunity, packID)
	if err != nil {
		return model.EditableThemePack{}, err
	}
	pack.Directory = ""
	pack.ReadOnly = true
	if pack.Manifest.UID == "" && rec.Item.UID != "" {
		pack.Manifest.UID = rec.Item.UID
	}
	if pack.Manifest.Slug == "" && rec.Item.Slug != "" {
		pack.Manifest.Slug = rec.Item.Slug
	}
	localizeCommunityEditablePack(&pack, rec, hostChinese)
	return pack, nil
}

func downloadVerifiedCommunityArchive(
	ctx context.Context,
	transport http.RoundTripper,
	item model.CommunityThemeItem,
) (string, func(), error) {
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

	data, _, err := fetchFromMirrors(reqCtx, transport, urls, MaxArchiveTotalBytes)
	if err != nil {
		return "", nil, fmt.Errorf("下载社区主题 %q 失败: %w", item.ID, err)
	}
	sum := sha256.Sum256(data)
	actualHash := hex.EncodeToString(sum[:])
	if actualHash != expectedHash {
		return "", nil, fmt.Errorf("社区主题 %q 校验失败（SHA-256 不匹配）", item.ID)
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
	primaryBase, fallbackBase string,
	studioChinese bool,
) (CommunityRegistryRecord, bool) {
	id := SanitizePackID(row.ID)
	if id == "" {
		id = SanitizePackID(row.Name)
	}
	archiveRel, ok := validateRelativeRegistryPath(row.ArchivePath)
	if id == "" || !ok || !isValidSHA256Hex(row.SHA256) {
		return CommunityRegistryRecord{}, false
	}

	displayEN := strings.TrimSpace(row.DisplayName)
	if displayEN == "" {
		displayEN = id
	}
	displayZH := strings.TrimSpace(row.DisplayNameZH)
	descEN := strings.TrimSpace(row.Description)
	descZH := strings.TrimSpace(row.DescriptionZH)

	display, desc := resolveCommunityDisplayTexts(displayEN, displayZH, descEN, descZH, studioChinese)
	variants, labelEN, labelZH := buildCommunityVariants(row.Variants, displayEN, displayZH, studioChinese)

	coverURL, coverFallback := buildAssetMirrorURLs(primaryBase, fallbackBase, row.CoverPath)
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
		DisplayName:     display,
		Description:     desc,
		Version:         strings.TrimSpace(row.Version),
		AuthorName:      authorName,
		AuthorURL:       authorURL,
		AuthorGitHub:    authorGH,
		AuthorAvatar:    authorAvatar,
		Homepage:        sanitizeExternalURL(row.Homepage),
		Repository:      sanitizeExternalURL(row.Repository),
		Tags:            cleanTagSlice(row.Tags),
		HasLight:        row.HasLight,
		HasDark:         row.HasDark,
		HasWallpaper:    row.HasWallpaper,
		CoverURL:        coverURL,
		CoverFallback:   coverFallback,
		CoverRendering:  normalizeRendering(row.CoverRendering),
		CoverBackground: strings.TrimSpace(row.CoverBackground),
		ArchiveURL:      archiveURL,
		ArchiveFallback: archiveFallback,
		SHA256:          strings.ToLower(strings.TrimSpace(row.SHA256)),
		SizeBytes:       row.SizeBytes,
		Downloads:       downloads,
		Variants:        variants,
	}
	return CommunityRegistryRecord{
		Item:          item,
		LabelZH:       labelZH,
		LabelEN:       labelEN,
		DisplayNameZH: displayZH,
		DisplayNameEN: displayEN,
		DescriptionZH: descZH,
		DescriptionEN: descEN,
	}, true
}

func resolveCommunityDisplayTexts(displayEN, displayZH, descEN, descZH string, studioChinese bool) (string, string) {
	if !studioChinese {
		return displayEN, descEN
	}
	display := displayEN
	if displayZH != "" && !strings.EqualFold(displayZH, displayEN) {
		display = displayZH + " · " + displayEN
	} else if displayZH != "" {
		display = displayZH
	}
	desc := descEN
	if descZH != "" {
		desc = descZH
	}
	return display, desc
}

func buildCommunityVariants(
	rows []rawCommunityVariantRow,
	displayEN, displayZH string,
	studioChinese bool,
) ([]model.ThemeVariantSummary, string, string) {
	variants := make([]model.ThemeVariantSummary, 0, len(rows))
	labelEN := displayEN
	labelZH := displayZH
	for _, v := range rows {
		vLabel := strings.TrimSpace(v.Label)
		if vLabel != "" && labelEN == displayEN {
			labelEN = vLabel
		}
		vLabelZH := strings.TrimSpace(v.LabelZH)
		if vLabelZH != "" && labelZH == displayZH {
			labelZH = vLabelZH
		}
		shownLabel := vLabel
		if studioChinese && vLabelZH != "" {
			shownLabel = vLabelZH
		}
		variants = append(variants, model.ThemeVariantSummary{
			ID:           strings.TrimSpace(v.ID),
			Label:        shownLabel,
			Mode:         normalizeThemeModeValue(v.Mode),
			HasWallpaper: v.HasWallpaper,
			Preview:      v.Preview,
		})
	}
	return variants, labelEN, labelZH
}

func buildCommunityLocaleMeta(rec CommunityRegistryRecord) (presetLocalizedMeta, bool) {
	if rec.LabelZH == "" && rec.DisplayNameZH == "" {
		return presetLocalizedMeta{}, false
	}
	labelZH := rec.LabelZH
	if labelZH == "" {
		labelZH = rec.DisplayNameZH
	}
	displayZH := rec.DisplayNameZH
	if displayZH == "" {
		displayZH = labelZH
	}
	descZH := rec.DescriptionZH
	if descZH == "" {
		descZH = rec.DescriptionEN
	}
	return presetLocalizedMeta{
		LabelZH:       labelZH,
		LabelEN:       rec.LabelEN,
		DisplayNameZH: displayZH,
		DisplayNameEN: rec.DisplayNameEN,
		DescriptionZH: descZH,
		DescriptionEN: rec.DescriptionEN,
	}, true
}

func localizeCommunityEditablePack(pack *model.EditableThemePack, rec CommunityRegistryRecord, hostChinese bool) {
	meta, ok := buildCommunityLocaleMeta(rec)
	if !ok {
		return
	}
	targetLabel := meta.LabelEN
	targetDisplay := meta.DisplayNameEN
	targetDesc := meta.DescriptionEN
	if hostChinese {
		targetLabel = meta.LabelZH
		targetDisplay = meta.DisplayNameZH
		targetDesc = meta.DescriptionZH
	}
	pack.Manifest.DisplayName = targetDisplay
	pack.Manifest.Description = targetDesc
	for i := range pack.Variants {
		if isKnownPresetLabel(pack.Variants[i].Label, meta) {
			pack.Variants[i].Label = targetLabel
		}
	}
}

func emptyCommunityCatalog(errMsg string) model.CommunityThemeCatalog {
	return model.CommunityThemeCatalog{
		Repository: DefaultCommunityRepoURL,
		SubmitURL:  DefaultCommunitySubmitURL,
		Error:      strings.TrimSpace(errMsg),
		Themes:     []model.CommunityThemeItem{},
	}
}
