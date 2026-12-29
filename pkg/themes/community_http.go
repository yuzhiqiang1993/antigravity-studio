package themes

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func buildRegistryCandidateURLs(rawBases []string, forceRefresh bool) ([]string, []string) {
	bases := make([]string, len(rawBases))
	copy(bases, rawBases)
	if forceRefresh && len(bases) > 1 {
		// 手动强刷时把非 jsDelivr 源（如 GitHub Raw）提到前面，避免 jsDelivr 边缘缓存导致新版本延迟可见；
		// 若直连超时仍自动回退至后续镜像源。
		fresh := make([]string, 0, len(bases))
		cdn := make([]string, 0, len(bases))
		for _, b := range bases {
			if strings.Contains(strings.ToLower(b), "cdn.jsdelivr.net") {
				cdn = append(cdn, b)
			} else {
				fresh = append(fresh, b)
			}
		}
		if len(fresh) > 0 && len(cdn) > 0 {
			bases = append(fresh, cdn...)
		}
	}
	suffix := "/registry.json"
	if forceRefresh {
		suffix += "?_ts=" + strconv.FormatInt(time.Now().Unix(), 10)
	}
	urls := make([]string, 0, len(bases))
	for _, base := range bases {
		urls = append(urls, base+suffix)
	}
	return bases, urls
}

// FetchCommunityCover 只读索引指定的封面。主镜像的内容无效时也继续尝试备用镜像。
func FetchCommunityCover(ctx context.Context, transport http.RoundTripper, item model.CommunityThemeItem) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	client := &http.Client{Transport: transport}
	urls := collectCandidateURLs(item.CoverURL, item.CoverFallback)
	lastErr := errors.New("社区主题缺少封面地址")
	for i, target := range urls {
		u, _ := url.Parse(target)
		ext := strings.ToLower(path.Ext(u.Path))
		// 封面文件名通常跨版本不变。给未签名的地址附加版本，避免旧 CDN 响应写入新缓存。
		if u.RawQuery == "" && isValidSHA256Hex(item.SHA256) {
			u.RawQuery = "v=" + item.SHA256[:16]
			target = u.String()
		}
		limit, mime, err := wallpaperFormatLimit(ext)
		if err != nil {
			lastErr = err
			continue
		}
		attempt, stop := mirrorAttemptContext(ctx, len(urls)-i)
		data, err := fetchSingleURL(attempt, client, target, limit)
		stop()
		if err == nil {
			_, err = ValidateWallpaperBytes(ext, data)
		}
		if err == nil {
			return data, mime, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return nil, "", lastErr
}

func fetchFromMirrorsWithOptions(
	ctx context.Context,
	transport http.RoundTripper,
	urls []string,
	maxBytes int64,
	noCache bool,
) ([]byte, int, error) {
	client := &http.Client{Transport: transport}
	var lastErr error
	for idx, target := range urls {
		attemptCtx, cancel := mirrorAttemptContext(ctx, len(urls)-idx)
		data, err := fetchSingleURLWithOptions(attemptCtx, client, target, maxBytes, noCache)
		cancel()
		if err == nil {
			return data, idx, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, -1, lastErr
}

func mirrorAttemptContext(parent context.Context, remainingMirrors int) (context.Context, context.CancelFunc) {
	if remainingMirrors <= 1 {
		return parent, func() {}
	}
	if deadline, ok := parent.Deadline(); ok {
		if slice := time.Until(deadline) / time.Duration(remainingMirrors); slice > 0 {
			return context.WithTimeout(parent, slice)
		}
	}
	return parent, func() {}
}

func fetchSingleURL(ctx context.Context, client *http.Client, target string, maxBytes int64) ([]byte, error) {
	return fetchSingleURLWithOptions(ctx, client, target, maxBytes, false)
}

func fetchSingleURLWithOptions(
	ctx context.Context,
	client *http.Client,
	target string,
	maxBytes int64,
	noCache bool,
) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, application/octet-stream, */*")
	req.Header.Set("User-Agent", "Antigravity-Studio-Themes")
	if noCache {
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d (%s)", resp.StatusCode, target)
	}
	data, exceeded, err := limitio.Read(resp.Body, maxBytes)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("响应体超出 %d 字节限制", maxBytes)
	}
	return data, nil
}

func buildAssetMirrorURLs(primaryBase, fallbackBase, relPath string) (string, string) {
	cleanRel, ok := validateRelativeRegistryPath(relPath)
	if !ok {
		return "", ""
	}
	primary := primaryBase + "/" + cleanRel
	fallback := ""
	if fallbackBase != "" {
		fallback = fallbackBase + "/" + cleanRel
	}
	return primary, fallback
}

func validateRelativeRegistryPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "://") {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", false
	}
	return cleaned, true
}

func sanitizeExternalURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return trimmed
}

func collectCandidateURLs(primary, fallback string) []string {
	var out []string
	if u := sanitizeExternalURL(primary); u != "" {
		out = append(out, u)
	}
	if u := sanitizeExternalURL(fallback); u != "" && (len(out) == 0 || out[0] != u) {
		out = append(out, u)
	}
	return out
}

func isValidSHA256Hex(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 64 {
		return false
	}
	_, err := hex.DecodeString(trimmed)
	return err == nil
}

func normalizeThemeModeValue(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "light") {
		return "light"
	}
	return "dark"
}

func cleanTagSlice(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func withDefaultTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, timeout)
}

func extractGitHubHandle(rawURL, explicit string) string {
	cleaned := strings.TrimPrefix(strings.TrimSpace(explicit), "@")
	if isValidGitHubHandle(cleaned) {
		return cleaned
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !strings.EqualFold(u.Host, "github.com") && !strings.EqualFold(u.Host, "www.github.com") {
		return ""
	}
	seg := strings.Split(strings.Trim(u.Path, "/"), "/")[0]
	if isValidGitHubHandle(seg) {
		return seg
	}
	return ""
}

func isValidGitHubHandle(raw string) bool {
	if len(raw) == 0 || len(raw) > 39 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || (c == '-' && i > 0 && i < len(raw)-1)
		if !ok {
			return false
		}
	}
	return true
}

func resolveAuthorFields(author rawCommunityAuthor) (name, link, github, avatar string) {
	name = strings.TrimSpace(author.Name)
	if name == "" {
		name = "Community"
	}
	link = sanitizeExternalURL(author.URL)
	github = extractGitHubHandle(link, author.GitHub)
	if link == "" && github != "" {
		link = "https://github.com/" + github
	}
	avatar = sanitizeExternalURL(author.Avatar)
	if avatar == "" && github != "" {
		avatar = "https://avatars.githubusercontent.com/" + github + "?s=64"
	}
	return name, link, github, avatar
}

const officialCommunityAuthorKey = "yuzhiqiang1993"

func isOfficialCommunityAuthor(id, github string) bool {
	return strings.EqualFold(strings.TrimSpace(id), officialCommunityAuthorKey) ||
		strings.EqualFold(strings.TrimSpace(github), officialCommunityAuthorKey)
}

func assignContributorRanks(list []model.CommunityThemeContributor) {
	communityCursor := 0
	for i := range list {
		list[i].Rank = i + 1
		if list[i].IsOfficial || isOfficialCommunityAuthor(list[i].ID, list[i].GitHub) {
			list[i].IsOfficial = true
			list[i].CommunityRank = 0
			continue
		}
		communityCursor++
		list[i].CommunityRank = communityCursor
	}
}

func resolveCommunityContributors(
	raw []model.CommunityThemeContributor,
	items []model.CommunityThemeItem,
) []model.CommunityThemeContributor {
	if len(raw) > 0 {
		out := make([]model.CommunityThemeContributor, 0, len(raw))
		for _, row := range raw {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				continue
			}
			_, link, gh, avatar := resolveAuthorFields(rawCommunityAuthor{
				Name: name, URL: row.URL, GitHub: row.GitHub, Avatar: row.AvatarURL,
			})
			id := strings.ToLower(strings.TrimSpace(row.ID))
			if id == "" {
				id = ResolveAuthorKey(name, link, gh)
			}
			isOfficial := row.IsOfficial || isOfficialCommunityAuthor(id, gh)
			out = append(out, model.CommunityThemeContributor{
				Rank:          row.Rank,
				CommunityRank: row.CommunityRank,
				IsOfficial:    isOfficial,
				ID:            id,
				Name:          name,
				GitHub:        gh,
				URL:           link,
				AvatarURL:     avatar,
				ThemeCount:    row.ThemeCount,
				Downloads:     max(0, row.Downloads),
				Likes:         max(0, row.Likes),
				Favorites:     max(0, row.Favorites),
				Score:         row.Score,
				Themes:        cleanTagSlice(row.Themes),
			})
		}
		if len(out) > 0 {
			assignContributorRanks(out)
			return out
		}
	}
	return aggregateContributorsFromItems(items)
}

func aggregateContributorsFromItems(items []model.CommunityThemeItem) []model.CommunityThemeContributor {
	type acc struct {
		entry     model.CommunityThemeContributor
		dualCount int
		petCount  int
		seen      map[string]bool
	}
	buckets := make(map[string]*acc)
	for _, it := range items {
		key := itemAuthorKey(it)
		b, ok := buckets[key]
		if !ok {
			name := strings.TrimSpace(it.AuthorName)
			if name == "" {
				name = "Community"
			}
			b = &acc{
				entry: model.CommunityThemeContributor{
					IsOfficial: isOfficialCommunityAuthor(key, it.AuthorGitHub),
					ID:         key,
					Name:       name,
					GitHub:     it.AuthorGitHub,
					URL:        it.AuthorURL,
					AvatarURL:  it.AuthorAvatar,
				},
				seen: make(map[string]bool),
			}
			buckets[key] = b
		}
		themeKey := strings.ToLower(it.UID)
		if themeKey == "" {
			themeKey = strings.ToLower(it.ID)
		}
		if b.seen[themeKey] {
			continue
		}
		b.seen[themeKey] = true
		b.entry.ThemeCount++
		if it.HasLight && it.HasDark {
			b.dualCount++
		}
		if it.HasComposerPet {
			b.petCount++
		}
		b.entry.Downloads += max(0, it.Downloads)
		if it.Reactions != nil {
			b.entry.Likes += max(0, it.Reactions.Likes)
			b.entry.Favorites += max(0, it.Reactions.Favorites)
		}
		b.entry.Themes = append(b.entry.Themes, it.ID)
	}
	out := make([]model.CommunityThemeContributor, 0, len(buckets))
	for _, b := range buckets {
		b.entry.Score = int64(b.entry.ThemeCount)*100 +
			int64(b.dualCount)*25 +
			int64(b.petCount)*35 +
			b.entry.Downloads +
			b.entry.Likes*3 +
			b.entry.Favorites*2
		out = append(out, b.entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].Downloads != out[j].Downloads {
			return out[i].Downloads > out[j].Downloads
		}
		if out[i].Likes != out[j].Likes {
			return out[i].Likes > out[j].Likes
		}
		if out[i].ThemeCount != out[j].ThemeCount {
			return out[i].ThemeCount > out[j].ThemeCount
		}
		return out[i].Name < out[j].Name
	})
	assignContributorRanks(out)
	return out
}

func attachContributorRanks(items []model.CommunityThemeItem, contributors []model.CommunityThemeContributor) {
	rankByKey := make(map[string]int, len(contributors))
	for _, c := range contributors {
		// 官方账号独立标注，不赋予社区争榜名次，避免挤占社区创作者的 #1 席位
		if c.IsOfficial || c.CommunityRank <= 0 {
			continue
		}
		if c.ID != "" {
			rankByKey[strings.ToLower(c.ID)] = c.CommunityRank
		}
		if c.GitHub != "" {
			rankByKey[strings.ToLower(c.GitHub)] = c.CommunityRank
		}
	}
	for i := range items {
		items[i].AuthorRank = 0
		key := itemAuthorKey(items[i])
		if r := rankByKey[key]; r > 0 {
			items[i].AuthorRank = r
		} else if items[i].AuthorGitHub != "" {
			if r := rankByKey[strings.ToLower(items[i].AuthorGitHub)]; r > 0 {
				items[i].AuthorRank = r
			}
		}
	}
}

func itemAuthorKey(it model.CommunityThemeItem) string {
	if k := strings.ToLower(strings.TrimSpace(it.AuthorKey)); k != "" {
		return k
	}
	return ResolveAuthorKey(it.AuthorName, it.AuthorURL, it.AuthorGitHub)
}
