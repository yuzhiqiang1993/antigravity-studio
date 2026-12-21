package themes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	DefaultStudioAPIBaseURL = "https://studio.agycockpit.com"
	EnvStudioAPIBaseURL     = "ANTIGRAVITY_STUDIO_API_BASE_URL"

	studioAPIShortTimeout = 4 * time.Second
	maxStudioStatsBytes   = 256 << 10
	maxAnnouncementBytes  = 128 << 10
)

type rawStudioThemeStatsResp struct {
	Themes map[string]int64 `json:"themes"`
}

type rawStudioAnnouncementsResp struct {
	Items []model.StudioAnnouncement `json:"items"`
}

type studioThemeInstallPayload struct {
	UID       string `json:"uid"`
	PackID    string `json:"pack_id,omitempty"`
	InstallID string `json:"install_id,omitempty"`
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

// FetchCommunityThemeStats 拉取服务端实时主题安装数映射（失败静默返回 nil，不阻断广场展示）。
func FetchCommunityThemeStats(ctx context.Context, transport http.RoundTripper) map[string]int64 {
	base := StudioAPIBaseURL()
	if base == "" {
		return nil
	}
	reqCtx, cancel := withDefaultTimeout(ctx, studioAPIShortTimeout)
	defer cancel()

	client := &http.Client{Transport: transport}
	data, err := fetchSingleURL(reqCtx, client, base+"/api/v1/themes/stats", maxStudioStatsBytes)
	if err != nil {
		return nil
	}
	var parsed rawStudioThemeStatsResp
	if err := json.Unmarshal(data, &parsed); err != nil || len(parsed.Themes) == 0 {
		return nil
	}
	out := make(map[string]int64, len(parsed.Themes))
	for k, v := range parsed.Themes {
		if v <= 0 {
			continue
		}
		if uid := NormalizeThemeUID(k); uid != "" {
			out[uid] = v
		}
	}
	return out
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
	body, _, readErr := limitio.Read(resp.Body, 4<<10)
	if readErr != nil {
		return nil, readErr
	}
	return body, nil
}
