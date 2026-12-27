package themes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const studioAnnouncementTimeout = 6 * time.Second

type rawStudioAnnouncementsResp struct {
	Items        []model.StudioAnnouncement       `json:"items"`
	ResetSummary *model.StudioAnnouncementPayload `json:"reset_summary,omitempty"`
}

var allowedStudioDeepLinkTabs = map[string]bool{
	"overview":  true,
	"accounts":  true,
	"models":    true,
	"customize": true,
	"sessions":  true,
	"usage":     true,
	"activity":  true,
	"backup":    true,
	"settings":  true,
}

// FetchStudioAnnouncements 保留原有列表拉取接口，内部复用多形态 Feed 拉取。
func FetchStudioAnnouncements(ctx context.Context, transport http.RoundTripper, appVersion, osName, locale string) []model.StudioAnnouncement {
	return FetchStudioAnnouncementFeed(ctx, transport, appVersion, osName, locale).Items
}

// FetchStudioAnnouncementFeed 按当前版本、系统与语言拉取生效的系统公告与官方重置摘要（失败时降级返回空列表）。
func FetchStudioAnnouncementFeed(ctx context.Context, transport http.RoundTripper, appVersion, osName, locale string) model.StudioAnnouncementFeed {
	feed, err := FetchStudioAnnouncementFeedResult(ctx, transport, appVersion, osName, locale)
	if err != nil {
		return model.StudioAnnouncementFeed{Items: []model.StudioAnnouncement{}}
	}
	return feed
}

// FetchStudioAnnouncementFeedResult 按当前版本、系统与语言拉取系统公告并区分服务端禁用与网络失败。
func FetchStudioAnnouncementFeedResult(ctx context.Context, transport http.RoundTripper, appVersion, osName, locale string) (model.StudioAnnouncementFeed, error) {
	empty := model.StudioAnnouncementFeed{Items: []model.StudioAnnouncement{}}
	base := StudioAPIBaseURL()
	if base == "" {
		return empty, nil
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

	reqCtx, cancel := withDefaultTimeout(ctx, studioAnnouncementTimeout)
	defer cancel()

	client := &http.Client{Transport: transport}
	data, err := fetchSingleURLWithOptions(reqCtx, client, target, maxAnnouncementBytes, true)
	if err != nil {
		return model.StudioAnnouncementFeed{}, err
	}
	var parsed rawStudioAnnouncementsResp
	if err := json.Unmarshal(data, &parsed); err != nil {
		return model.StudioAnnouncementFeed{}, err
	}

	out := make([]model.StudioAnnouncement, 0, len(parsed.Items))
	for _, item := range parsed.Items {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		item.Kind = normalizeAnnouncementKind(item.Kind)
		if item.ActionURL != "" {
			item.ActionURL = sanitizeAnnouncementActionURL(item.ActionURL)
		}
		item.Payload = sanitizeAnnouncementPayload(item.Payload)
		out = append(out, item)
	}
	return model.StudioAnnouncementFeed{
		Items:        out,
		ResetSummary: sanitizeAnnouncementPayload(parsed.ResetSummary),
	}, nil
}

func normalizeAnnouncementKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "x_post", "release", "gemini_reset":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "notice"
	}
}

func sanitizeAnnouncementActionURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Scheme, "studio") {
		host := strings.ToLower(strings.TrimSpace(u.Host))
		if u.Path == "" && u.RawQuery == "" && allowedStudioDeepLinkTabs[host] {
			return "studio://" + host
		}
		return ""
	}
	return sanitizeExternalURL(trimmed)
}

func sanitizeAnnouncementPayload(p *model.StudioAnnouncementPayload) *model.StudioAnnouncementPayload {
	if p == nil {
		return nil
	}
	cp := *p
	cp.SourceURL = sanitizeExternalURL(cp.SourceURL)
	cp.AttributionURL = sanitizeExternalURL(cp.AttributionURL)
	cp.TweetURL = sanitizeExternalURL(cp.TweetURL)
	cp.AuthorAvatar = sanitizeExternalURL(cp.AuthorAvatar)
	cp.CoverImageURL = sanitizeExternalURL(cp.CoverImageURL)
	if len(cp.MediaURLs) > 0 {
		cleaned := make([]string, 0, min(len(cp.MediaURLs), 4))
		for _, u := range cp.MediaURLs {
			if safe := sanitizeExternalURL(u); safe != "" {
				cleaned = append(cleaned, safe)
				if len(cleaned) >= 4 {
					break
				}
			}
		}
		cp.MediaURLs = cleaned
	}
	if len(cp.Highlights) > 8 {
		cp.Highlights = append([]string(nil), cp.Highlights[:8]...)
	}
	return &cp
}
