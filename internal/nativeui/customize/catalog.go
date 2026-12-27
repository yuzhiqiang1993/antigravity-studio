package customize

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 保留宿主实际目录 ID。社区的 UID、下载 ID 与安装目录可能各不相同。
type card struct {
	model.ThemePackSummary
	remote *model.CommunityThemeItem
}

func cards(tab int, packs []model.ThemePackSummary, themes []model.CommunityThemeItem) []card {
	var result []card
	if tab == discover {
		for i := range themes {
			it := &themes[i]
			p := model.ThemePackSummary{Source: community, PackID: it.ID, UID: it.UID, Slug: it.Slug, Name: it.Name, DisplayName: it.DisplayName,
				Description: it.Description, Version: it.Version, AuthorName: cmp.Or(it.AuthorName, it.AuthorGitHub), AuthorURL: it.AuthorURL,
				Homepage: it.Homepage, Repository: it.Repository, Tags: it.Tags, HasDark: it.HasDark, HasLight: it.HasLight, HasWallpaper: it.HasWallpaper,
				InstalledInApp: it.InstalledInApp, InstalledVersion: it.InstalledVersion, HasUpdate: it.HasUpdate, ActiveInHost: it.ActiveInHost,
				ActiveHostMode: it.ActiveHostMode, CoverBackground: it.CoverBackground, CoverRendering: it.CoverRendering, Themes: it.Variants,
				SearchAliases: it.SearchAliases, I18n: it.I18n}
			if it.InstalledPackID != "" && !it.HasUpdate {
				for _, pack := range packs {
					if pack.Source == plugin && pack.PackID == it.InstalledPackID {
						p.CoverDataURL = pack.CoverDataURL
						break
					}
				}
			}
			result = append(result, card{p, it})
		}
		return result
	}
	byID := map[string]*model.CommunityThemeItem{}
	for i := range themes {
		if id := themes[i].InstalledPackID; id != "" && themes[i].InstalledInApp {
			byID[strings.ToLower(id)] = &themes[i]
		}
	}
	for _, p := range packs {
		if tab == installed && p.Source != plugin || tab == legacy && p.Source != model.ThemeSourcePack {
			continue
		}
		c := card{ThemePackSummary: p}
		if p.Source == plugin {
			c.remote = byID[strings.ToLower(p.PackID)]
			if c.remote != nil {
				c.HasUpdate = c.remote.HasUpdate
			}
		}
		result = append(result, c)
	}
	return result
}

func (c card) key() string   { return c.Source + ":" + c.PackID }
func (c card) title() string { return cmp.Or(c.DisplayName, c.Name, c.PackID) }
func (c card) markKey() string {
	if c.remote != nil && c.remote.UID != "" {
		return strings.ToLower(c.remote.UID)
	}
	return cmp.Or(strings.ToLower(c.UID), c.key())
}
func (c card) selectable() bool { return c.Source != plugin || c.CanUninstall }
func (c card) activeKey() string {
	switch c.ActiveHostMode {
	case "light":
		return "hostThemeActiveLightBadge"
	case "dark":
		return "hostThemeActiveDarkBadge"
	default:
		return "hostThemeActiveBadge"
	}
}
func (c card) installedID() string {
	if c.Source == plugin {
		return c.PackID
	}
	if c.Source == community && c.remote != nil && c.remote.InstalledInApp {
		return c.remote.InstalledPackID
	}
	return ""
}
func (c card) by(author string) bool {
	if c.remote == nil {
		return false
	}
	for _, value := range []string{c.remote.AuthorKey, c.remote.AuthorGitHub, c.AuthorName} {
		if strings.EqualFold(value, author) {
			return true
		}
	}
	return false
}
func (c card) matches(q string) bool {
	words := []string{c.PackID, c.Name, c.DisplayName, c.Description, c.AuthorName, c.UID, c.Slug}
	if c.remote != nil {
		words = append(words, c.remote.AuthorGitHub, c.remote.AuthorKey)
	}
	for _, entry := range c.I18n {
		words = append(words, entry.DisplayName, entry.Description)
		for _, label := range entry.Labels {
			words = append(words, label)
		}
	}
	words = append(words, c.Tags...)
	words = append(words, c.SearchAliases...)
	return strings.Contains(strings.ToLower(strings.Join(words, " ")), q)
}
func (c card) published() time.Time {
	if c.remote == nil {
		return time.Time{}
	}
	return themeTime(c.remote.PublishedAt)
}

func themeTime(value string) time.Time {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil || t.UnixMilli() <= 0 {
		return time.Time{}
	}
	return t
}

func (c card) updated() time.Time {
	if c.remote != nil {
		if t := themeTime(c.remote.UpdatedAt); !t.IsZero() {
			return t
		}
	}
	return c.published()
}
func (c card) isNew(now time.Time) bool {
	age := now.Sub(c.published())
	return age >= -time.Hour && age <= 7*24*time.Hour
}
func (c card) counts() model.ThemeReactionCounts {
	if c.remote != nil && c.remote.Reactions != nil {
		return *c.remote.Reactions
	}
	return model.ThemeReactionCounts{}
}
func (c card) hot(now time.Time) float64 {
	it := c.remote
	counts := c.counts()
	score := float64(max(0, it.Downloads) + 2*max(0, it.RecentDownloads) + 3*max(0, counts.Likes) + 2*max(0, counts.Favorites))
	if it.HasComposerPet {
		score += 4
	}
	published := c.published()
	if published.IsZero() {
		return score
	}
	days := max(0, now.Sub(published).Hours()/24)
	score += max(0, 14-days) * 1.5
	if !it.IsOfficial {
		score *= 1.15
	}
	return score / math.Pow(days+5, 0.35)
}

func sortCommunity(items []card, order string, now time.Time, spotlight bool) {
	if order == "hostThemeSortNewest" && !slices.ContainsFunc(items, func(c card) bool { return !c.published().IsZero() }) {
		slices.Reverse(items)
		return
	}
	popular := func(a, b card) int {
		if gap := b.hot(now) - a.hot(now); math.Abs(gap) > 1e-6 {
			return cmp.Compare(gap, 0)
		}
		if a.remote.Downloads != b.remote.Downloads {
			return cmp.Compare(b.remote.Downloads, a.remote.Downloads)
		}
		dualA, dualB := a.HasLight && a.HasDark, b.HasLight && b.HasDark
		if dualA != dualB {
			if dualA {
				return -1
			}
			return 1
		}
		return cmp.Compare(cmp.Or(a.remote.AuthorRank, 999), cmp.Or(b.remote.AuthorRank, 999))
	}
	slices.SortStableFunc(items, func(a, b card) int {
		switch order {
		case "hostThemeSortNewest":
			if diff := b.published().Compare(a.published()); diff != 0 {
				return diff
			}
			if diff := b.updated().Compare(a.updated()); diff != 0 {
				return diff
			}
			return popular(a, b)
		case "hostThemeSortLikes", "hostThemeSortFavorites":
			if a.remote.Reactions == nil || b.remote.Reactions == nil {
				if a.remote.Reactions == b.remote.Reactions {
					return 0
				}
				if a.remote.Reactions == nil {
					return 1
				}
				return -1
			}
			if order == "hostThemeSortLikes" {
				return cmp.Compare(b.counts().Likes, a.counts().Likes)
			}
			return cmp.Compare(b.counts().Favorites, a.counts().Favorites)
		default:
			return popular(a, b)
		}
	})
	if !spotlight || order != "hostThemeSortPopular" || len(items) < 3 {
		return
	}
	// 保留榜首，为一周内新上架的主题保留两个展示位。
	var fresh []card
	for _, item := range items {
		if item.isNew(now) {
			fresh = append(fresh, item)
		}
	}
	slices.SortStableFunc(fresh, func(a, b card) int {
		if a.remote.IsOfficial != b.remote.IsOfficial {
			if a.remote.IsOfficial {
				return 1
			}
			return -1
		}
		return b.published().Compare(a.published())
	})
	pos := 1
	for _, item := range fresh[:min(2, len(fresh))] {
		if item.PackID == items[0].PackID {
			continue
		}
		i := slices.IndexFunc(items, func(c card) bool { return c.PackID == item.PackID })
		if i < pos {
			continue
		}
		copy(items[pos+1:i+1], items[pos:i])
		items[pos] = item
		pos++
	}
}
