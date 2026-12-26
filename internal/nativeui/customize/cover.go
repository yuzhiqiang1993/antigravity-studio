package customize

import (
	"cmp"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 服务仅提供经过归档校验的预览。只请求视口附近的封面，最多同时解码两个归档。
type coverJob struct {
	card    card
	pic     *ui.Signal[ui.ImageSource]
	started bool
}

func (g *gallery) visibleCover(box ui.Element, c card) *ui.Signal[ui.ImageSource] {
	if g.Svc == nil {
		return nil
	}
	job := &coverJob{card: c, pic: ui.NewSignal[ui.ImageSource](nil)}
	remove := func() {
		if i := slices.Index(g.coverQueue, job); i >= 0 {
			g.coverQueue = slices.Delete(g.coverQueue, i, i+1)
		}
	}
	ui.OnCleanup(remove)
	visible := box.InView(ui.InViewOptions{Margin: s.Edges{Bottom: 120}})
	ui.Watch(visible.Get, func(show, _ bool) {
		remove()
		if !show || job.started || job.pic.Peek() != nil {
			return
		}
		g.coverQueue = append(g.coverQueue, job)
		g.loadCovers()
	})
	return job.pic
}

func (g *gallery) loadCovers() {
	for len(g.coverQueue) > 0 && g.activeCovers < 2 && g.Ctx.Err() == nil {
		job := g.coverQueue[0]
		g.coverQueue = slices.Delete(g.coverQueue, 0, 1)
		job.started = true
		g.activeCovers++
		svc, c := g.Svc, job.card
		key := c.key() + "/" + c.Version
		var art artwork
		g.coverSequence++
		g.Load("theme-cover/"+strconv.FormatUint(g.coverSequence, 10), func() error {
			pack, err := svc.PreviewCommunityTheme(cmp.Or(c.UID, c.PackID))
			if err == nil {
				art = decodePreview(previewCover(pack), 720, c.CoverRendering == "pixelated", false)
			}
			return err
		}, func(err error) {
			g.activeCovers--
			job.started = false
			if err == nil && art.source != nil {
				job.pic.Set(art.source)
				g.cacheCover(key, job.pic)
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

func (g *gallery) cacheCover(key string, pic *ui.Signal[ui.ImageSource]) {
	if len(g.covers) >= 36 {
		for id := range g.covers {
			delete(g.covers, id)
			break
		}
	}
	g.covers[key] = pic
}

func (g *gallery) thumbnail(c card) *ui.Signal[ui.ImageSource] {
	key := c.key() + "/" + c.Version
	if pic := g.covers[key]; pic != nil {
		return pic
	}
	if c.CoverDataURL == "" {
		return nil
	}
	pic := ui.NewSignal[ui.ImageSource](nil)
	g.cacheCover(key, pic)
	data, pixel := c.CoverDataURL, c.CoverRendering == "pixelated"
	var art artwork
	g.Load("cover/"+key, func() error { art = decodePreview(data, 480, pixel, false); return nil }, func(error) { pic.Set(art.source) })
	return pic
}

func paletteCover(p coverColors) {
	ui.Box().Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .2, Y: .88}, Stops: []ui.GradientStop{{Color: p.surface.Alpha(.75)}, {At: .64, Color: s.Transparent}}}))
	ui.Box().Style(layer, ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: .8, Y: .18}, Stops: []ui.GradientStop{{Color: p.primary.Alpha(.36)}, {At: .56, Color: s.Transparent}}}))
}
