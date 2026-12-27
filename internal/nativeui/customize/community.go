package customize

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 原页面的收藏状态保存在 WebView 本地。服务只返回总数，不提供当前用户的标记查询。
type marks map[string]mark
type mark struct {
	Liked       bool `json:"liked,omitempty"`
	Saved       bool `json:"saved,omitempty"`
	LikePending bool `json:"likePending,omitempty"`
	SavePending bool `json:"savePending,omitempty"`
}

const markJob = "theme-marks"

// 自定义镜像的错误可能包含带签名的 URL 或代理认证信息。
var endpoint = regexp.MustCompile(`(?i)(?:https?|socks5h?)://[^\s"'<>]+`)

func publicFailure(err error) error {
	if err == nil {
		return nil
	}
	if text := err.Error(); endpoint.MatchString(text) {
		return errors.New(endpoint.ReplaceAllString(text, "…"))
	}
	return err
}

func (g *gallery) loadLocalState() {
	svc, lang := g.Svc, g.Lang
	var path string
	var cached *model.CommunityThemeCatalog
	values := marks{}
	g.Load("theme-marks-read", func() error {
		dir := svc.GetAppInfo().DataDir
		if !filepath.IsAbs(dir) {
			return os.ErrInvalid
		}
		path = filepath.Join(dir, "theme_marks.json")
		root, err := os.OpenRoot(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer root.Close()
		cached = readCatalog(root, lang)
		if _, err = root.Lstat("theme_marks.json"); errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return json.Unmarshal(readAsset(root, "theme_marks.json", 2<<20), &values)
	}, func(err error) {
		if current := g.cloud.Peek(); cached != nil && len(current.Themes) == 0 {
			cached.Error = current.Error
			g.cloud.Set(cached)
		}
		if err != nil || values == nil {
			g.Toast(g.T("hostThemeMarkSaveFailed"))
			return
		}
		g.marksPath = path
		g.marks.Set(&values)
		g.retryMarks()
	})
}

func saveMarks(path string, values marks) error {
	data, err := json.Marshal(values)
	if err != nil {
		return err
	}
	if len(data) > 2<<20 {
		return os.ErrInvalid
	}
	return store.WriteFileAtomically(path, data, true)
}

func (g *gallery) selectAuthor(key string) {
	if g.author.Peek() == key {
		key = ""
	}
	g.author.Set(key)
	g.page.Set(1)
}

func authorBadge(name string) {
	letter := "?"
	for _, r := range name {
		letter = strings.ToUpper(string(r))
		break
	}
	ui.Box().Style(s.Width(20), s.Height(20), s.Align(s.Center), s.Justify(s.Center), s.Radius(10), s.Background(s.Palette.Accent.Alpha(.13)), s.TextColor(s.Palette.Accent)).Children(func() {
		ui.Text(letter).Style(s.FontSize(10), s.FontWeight(s.Bold))
	})
}

func (g *gallery) authorRow(c card) {
	ui.Row().Style(s.Height(32), s.Gap(4), s.Padding(2, 6, 2, 10), s.Align(s.Center), s.Radius(12), s.Background(func() s.Color { return kit.Colors().Low.Alpha(.7) })).Children(func() {
		if !g.Private && c.AuthorName != "" {
			row := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Hover(s.TextColor(s.Palette.Accent)))
			if c.Source == community && c.remote != nil {
				row.OnClick(func() { g.selectAuthor(cmp.Or(c.remote.AuthorKey, c.remote.AuthorGitHub, c.AuthorName)) }).Tooltip(g.T("hostThemeFilterByAuthorHint"))
			} else if c.AuthorURL != "" {
				row.OnClick(func() { g.link(c.AuthorURL) }).Tooltip(g.T("hostThemeOpenAuthorProfile"))
			}
			row.Children(func() {
				authorBadge(c.AuthorName)
				ui.Text(c.AuthorName).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.MaxLines(1))
			})
			if c.AuthorURL != "" {
				kit.IconButton("arrow-up-right", g.T("hostThemeOpenAuthorProfile"), func() { g.link(c.AuthorURL) }).Style(s.Width(22), s.Height(24))
			}
		}
		kit.Spacer()
		ui.DynamicOn(func() mark { return (*g.marks.Get())[c.markKey()] }, func(m mark) { g.reactions(c, m) })
	})
}

func (g *gallery) reactions(c card, m mark) {
	public := c.remote != nil && c.remote.UID != "" && c.remote.Reactions != nil
	disabled := func() bool { g.marks.Get(); return g.Busy(markJob) || g.marksPath == "" }
	button := func(icon, key, kind string, count int64, active, pending bool) {
		label, tip := "", g.T(key)
		if public {
			label = strconv.FormatInt(count, 10)
		} else {
			tip += " · " + g.T("hostThemeMarkLocal")
		}
		if pending {
			tip += " · " + g.T("hostThemeMarkPending")
		}
		button := action(icon, label, func() { g.toggle(c, kind, public) }).Checked(active).Label(g.T(key)).Tooltip(tip).Style(s.MinWidth(26), s.Height(26), s.Padding(0, 6)).Disabled(disabled)
		if pending {
			button.Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Right(2), s.Top(2), s.Width(4), s.Height(4), s.Radius(2), s.Background(s.Palette.Warning))
			})
		}
	}
	like, save := "hostThemeLike", "hostThemeSave"
	if m.Liked {
		like = "hostThemeUnlike"
	}
	if m.Saved {
		save = "hostThemeUnsave"
	}
	button("thumbs-up", like, "like", c.counts().Likes, m.Liked, m.LikePending)
	button("bookmark", save, "favorite", c.counts().Favorites, m.Saved, m.SavePending)
}

func (g *gallery) leaderBar() {
	ui.Row().Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(.45)), s.Padding(10, 0, 4, 0), s.Align(s.Center), s.Gap(6)).Children(func() {
		action("trophy", g.T("hostThemeLeaderboardTitle"), func() { g.leaders.Set(true) }).Tooltip(g.T("hostThemeLeaderboardViewAll")).Children(func() {
			ui.Text(func() string { return strconv.Itoa(len(g.cloud.Get().Contributors)) }).Style(s.FontSize(11))
			kit.Icon("chevron-right", 12)
		})
		ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border.Alpha(.65)))
		ui.Row().Style(s.Grow(1), s.Width(0), s.Align(s.Center), s.Gap(6), s.Overflow(s.Clip)).Children(func() {
			ui.Dynamic(func() {
				people := g.cloud.Get().Contributors
				for _, official := range []bool{false, true} {
					shown := 0
					for _, a := range people {
						if a.IsOfficial != official {
							continue
						}
						id, name := cmp.Or(a.ID, a.GitHub, a.Name), cmp.Or(a.Name, a.GitHub, a.ID)
						ui.ButtonBase().Checked(func() bool { return g.author.Get() == id }).OnClick(func() { g.selectAuthor(id) }).Tooltip(g.T("hostThemeFilterByAuthorHint")).Style(toggleStyle, s.MaxWidth(135)).Children(func() {
							if official {
								kit.Icon("shield-check", 13)
							} else {
								ui.Text(fmt.Sprintf("#%d", cmp.Or(a.CommunityRank, a.Rank))).Style(s.FontWeight(s.Semibold))
							}
							authorBadge(name)
							ui.Text(name).Style(s.FontSize(11.5), s.MaxLines(1))
						})
						shown++
						if shown == 3 || official {
							break
						}
					}
				}
			})
		})
		action("arrow-up-right", g.T("hostThemeLeaderboardJoin"), g.submit).Checked(true)
	})
}

func (g *gallery) toggle(c card, kind string, public bool) {
	key := c.markKey()
	values := maps.Clone(*g.marks.Peek())
	m := values[key]
	if kind == "like" {
		m.Liked = !m.Liked
		m.LikePending = public || m.LikePending
	} else {
		m.Saved = !m.Saved
		m.SavePending = public || m.SavePending
	}
	if m == (mark{}) {
		delete(values, key)
	} else {
		values[key] = m
	}
	g.commitMarks(values, true)
}

func (g *gallery) retryMarks() {
	if g.marksPath == "" || g.fetching.Peek() || g.cloud.Peek().Error != "" || len(g.cloud.Peek().Themes) == 0 {
		return
	}
	for _, m := range *g.marks.Peek() {
		if m.LikePending || m.SavePending {
			g.commitMarks(maps.Clone(*g.marks.Peek()), false)
			return
		}
	}
}

func (g *gallery) commitMarks(values marks, changed bool) {
	path, svc, ctx := g.marksPath, g.Svc, g.Ctx
	known := map[string]bool{}
	for _, item := range g.cloud.Peek().Themes {
		if item.Reactions != nil && item.UID != "" {
			known[strings.ToLower(item.UID)] = true
		}
	}
	var pending, synced bool
	g.Do(markJob, func() error {
		if changed {
			if err := saveMarks(path, values); err != nil {
				return err
			}
		}
		for uid, m := range values {
			if !known[uid] || ctx.Err() != nil {
				pending = pending || m.LikePending || m.SavePending
				continue
			}
			if m.LikePending {
				_, err := svc.SetCommunityThemeReaction(uid, "like", m.Liked)
				m.LikePending = err != nil
				synced = synced || err == nil
			}
			if m.SavePending && ctx.Err() == nil {
				_, err := svc.SetCommunityThemeReaction(uid, "favorite", m.Saved)
				m.SavePending = err != nil
				synced = synced || err == nil
			}
			pending = pending || m.LikePending || m.SavePending
			if m == (mark{}) {
				delete(values, uid)
			} else {
				values[uid] = m
			}
		}
		if synced {
			return saveMarks(path, values)
		}
		return nil
	}, func() {
		g.marks.Set(&values)
		if pending {
			g.Toast(g.T("hostThemeMarkPending"))
		}
		if synced && !g.fetching.Peek() {
			var updated model.CommunityThemeCatalog
			g.Load("theme-community", func() error { updated = svc.ListCommunityThemes(false); return nil }, func(err error) {
				if err == nil && len(updated.Themes) > 0 {
					g.cloud.Set(&updated)
				}
			})
		}
	})
}

func (g *gallery) leaderboard(panel ui.Element) {
	title := g.T("hostThemeLeaderboardTitle")
	closeDialog := func() { g.leaders.Set(false) }
	query := ui.NewSignal("")
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title:      title,
		Subtitle:   g.T("hostThemeLeaderboardFooterHint"),
		Icon:       "trophy",
		Width:      680,
		CloseLabel: g.T("commonClose"),
		OnClose:    closeDialog,
	}, func() {
		ui.SearchField(query).Placeholder(g.T("hostThemeLeaderboardSearchPlaceholder"))
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			found := false
			for _, official := range []bool{false, true} {
				first := true
				for _, author := range g.cloud.Get().Contributors {
					if author.IsOfficial != official || !strings.Contains(strings.ToLower(author.Name+" "+author.ID+" "+author.GitHub), q) {
						continue
					}
					if first {
						if official {
							kit.Heading(g.T("hostThemeLeaderboardMaintainerSection"))
						} else {
							kit.Heading(g.T("hostThemeLeaderboardCommunitySection"))
						}
						first = false
					}
					found = true
					g.creator(author)
				}
			}
			if !found {
				kit.Empty(g.T("hostThemeLeaderboardEmptySearch"), "")
			}
		})
	}, func() {
		kit.DialogPrimaryButton(g.T("commonClose"), "", closeDialog)
	})
}

func (g *gallery) creator(a model.CommunityThemeContributor) {
	kit.Toolbar(func() {
		if rank := cmp.Or(a.CommunityRank, a.Rank); rank > 0 {
			kit.Muted(fmt.Sprintf("#%d", rank))
		}
		ui.Button(cmp.Or(a.Name, a.GitHub, a.ID)).OnClick(func() {
			g.switchTab(discover)
			g.author.Set(cmp.Or(a.ID, a.GitHub, a.Name))
			g.leaders.Set(false)
		})
		kit.Muted(g.count("hostThemeCreatorCount", a.ThemeCount))
		kit.Muted(g.T("hostThemeLeaderboardStatInstalls", "count", strconv.FormatInt(a.Downloads, 10)))
		kit.Muted(g.T("hostThemeLeaderboardStatLikes", "count", strconv.FormatInt(a.Likes, 10)))
		kit.Muted(g.T("hostThemeLeaderboardStatSaves", "count", strconv.FormatInt(a.Favorites, 10)))
		kit.Spacer()
		ui.Text(fmt.Sprintf("%d %s", a.Score, g.T("hostThemeLeaderboardScoreUnit"))).Style(s.TextColor(s.Palette.Accent))
		if a.URL != "" {
			kit.IconButton("arrow-up-right", g.T("hostThemeOpenAuthorProfile"), func() { g.link(a.URL) })
		}
	})
}
