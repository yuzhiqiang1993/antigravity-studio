package updatemgr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/update"
)

const (
	defaultChangelogListLimit = 10
	maxChangelogListLimit     = 50
)

func (s *Service) effectiveChangelogLang(lang string) string {
	if trimmed := strings.TrimSpace(lang); trimmed != "" {
		return trimmed
	}
	if cfg := s.Config.ReadOnlySnapshot(); cfg != nil && !model.IsChineseLanguage(cfg.Language) {
		return "en"
	}
	return "zh"
}

// GetVersionChangelog 返回最新、当前或指定版本的更新变更内容与仓库对照链接。
func (s *Service) GetVersionChangelog(version, lang string, fresh bool) (model.ReleaseChangelogEntry, error) {
	resolvedLang := s.effectiveChangelogLang(lang)
	sections := update.ParseChangelog(model.EmbeddedChangelog())
	latestEmbedded := ""
	if len(sections) > 0 {
		latestEmbedded = sections[0].Version
	}
	rawVer := strings.ToLower(strings.TrimSpace(version))
	switch rawVer {
	case "", "latest":
		return s.getLatestVersionChangelog(sections, latestEmbedded, resolvedLang, fresh)
	case "current":
		return s.getSpecificVersionChangelog(model.AppVersion, sections, latestEmbedded, resolvedLang, fresh)
	default:
		cleanVer, err := update.NormalizeReleaseVersion(version)
		if err != nil {
			return model.ReleaseChangelogEntry{}, err
		}
		return s.getSpecificVersionChangelog(cleanVer, sections, latestEmbedded, resolvedLang, fresh)
	}
}

func (s *Service) getLatestVersionChangelog(
	sections []update.ChangelogSection,
	latestEmbedded, lang string,
	fresh bool,
) (model.ReleaseChangelogEntry, error) {
	if fresh {
		rel, err := s.fetchRemoteRelease(model.UpdateLatestMetadataURL)
		if err != nil {
			return model.ReleaseChangelogEntry{}, err
		}
		if rel != nil {
			ver := rel.CleanVersion()
			prev := previousVersionHint(sections, ver)
			return update.BuildChangelogEntry(ver, prev, "remote_latest", ptrString(rel.PublishedAt), rel.HTMLURL, ptrString(rel.Body), lang, ver == model.AppVersion, true), nil
		}
	}
	if snap := s.GetUpdateSnapshot(); snap.Release != nil && snap.Release.HasUpdate && strings.TrimSpace(snap.Release.ReleaseNotes) != "" {
		ver := snap.Release.LatestVersion
		prev := previousVersionHint(sections, ver)
		return update.BuildChangelogEntry(ver, prev, "remote_cached", snap.Release.PublishedAt, snap.Release.ReleaseURL, snap.Release.ReleaseNotes, lang, ver == model.AppVersion, true), nil
	}
	if sec, ok := update.FindChangelogVersion(sections, model.AppVersion); ok {
		return update.BuildChangelogEntry(sec.Version, sec.PreviousVersion, "embedded_changelog", "", "", sec.RawNotes, lang, true, sec.Version == latestEmbedded), nil
	}
	if len(sections) > 0 {
		sec := sections[0]
		return update.BuildChangelogEntry(sec.Version, sec.PreviousVersion, "embedded_changelog", "", "", sec.RawNotes, lang, sec.Version == model.AppVersion, true), nil
	}
	rel, err := s.fetchRemoteRelease(model.UpdateLatestMetadataURL)
	if err != nil {
		return model.ReleaseChangelogEntry{}, err
	}
	if rel == nil {
		return model.ReleaseChangelogEntry{}, errors.New("未找到最新版本变更说明")
	}
	ver := rel.CleanVersion()
	return update.BuildChangelogEntry(ver, "", "remote_latest", ptrString(rel.PublishedAt), rel.HTMLURL, ptrString(rel.Body), lang, ver == model.AppVersion, true), nil
}

func (s *Service) getSpecificVersionChangelog(
	ver string,
	sections []update.ChangelogSection,
	latestEmbedded, lang string,
	fresh bool,
) (model.ReleaseChangelogEntry, error) {
	if !fresh {
		if snap := s.GetUpdateSnapshot(); snap.Release != nil && snap.Release.LatestVersion == ver && strings.TrimSpace(snap.Release.ReleaseNotes) != "" {
			prev := previousVersionHint(sections, ver)
			return update.BuildChangelogEntry(ver, prev, "remote_cached", snap.Release.PublishedAt, snap.Release.ReleaseURL, snap.Release.ReleaseNotes, lang, ver == model.AppVersion, true), nil
		}
		if sec, ok := update.FindChangelogVersion(sections, ver); ok {
			isLatest := sec.Version == latestEmbedded
			if snap := s.GetUpdateSnapshot(); snap.Release != nil && snap.Release.HasUpdate && update.IsNewer(snap.Release.LatestVersion, sec.Version) {
				isLatest = false
			}
			return update.BuildChangelogEntry(sec.Version, sec.PreviousVersion, "embedded_changelog", "", "", sec.RawNotes, lang, sec.Version == model.AppVersion, isLatest), nil
		}
	}
	rel, err := s.fetchVersionRemoteRelease(ver)
	if err != nil {
		if sec, ok := update.FindChangelogVersion(sections, ver); ok {
			return update.BuildChangelogEntry(sec.Version, sec.PreviousVersion, "embedded_changelog", "", "", sec.RawNotes, lang, sec.Version == model.AppVersion, sec.Version == latestEmbedded), nil
		}
		return model.ReleaseChangelogEntry{}, err
	}
	if rel == nil {
		return model.ReleaseChangelogEntry{}, fmt.Errorf("未找到版本 v%s 的发布说明", ver)
	}
	cleanVer := rel.CleanVersion()
	if cleanVer == "" {
		cleanVer = ver
	}
	prev := previousVersionHint(sections, cleanVer)
	return update.BuildChangelogEntry(cleanVer, prev, "remote_release", ptrString(rel.PublishedAt), rel.HTMLURL, ptrString(rel.Body), lang, cleanVer == model.AppVersion, false), nil
}

// ListVersionChangelogs 列出最近若干版本及其摘要，便于用户挑选后再查全文。
func (s *Service) ListVersionChangelogs(limit int, lang string, fresh bool) (model.ReleaseChangelogListResult, error) {
	if limit <= 0 {
		limit = defaultChangelogListLimit
	}
	if limit > maxChangelogListLimit {
		limit = maxChangelogListLimit
	}
	resolvedLang := s.effectiveChangelogLang(lang)
	sections := update.ParseChangelog(model.EmbeddedChangelog())
	out := model.ReleaseChangelogListResult{
		CurrentVersion: model.AppVersion,
		LatestVersion:  model.AppVersion,
		Source:         "embedded_changelog",
		RepoURL:        model.UpdateRepositoryURL,
		ReleasesURL:    model.UpdateReleasesPageURL,
		ThemesRepoURL:  model.ThemesRepositoryURL,
		Versions:       make([]model.ReleaseChangelogEntry, 0, min(limit, len(sections)+1)),
	}
	if len(sections) > 0 {
		out.LatestVersion = sections[0].Version
	}
	if fresh {
		if rel, err := s.fetchRemoteRelease(model.UpdateLatestMetadataURL); err == nil && rel != nil {
			ver := rel.CleanVersion()
			out.LatestVersion = ver
			out.HasUpdate = update.IsNewer(ver, model.AppVersion)
			if _, exists := update.FindChangelogVersion(sections, ver); !exists {
				entry := update.BuildChangelogEntry(ver, previousVersionHint(sections, ver), "remote_latest", ptrString(rel.PublishedAt), rel.HTMLURL, ptrString(rel.Body), resolvedLang, ver == model.AppVersion, true)
				entry.Notes = ""
				out.Versions = append(out.Versions, entry)
				out.Source = "remote_latest+embedded"
			}
		}
	} else if snap := s.GetUpdateSnapshot(); snap.Release != nil && snap.Release.HasUpdate {
		ver := snap.Release.LatestVersion
		out.LatestVersion = ver
		out.HasUpdate = true
		if _, exists := update.FindChangelogVersion(sections, ver); !exists {
			entry := update.BuildChangelogEntry(ver, previousVersionHint(sections, ver), "remote_cached", snap.Release.PublishedAt, snap.Release.ReleaseURL, snap.Release.ReleaseNotes, resolvedLang, ver == model.AppVersion, true)
			entry.Notes = ""
			out.Versions = append(out.Versions, entry)
			out.Source = "remote_cached+embedded"
		}
	}
	for _, sec := range sections {
		if len(out.Versions) >= limit {
			break
		}
		entry := update.BuildChangelogEntry(sec.Version, sec.PreviousVersion, "embedded_changelog", "", "", sec.RawNotes, resolvedLang, sec.Version == model.AppVersion, sec.Version == out.LatestVersion)
		entry.Notes = ""
		out.Versions = append(out.Versions, entry)
	}
	return out, nil
}

func (s *Service) fetchRemoteRelease(endpoint string) (*model.ReleaseInfo, error) {
	transport := Transport(s.Clients)
	if transport == nil {
		return nil, errors.New("未配置出站网络客户端，无法联机拉取版本说明")
	}
	ctx, cancel := context.WithTimeout(s.Tasks.OperationContext(), 15*time.Second)
	defer cancel()
	checker := s.Manager.EnsureChecker(transport)
	rel, err := checker.FetchRelease(ctx, model.AppVersion, endpoint)
	if err != nil {
		return nil, classifyUpdateError(err)
	}
	return rel, nil
}

func (s *Service) fetchVersionRemoteRelease(version string) (*model.ReleaseInfo, error) {
	tag := "v" + version
	// 优先拉取每个 Release 附带的 latest.json（无 GitHub API 速率限制）。
	staticURL := model.UpdateReleaseAssetBaseURL + "/" + tag + "/latest.json"
	rel, err := s.fetchRemoteRelease(staticURL)
	if err == nil && rel != nil {
		return rel, nil
	}
	// 老版本可能没有附带 latest.json，回退查询 GitHub Releases Tag API。
	apiURL := model.UpdateGitHubAPIBaseURL + "/releases/tags/" + tag
	apiRel, apiErr := s.fetchRemoteRelease(apiURL)
	if apiErr == nil && apiRel != nil {
		return apiRel, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, apiErr
}

func previousVersionHint(sections []update.ChangelogSection, version string) string {
	if sec, ok := update.FindChangelogVersion(sections, version); ok {
		return sec.PreviousVersion
	}
	if len(sections) > 0 && update.IsNewer(version, sections[0].Version) {
		return sections[0].Version
	}
	return ""
}

func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}
