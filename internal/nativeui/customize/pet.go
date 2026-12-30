package customize

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"path/filepath"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const maxPetSpriteBytes = 512 << 10

func (e *workbench) petPanel() {
	ui.Dynamic(func() {
		d := e.doc.Get()
		pet := d.Manifest.ComposerPet
		kit.Toolbar(func() {
			ui.Text(e.T("hostThemeBadgePet")).Style(s.FontWeight(s.Semibold), s.Grow(1))
			if pet != nil && pet.Name != "" {
				ui.Text(e.Mask(pet.Name)).Style(s.MaxLines(1), s.MaxWidth(152))
			}
		})
		// 有本地源目录时服务始终保留原清单中的精灵，故只给无本地源的草稿提供替换入口。
		if d.SourceType != "" && d.SourceType != community {
			if pet == nil {
				ui.Text(e.T("composerHudPetUnsupportedTheme")).Style(s.TextColor(s.Palette.TextMuted))
			}
			return
		}
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			ui.Button("+ PNG / WebP").Label(e.T("hostThemeBadgePet") + " · PNG / WebP").OnClick(func() {
				if pet == nil {
					e.pickSprite()
					return
				}
				e.Confirm(e.T("hostThemeBadgePet"), e.Mask(d.Manifest.DisplayName), e.pickSprite)
			})
			if pet != nil {
				ui.Button(e.T("themeWorkbenchClearWallpaper")).OnClick(func() {
					e.Confirm(e.T("themeWorkbenchClearWallpaper")+" · "+e.T("hostThemeBadgePet"), e.Mask(d.Manifest.DisplayName), func() {
						e.change("", func(d *draft, _ *model.EditableThemeVariant) { d.Manifest.ComposerPet = nil })
						e.stage.Set("")
					})
				})
			}
		})
		ui.Text("8 × 4 / 5 / 8 / 10 · ≤ 1024 px · ≤ 512 KiB").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	})
}

func validSprite(data string) bool {
	mime, raw := imageData(data)
	if mime != "image/png" && mime != "image/webp" || len(raw) > maxPetSpriteBytes {
		return false
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || "image/"+format != mime || cfg.Width > 1024 || cfg.Height > 1024 || spriteFrame(cfg.Width, cfg.Height, false, "idle", 0).W == 0 {
		return false
	}
	_, err = ui.DecodeBitmap(raw)
	return err == nil
}

func (e *workbench) pickSprite() {
	svc, title := e.Svc, e.T("hostThemeBadgePet")
	var data, ext string
	bad := errors.New(title + " · PNG / WebP · 8 × 4 / 5 / 8 / 10 · ≤ 1024 px · ≤ 512 KiB")
	e.Do(writeKey, func() error {
		picked, err := svc.PickThemeWallpaperFile(title)
		if err != nil || picked.DataURL == "" {
			return err
		}
		ext = strings.ToLower(filepath.Ext(picked.FileName))
		if ext != ".png" && ext != ".webp" || picked.SizeBytes > maxPetSpriteBytes {
			return bad
		}
		if !validSprite(picked.DataURL) {
			return bad
		}
		data = picked.DataURL
		return nil
	}, func() {
		if data == "" {
			return
		}
		e.change("", func(d *draft, _ *model.EditableThemeVariant) {
			pet := model.ThemeComposerPet{Version: 1}
			if prev := d.Manifest.ComposerPet; prev != nil {
				pet = *prev
				pet.SpriteLight = ""
				pet.SpriteDark = ""
				pet.SheetLayout = ""
			}
			pet.Sprite = d.imageAsset(data, ext)
			d.Manifest.ComposerPet = &pet
		})
		e.stage.Set("")
		e.pose.Set("idle")
	})
}

func (e *workbench) petControls() {
	pet := e.doc.Get().Manifest.ComposerPet
	if pet == nil {
		return
	}
	name := cmp.Or(pet.Name, e.T("hostThemeBadgePet"))
	poses := []string{"idle", "walk", "tool", "thinking", "waitConfirm", "sleep", "error"}
	kit.DialogSelect(e.pose, poses, func(pose string) string {
		switch pose {
		case "walk":
			return e.T("trayDispatchStreamingShort")
		case "tool":
			return e.T("activityToolCall")
		case "thinking":
			return e.T("trayDispatchThinkingShort")
		case "waitConfirm":
			return e.T("nodeCheckPending")
		case "sleep":
			return "☾  Zzz"
		case "error":
			return e.T("activityFilterFailedStatus")
		default:
			return e.T("composerHudPreviewStatusIdle")
		}
	}).Label(e.T("hostThemeBadgePet")).Tooltip(e.Mask(name)).Style(s.Height(28), s.FontSize(12))
	if len(pet.Stages) == 0 {
		return
	}
	stages := []string{""}
	for _, st := range pet.Stages {
		stages = append(stages, st.ID)
	}
	kit.DialogSelect(e.stage, stages, func(id string) string { return cmp.Or(id, e.Mask(name)) }).Label(e.T("hostThemeBadgePet")).Style(s.Height(28), s.FontSize(12), s.MaxWidth(140))
}

type spriteSpec struct {
	src, render  string
	size, offset int
}

func petSpec(pet *model.ThemeComposerPet, mode, stage string) spriteSpec {
	asset := func(shared, light, dark string) string {
		if mode == "dark" {
			return cmp.Or(dark, shared)
		}
		return cmp.Or(light, shared)
	}
	sp := spriteSpec{src: asset(pet.Sprite, pet.SpriteLight, pet.SpriteDark), render: pet.Rendering, size: cmp.Or(pet.DisplaySize, 48)}
	if pet.GroundOffsetY != nil {
		sp.offset = *pet.GroundOffsetY
	}
	for _, st := range pet.Stages {
		if st.ID != stage {
			continue
		}
		if path := asset(st.Sprite, st.SpriteLight, st.SpriteDark); path != "" {
			sp.src = path
			sp.render = cmp.Or(st.Rendering, sp.render)
			sp.size = cmp.Or(st.DisplaySize, sp.size)
			if st.GroundOffsetY != nil {
				sp.offset = *st.GroundOffsetY
			}
		}
	}
	sp.src = strings.ReplaceAll(strings.TrimSpace(sp.src), "\\", "/")
	sp.size = min(64, max(28, sp.size))
	sp.offset = min(20, max(-10, sp.offset))
	return sp
}

// 第四行的前两格分别是休眠和异常，余下六格是思考。第五行仅在新版图集存在。
func spriteFrame(w, h int, dark bool, pose string, tick int) ui.Rect {
	side := w / 8
	if side < 16 || w%8 != 0 || h%side != 0 {
		return ui.Rect{}
	}
	rows := h / side
	start := 0
	switch rows {
	case 8, 10:
		rows /= 2
		if dark {
			start = rows
		}
	case 4, 5:
	default:
		return ui.Rect{}
	}
	row, col := 0, tick%8
	switch pose {
	case "walk":
		row = 1
	case "tool":
		row = 2
	case "sleep":
		row, col = 3, 0
	case "error":
		row, col = 3, 1
	case "thinking":
		row, col = 3, 2+tick%6
	case "waitConfirm":
		row = 2
		if rows == 5 {
			row = 4
		}
	}
	return ui.Rect{X: float32(col * side), Y: float32((start + row) * side), W: float32(side), H: float32(side)}
}

func (e *workbench) sprite(mode, stage, pose string, pet *model.ThemeComposerPet) string {
	if pet == nil {
		return ""
	}
	spec := petSpec(pet, mode, stage)
	if spec.src == "" {
		return ""
	}
	art := e.picture(spec.src, spec.render != "auto")
	if art == nil {
		return e.T("commonLoading")
	}
	bitmap, ok := art.source.(*ui.Bitmap)
	if !ok {
		return e.T("hostThemeBadgePet") + " · " + e.T("themeImgDecodeFailed") + " " + strings.ToUpper(strings.TrimPrefix(filepath.Ext(spec.src), "."))
	}
	w, h := bitmap.Size()
	if spriteFrame(w, h, false, pose, 0).W == 0 {
		return e.T("themeImgDecodeFailed")
	}
	box := ui.Box().Label(e.Mask(cmp.Or(pet.Name, e.T("hostThemeBadgePet")))).Style(s.Width(s.Fill), s.NoShrink(true), s.Height(s.Length(spec.size)))
	playing := kit.WatchMotion(box)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		tick := 0
		if playing() && pose != "sleep" && pose != "error" {
			const step = 150 * time.Millisecond
			tick = int(p.Now().UnixMilli()/step.Milliseconds()%24 + 24)
			p.RepaintAfter(step)
		}
		side := min(r.H, r.W)
		dst := ui.Rect{X: r.X + (r.W-side)*.5, Y: r.Y + float32(spec.offset), W: side, H: side}
		p.ImageRegion(bitmap, spriteFrame(w, h, mode == "dark", pose, tick), dst)
	})
	return ""
}
