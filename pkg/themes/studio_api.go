package themes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	DefaultStudioAPIBaseURL = "https://studio.agycockpit.com"
	EnvStudioAPIBaseURL     = "ANTIGRAVITY_STUDIO_API_BASE_URL"

	studioAPIShortTimeout = 2500 * time.Millisecond
	maxStudioStatsBytes   = 1 << 20
	maxAnnouncementBytes  = 128 << 10
)

type rawStudioThemeStatsResp struct {
	Themes         map[string]int64                     `json:"themes"`
	RecentInstalls map[string]int64                     `json:"recent_installs"`
	Reactions      map[string]model.ThemeReactionCounts `json:"reactions"`
}

type rawStudioAnnouncementsResp struct {
	Items []model.StudioAnnouncement `json:"items"`
}

type studioThemeInstallPayload struct {
	UID       string `json:"uid"`
	PackID    string `json:"pack_id,omitempty"`
	InstallID string `json:"install_id,omitempty"`
}

type studioThemeReactionPayload struct {
	UID       string `json:"uid"`
	InstallID string `json:"install_id"`
	Kind      string `json:"kind"`
	Active    bool   `json:"active"`
}

type studioThemeInstallResp struct {
	Installs int64 `json:"installs"`
}

type studioTelemetryPingPayload struct {
	InstallID  string `json:"install_id"`
	AppVersion string `json:"app_version"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
	Locale     string `json:"locale"`
	Channel    string `json:"channel"`
}

// StudioAPIBaseURL 返回 Studio 云端统计与公告服务基址。
// 设 ANTIGRAVITY_STUDIO_API_BASE_URL=off 可禁用；单测将社区源覆写为本地回环时默认不访问公网。
func StudioAPIBaseURL() string {
	raw := strings.TrimSpace(os.Getenv(EnvStudioAPIBaseURL))
	if raw != "" {
		lower := strings.ToLower(raw)
		if lower == "off" || lower == "none" || lower == "false" || lower == "0" {
			return ""
		}
		return sanitizeBaseURL(raw)
	}
	if reg := strings.ToLower(strings.TrimSpace(os.Getenv(EnvCommunityRegistryBaseURL))); reg != "" {
		if strings.Contains(reg, "127.0.0.1") || strings.Contains(reg, "localhost") {
			return ""
		}
	}
	return DefaultStudioAPIBaseURL
}

// StudioThemeStats 汇总来自 Studio 统计服务的权威安装量、近 7 日活跃度与社区互动计数。
type StudioThemeStats struct {
	Themes         map[string]int64
	RecentInstalls map[string]int64
	Reactions      map[string]model.ThemeReactionCounts
}

// FetchCommunityThemeStats 保留原有安装统计调用方式。
func FetchCommunityThemeStats(ctx context.Context, transport http.RoundTripper) map[string]int64 {
	stats, _ := FetchCommunityLiveStats(ctx, transport, false)
	return stats.Themes
}

// FetchCommunityLiveStats 一次获取 Studio 服务端的权威安装量与互动量；
// ok=false 表示服务不可达或已禁用，调用方应降级保留静态索引快照。
func FetchCommunityLiveStats(ctx context.Context, transport http.RoundTripper, force bool) (StudioThemeStats, bool) {
	base := StudioAPIBaseURL()
	if base == "" {
		return StudioThemeStats{}, false
	}
	reqCtx, cancel := withDefaultTimeout(ctx, studioAPIShortTimeout)
	defer cancel()
	target := base + "/api/v1/themes/stats"
	if force {
		target += "?_ts=" + strconv.FormatInt(time.Now().Unix(), 10)
	}
	client := &http.Client{Transport: transport}
	data, err := fetchSingleURLWithOptions(reqCtx, client, target, maxStudioStatsBytes, force)
	var parsed rawStudioThemeStatsResp
	if err != nil || json.Unmarshal(data, &parsed) != nil {
		return StudioThemeStats{}, false
	}
	return StudioThemeStats{
		Themes:         normalizeThemeCountMap(parsed.Themes),
		RecentInstalls: normalizeThemeCountMap(parsed.RecentInstalls),
		Reactions:      normalizeThemeReactionMap(parsed.Reactions),
	}, true
}

func normalizeThemeCountMap(raw map[string]int64) map[string]int64 {
	if len(raw) == 0 {
		return map[string]int64{}
	}
	out := make(map[string]int64, len(raw))
	for k, v := range raw {
		if uid := NormalizeThemeUID(k); uid != "" && v > 0 {
			out[uid] = v
		}
	}
	return out
}

func normalizeThemeReactionMap(raw map[string]model.ThemeReactionCounts) map[string]model.ThemeReactionCounts {
	if raw == nil {
		return nil
	}
	out := make(map[string]model.ThemeReactionCounts, len(raw))
	for k, v := range raw {
		if uid := NormalizeThemeUID(k); uid != "" && v.Likes >= 0 && v.Favorites >= 0 && v.Revision >= 0 {
			out[uid] = v
		}
	}
	return out
}

// ApplyCommunityLiveStats 以 Studio 服务端统计为权威来源覆盖安装数、近 7 日新增和互动数，并重算创作者榜。
// 互动数遵守 revision 单调递增，避免略旧的统计快照回退本机刚提交的点赞或收藏。
func ApplyCommunityLiveStats(
	items []model.CommunityThemeItem,
	contributors []model.CommunityThemeContributor,
	stats StudioThemeStats,
) []model.CommunityThemeContributor {
	if len(items) == 0 {
		return contributors
	}
	for i := range items {
		uid := NormalizeThemeUID(items[i].UID)
		if uid == "" {
			continue
		}
		if stats.Themes != nil {
			items[i].Downloads = stats.Themes[uid]
		}
		if stats.RecentInstalls != nil {
			items[i].RecentDownloads = stats.RecentInstalls[uid]
		}
		if stats.Reactions != nil {
			counts := stats.Reactions[uid]
			if counts.Likes >= 0 && counts.Favorites >= 0 && counts.Revision >= 0 {
				if items[i].Reactions == nil || counts.Revision >= items[i].Reactions.Revision {
					cp := counts
					items[i].Reactions = &cp
				}
			}
		}
	}
	return RecomputeCommunityContributors(items, contributors)
}

// SetCommunityThemeReaction 提交目标状态，网络重试不会重复计数。
func SetCommunityThemeReaction(ctx context.Context, transport http.RoundTripper, uid, installID, kind string, active bool) (model.ThemeReactionCounts, error) {
	base := StudioAPIBaseURL()
	var empty model.ThemeReactionCounts
	if base == "" || installID == "" || uid == "" || uid != NormalizeThemeUID(uid) || (kind != "like" && kind != "favorite") {
		return empty, errors.New("主题统计不可用或互动参数无效")
	}
	body, err := json.Marshal(studioThemeReactionPayload{UID: uid, InstallID: installID, Kind: kind, Active: active})
	if err != nil {
		return empty, err
	}
	data, err := postStudioJSON(ctx, transport, base+"/api/v1/themes/reaction", body)
	if err != nil {
		return empty, err
	}
	var result struct {
		UID       string                     `json:"uid"`
		Reactions *model.ThemeReactionCounts `json:"reactions"`
	}
	if json.Unmarshal(data, &result) != nil || result.UID != uid || result.Reactions == nil ||
		result.Reactions.Likes < 0 || result.Reactions.Favorites < 0 || result.Reactions.Revision < 0 {
		return empty, errors.New("主题互动统计响应无效")
	}
	return *result.Reactions, nil
}

// MergeCommunityThemeStats 将服务端实时安装数合并到广场条目并重算创作者榜排序。
func MergeCommunityThemeStats(
	items []model.CommunityThemeItem,
	contributors []model.CommunityThemeContributor,
	liveStats map[string]int64,
) []model.CommunityThemeContributor {
	if len(liveStats) == 0 || len(items) == 0 {
		return contributors
	}
	changed := false
	for i := range items {
		uid := NormalizeThemeUID(items[i].UID)
		if uid == "" {
			continue
		}
		if live := liveStats[uid]; live > items[i].Downloads {
			items[i].Downloads = live
			changed = true
		}
	}
	if !changed {
		return contributors
	}
	return RecomputeCommunityContributors(items, contributors)
}

// RecomputeCommunityContributors 结合最新安装、互动与宠物标记重算创作者榜并回写排名。
func RecomputeCommunityContributors(
	items []model.CommunityThemeItem,
	contributors []model.CommunityThemeContributor,
) []model.CommunityThemeContributor {
	if len(items) == 0 {
		return contributors
	}
	recomputed := aggregateContributorsFromItems(items)
	if len(contributors) > 0 {
		metaByID := make(map[string]model.CommunityThemeContributor, len(contributors))
		for _, c := range contributors {
			metaByID[strings.ToLower(c.ID)] = c
		}
		for i := range recomputed {
			if prev, ok := metaByID[strings.ToLower(recomputed[i].ID)]; ok {
				if recomputed[i].AvatarURL == "" {
					recomputed[i].AvatarURL = prev.AvatarURL
				}
				if recomputed[i].URL == "" {
					recomputed[i].URL = prev.URL
				}
				if prev.IsOfficial {
					recomputed[i].IsOfficial = true
				}
			}
		}
	}
	sort.Slice(recomputed, func(i, j int) bool {
		if recomputed[i].Score != recomputed[j].Score {
			return recomputed[i].Score > recomputed[j].Score
		}
		if recomputed[i].Downloads != recomputed[j].Downloads {
			return recomputed[i].Downloads > recomputed[j].Downloads
		}
		if recomputed[i].Likes != recomputed[j].Likes {
			return recomputed[i].Likes > recomputed[j].Likes
		}
		if recomputed[i].ThemeCount != recomputed[j].ThemeCount {
			return recomputed[i].ThemeCount > recomputed[j].ThemeCount
		}
		return recomputed[i].Name < recomputed[j].Name
	})
	assignContributorRanks(recomputed)
	attachContributorRanks(items, recomputed)
	return recomputed
}

// ReportCommunityThemeInstall 在社区主题安装成功后静默上报安装计数（按 uid 与匿名 installID 去重），
// 成功且服务端返回最新累计安装数时返回该数值，失败或未返回时返回 0。
func ReportCommunityThemeInstall(ctx context.Context, transport http.RoundTripper, uid, packID, installID string) int64 {
	base := StudioAPIBaseURL()
	normUID := NormalizeThemeUID(uid)
	if base == "" || normUID == "" {
		return 0
	}
	payload := studioThemeInstallPayload{
		UID:       normUID,
		PackID:    SanitizePackID(packID),
		InstallID: strings.TrimSpace(installID),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	body, err := postStudioJSON(ctx, transport, base+"/api/v1/themes/install", raw)
	if err != nil || len(body) == 0 {
		return 0
	}
	var parsed studioThemeInstallResp
	if json.Unmarshal(body, &parsed) == nil && parsed.Installs > 0 {
		return parsed.Installs
	}
	return 0
}

// SendTelemetryPing 发送匿名装机/日活心跳（仅版本、平台、架构与语言，不含任何账号或隐私数据）。
func SendTelemetryPing(ctx context.Context, transport http.RoundTripper, installID, appVersion, osName, arch, locale string) error {
	base := StudioAPIBaseURL()
	cleanID := strings.TrimSpace(installID)
	if base == "" || cleanID == "" {
		return nil
	}
	payload := studioTelemetryPingPayload{
		InstallID:  cleanID,
		AppVersion: strings.TrimSpace(appVersion),
		OS:         strings.TrimSpace(osName),
		Arch:       strings.TrimSpace(arch),
		Locale:     strings.TrimSpace(locale),
		Channel:    "stable",
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = postStudioJSON(ctx, transport, base+"/api/v1/telemetry/ping", raw)
	return err
}

// FetchStudioAnnouncements 按当前版本、系统与语言拉取生效的系统公告（离线或失败时返回空切片）。
func FetchStudioAnnouncements(ctx context.Context, transport http.RoundTripper, appVersion, osName, locale string) []model.StudioAnnouncement {
	base := StudioAPIBaseURL()
	if base == "" {
		return []model.StudioAnnouncement{}
	}
	q := url.Values{}
	if v := strings.TrimSpace(appVersion); v != "" {
		q.Set("version", v)
	}
	if o := strings.TrimSpace(osName); o != "" {
		q.Set("os", o)
	}
	if l := strings.TrimSpace(locale); l != "" {
		q.Set("locale", l)
	}
	target := base + "/api/v1/announcements"
	if encoded := q.Encode(); encoded != "" {
		target += "?" + encoded
	}

	reqCtx, cancel := withDefaultTimeout(ctx, studioAPIShortTimeout)
	defer cancel()

	client := &http.Client{Transport: transport}
	data, err := fetchSingleURL(reqCtx, client, target, maxAnnouncementBytes)
	if err != nil {
		return []model.StudioAnnouncement{}
	}
	var parsed rawStudioAnnouncementsResp
	if err := json.Unmarshal(data, &parsed); err != nil {
		return []model.StudioAnnouncement{}
	}
	out := make([]model.StudioAnnouncement, 0, len(parsed.Items))
	for _, item := range parsed.Items {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		if item.ActionURL != "" {
			item.ActionURL = sanitizeExternalURL(item.ActionURL)
		}
		out = append(out, item)
	}
	return out
}

func postStudioJSON(ctx context.Context, transport http.RoundTripper, target string, raw []byte) ([]byte, error) {
	reqCtx, cancel := withDefaultTimeout(ctx, studioAPIShortTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Antigravity-Studio/"+model.AppVersion)

	client := &http.Client{Transport: transport}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Studio API HTTP %d", resp.StatusCode)
	}
	body, exceeded, readErr := limitio.Read(resp.Body, 4<<10)
	if exceeded {
		return nil, errors.New("Studio API 响应过大")
	}
	if readErr != nil {
		return nil, readErr
	}
	return body, nil
}
