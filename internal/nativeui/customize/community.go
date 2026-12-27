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
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// 服务仅返回总数，当前用户的收藏和点赞标记保存在本机。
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
		g.savedMarks = &values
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
	disabled := func() bool { g.marks.Get(); return g.marksPath == "" }
	button := func(icon, key, kind string, count int64, active, pending bool) {
		label, tip := "", g.T(key)
		if public {
			label = strconv.FormatInt(count, 10)
			total := "hostThemeLikeCount"
			if kind == "favorite" {
				total = "hostThemeFavoriteCount"
			}
			tip += " · " + g.T(total, "count", label, "rawCount", label)
		}
		if !public || g.cloud.Peek().MarksLocalOnly {
			tip += " · " + g.T("hostThemeMarkLocal")
		}
		if pending {
			tip += " · " + g.T("hostThemeMarkPending")
		}
		button := action(icon, label, func() { g.toggle(c, kind, public && !g.cloud.Peek().MarksLocalOnly) }).Checked(active).Label(g.T(key)).Tooltip(tip).Style(s.MinWidth(26), s.Height(26), s.Padding(0, 6)).Disabled(disabled)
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
	m := (*g.marks.Peek())[key]
	if kind == "like" {
		m.Liked = !m.Liked
		m.LikePending = public || m.LikePending
	} else {
		m.Saved = !m.Saved
		m.SavePending = public || m.SavePending
	}
	g.saveMark(key, m, public)
}

// 本机标记先落盘。连续点击合并最后一份快照，网络响应只更新对应 UID 下的一个动作。
func (g *gallery) saveMark(key string, m mark, sync bool) {
	values := maps.Clone(*g.marks.Peek())
	if m == (mark{}) {
		delete(values, key)
	} else {
		values[key] = m
	}
	g.marks.Set(&values)
	g.writingMarks = true
	g.syncAfterSave = g.syncAfterSave || sync
	path := g.marksPath
	g.Load(markJob, func() error { return saveMarks(path, values) }, func(err error) {
		retry := g.syncAfterSave
		g.writingMarks, g.syncAfterSave = false, false
		if err != nil {
			g.marks.Set(g.savedMarks)
			g.Toast(g.T("hostThemeMarkSaveFailed"))
		} else {
			g.savedMarks = &values
			if retry {
				g.retryMarks()
			}
		}
	})
}

func (g *gallery) retryMarks() {
	cloud := g.cloud.Peek()
	if g.marksPath == "" || g.fetching.Peek() || cloud.Error != "" || cloud.MarksLocalOnly {
		return
	}
	if g.writingMarks {
		g.syncAfterSave = true
		return
	}
	for _, item := range cloud.Themes {
		if item.UID == "" || item.Reactions == nil {
			continue
		}
		uid := strings.ToLower(item.UID)
		m := (*g.marks.Peek())[uid]
		if m.LikePending {
			g.syncMark(uid, "like", m.Liked)
		}
		if m.SavePending {
			g.syncMark(uid, "favorite", m.Saved)
		}
	}
}

func (g *gallery) syncMark(uid, kind string, active bool) {
	svc := g.Svc
	var counts model.ThemeReactionCounts
	var err error
	g.Do(markJob+"/"+uid+"/"+kind, func() error {
		counts, err = svc.SetCommunityThemeReaction(uid, kind, active)
		return nil
	}, func() {
		if err == nil {
			updated := service.MergeCommunityReactions(*g.cloud.Peek(), []model.CommunityThemeItem{{UID: uid, Reactions: &counts}})
			g.cloud.Set(&updated)
			g.saveSnapshot(updated)
		}
		m := (*g.marks.Peek())[uid]
		if kind == "like" && m.Liked != active || kind == "favorite" && m.Saved != active {
			g.retryMarks()
			return
		}
		if err != nil {
			g.Toast(g.T("hostThemeMarkPending"))
			return
		}
		if kind == "like" {
			m.LikePending = false
		} else {
			m.SavePending = false
		}
		g.saveMark(uid, m, false)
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
		kit.DialogOutlineButton(g.T("commonClose"), "", closeDialog)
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
