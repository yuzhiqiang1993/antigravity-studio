package customize

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/svgraster"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 一个版本只保留一个封面任务，目录快照被在线数据替换时可复用已完成或在途的工作。
type coverJob struct {
	card                 card
	pic                  *ui.Signal[ui.ImageSource]
	motion               *ui.Signal[*kit.WallpaperMotion]
	data                 string
	started, triedMotion bool
}

func (c card) coverKey() string {
	key := c.key() + "/" + c.Version
	if c.Source == community && c.remote != nil {
		key += "/" + c.remote.SHA256
	}
	return key
}

func (g *gallery) thumbnail(c card) *coverJob {
	key := c.coverKey()
	if job := g.covers[key]; job != nil {
		job.card = c
		return job
	}
	if c.CoverDataURL == "" && (c.Source != community || !c.HasWallpaper || c.remote == nil) {
		return nil
	}
	if len(g.covers) >= 24 {
		for id, job := range g.covers {
			if !job.started && !slices.Contains(g.coverQueue, job) {
				delete(g.covers, id)
				break
			}
		}
	}
	job := &coverJob{card: c, pic: ui.NewSignal[ui.ImageSource](nil), motion: ui.NewSignal[*kit.WallpaperMotion](nil)}
	g.covers[key] = job
	return job
}

func (g *gallery) showCover(box ui.Element, job *coverJob) {
	near := box.InView(ui.InViewOptions{Margin: s.Edges{Bottom: 120}})
	visible := box.InView(ui.InViewOptions{})
	hover := ui.NewSignal(false)
	box.OnHover(hover.Set)
	window := ui.Current()
	hidden := window.WindowHidden()
	active := func() bool { return !hidden.Get() && !g.opening.Get() && g.editor.Get() == nil }
	remove := func() {
		if i := slices.Index(g.coverQueue, job); i >= 0 {
			g.coverQueue = slices.Delete(g.coverQueue, i, i+1)
		}
	}
	ui.OnCleanup(remove)
	ui.Watch(func() bool { return active() && near.Get() }, func(show, _ bool) {
		remove()
		if !show || job.started || job.pic.Peek() != nil {
			return
		}
		g.coverQueue = append(g.coverQueue, job)
		g.loadCovers()
	})
	play := func() bool {
		return active() && visible.Get() && !g.batch.Get() && !window.Preferences().ReduceMotion && (g.autoplay.Get() || hover.Get())
	}
	ui.Watch(func() bool { return job.pic.Get() != nil && play() }, func(on, _ bool) {
		if !on || job.triedMotion || job.data == "" {
			return
		}
		job.triedMotion = true
		data, pixel := job.data, job.card.CoverRendering == "pixelated"
		job.data = ""
		var motion *kit.WallpaperMotion
		g.Load("cover-motion/"+job.card.coverKey(), func() error {
			_, raw := imageData(data)
			motion = svgraster.PreviewMotion(raw, 480, pixel)
			return nil
		}, func(error) { job.motion.Set(motion) })
	})
	ui.Show(func() bool { return job.pic.Get() != nil }, func() {
		ui.Box().Style(layer, s.Enter(s.Opacity(0)), s.Origin(.5, .35), s.GroupHover(s.Scale(1.035)), ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut}})).Children(func() {
			ui.Show(func() bool { return play() && job.motion.Get() != nil }, func() {
				job.motion.Peek().CoverView().Style(layer)
			}, func() {
				ui.Image(job.pic).Fit(ui.Cover).ObjectPosition(.5, 0).Style(layer)
			})
		})
	})
}

func (g *gallery) loadCovers() {
	for len(g.coverQueue) > 0 && g.activeCovers < 4 && g.Ctx.Err() == nil {
		job := g.coverQueue[0]
		g.coverQueue = slices.Delete(g.coverQueue, 0, 1)
		job.started = true
		g.activeCovers++
		svc, ctx, c := g.Svc, g.Ctx, job.card
		data := c.CoverDataURL
		var art artwork
		g.coverSequence++
		g.Load("theme-cover/"+strconv.FormatUint(g.coverSequence, 10), func() error {
			if data == "" {
				var err error
				id := cmp.Or(c.UID, c.PackID)
				data, err = svc.CommunityThemeCover(ctx, id, c.remote.SHA256)
				if err != nil && c.remote.ArchiveURL != "" && ctx.Err() == nil {
					// 兼容旧索引以及只同步了归档的镜像。
					var pack model.EditableThemePack
					pack, err = svc.PreviewCommunityTheme(id)
					data = previewCover(pack)
				}
				if err != nil {
					return err
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			art = decodePreview(data, 480, c.CoverRendering == "pixelated", false)
			return nil
		}, func(err error) {
			g.activeCovers--
			job.started = false
			if err == nil && art.source != nil {
				if strings.HasPrefix(data, "data:image/svg+xml;") {
					job.data = data
				}
				job.pic.Set(art.source)
			} else if c.remote != nil && c.remote.ArchiveURL == "" && job.card.remote != nil && job.card.remote.ArchiveURL != "" {
				g.coverQueue = append(g.coverQueue, job)
			}
			g.loadCovers()
		})
	}
}

func previewCover(pack model.EditableThemePack) string {
	var data string
	for _, v := range pack.Variants {
		for _, wp := range []*model.ThemeWallpaperSpec{v.Wallpapers.Home, v.Wallpapers.Background, v.Wallpapers.Chat} {
			if wp == nil || pack.WallpaperURLs[wp.Src] == "" {
				continue
			}
			data = pack.WallpaperURLs[wp.Src]
			if v.Mode == "light" {
				return data
			}
			break
		}
	}
	return data
}

func paletteCover(p coverColors) {
	ui.Box().Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .2, Y: .88}, Stops: []ui.GradientStop{{Color: p.surface.Alpha(.75)}, {At: .64, Color: s.Transparent}}}))
	ui.Box().Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .8, Y: .18}, Stops: []ui.GradientStop{{Color: p.primary.Alpha(.36)}, {At: .56, Color: s.Transparent}}}))
}
