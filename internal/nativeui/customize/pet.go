package customize

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"maps"
	"math"
	"path/filepath"
	"slices"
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
		// 有本地源目录时服务始终保留原清单中的精灵，故只给无本地源的草稿提供替换入口；
		// 本地源提供只读热重载，方便外部编辑精灵或壁纸后直接刷新预览。
		if d.SourceType != "" && d.SourceType != community {
			if pet == nil {
				ui.Text(e.T("composerHudPetUnsupportedTheme")).Style(s.TextColor(s.Palette.TextMuted))
			}
			if e.canReloadLocal() {
				outline("refresh-cw", e.T("themeWorkbenchReloadLocal"), e.reloadLocalPreview).Disabled(e.busy).Style(s.AlignSelf(s.Start), s.Height(28))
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
					e.ConfirmDanger(e.T("themeWorkbenchClearWallpaper")+" · "+e.T("hostThemeBadgePet"), e.Mask(d.Manifest.DisplayName), e.T("themeWorkbenchClearWallpaper"), func() {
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

func (e *workbench) canReloadLocal() bool {
	return e.Svc != nil && e.original.Source != "" && e.original.Source != community && e.original.PackID != ""
}

// 仅只读重新扫描源目录素材以刷新预览；保留原目录保护，且不覆盖尚未保存的配色/文案草稿。
func (e *workbench) reloadLocalPreview() {
	if !e.canReloadLocal() || e.busy() {
		return
	}
	if issue := e.sourceIssue.Peek(); issue != "" {
		e.Toast(issue)
		return
	}
	svc, src, id := e.Svc, e.original.Source, e.original.PackID
	var pack model.EditableThemePack
	e.Load("theme-reload-local", func() error {
		var err error
		pack, err = svc.GetEditableThemePack(src, id)
		if err == nil {
			localPet(svc, &pack)
		}
		return err
	}, func(err error) {
		if err != nil {
			e.Error(errors.New(e.T("themeWorkbenchOpenFailed", "error", err.Error())))
			return
		}
		if e.sourceIssue.Peek() == "" {
			e.applyReloadedLocalPack(pack)
		}
	})
}

func (e *workbench) applyReloadedLocalPack(pack model.EditableThemePack) {
	assets := map[string]string{}
	maps.Copy(assets, pack.WallpaperURLs)
	maps.Copy(assets, pack.PetSpriteURLs)
	e.sources = assets
	e.pictures = make(map[artKey]*ui.Signal[*artwork])
	e.warnings = pack.Warnings

	prev := e.doc.Peek()
	next := *prev
	if !prev.dirty && len(pack.Variants) > 0 {
		variants := slices.Clone(pack.Variants)
		for i := range variants {
			fillCore(&variants[i])
		}
		next.Variants = variants
		next.Manifest = pack.Manifest
		next.Manifest.DisplayName = cmp.Or(next.Manifest.DisplayName, e.original.title(), pack.PackID)
		if e.variant.Peek() >= len(variants) {
			e.variant.Set(0)
		}
	} else {
		next.Manifest.ComposerPet = pack.Manifest.ComposerPet
	}
	if pet := next.Manifest.ComposerPet; pet == nil {
		e.stage.Set("")
	} else if curStage := e.stage.Peek(); curStage != "" && !slices.ContainsFunc(pet.Stages, func(st model.ThemeComposerPetStage) bool { return st.ID == curStage }) {
		e.stage.Set("")
	}
	e.doc.Set(&next)
	e.resetControls()
	e.Toast(e.T("themeWorkbenchReloadLocalDone"))
}

func (e *workbench) petControls() {
	pet := e.doc.Get().Manifest.ComposerPet
	if pet == nil {
		return
	}
	name := cmp.Or(pet.Name, e.T("hostThemeBadgePet"))
	poses := []string{"idle", "walk", "turbo", "tool", "thinking", "waitConfirm", "stageUp", "subagent", "sleep", "error"}
	kit.DialogSelect(e.pose, poses, func(pose string) string {
		switch pose {
		case "walk":
			return e.T("trayDispatchStreamingShort")
		case "turbo":
			return e.T("themeWorkbenchPetPoseTurbo")
		case "tool":
			return e.T("activityToolCall")
		case "thinking":
			return e.T("trayDispatchThinkingShort")
		case "waitConfirm":
			return e.T("nodeCheckPending")
		case "stageUp":
			return e.T("themeWorkbenchPetPoseStageUp")
		case "subagent":
			return e.T("themeWorkbenchPetPoseSubagent")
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
	case "walk", "turbo", "subagent":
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

func petAccentColor(pet *model.ThemeComposerPet, mode string) s.Color {
	fallback := s.Hex("#3894ea")
	if mode == "dark" {
		fallback = s.Hex("#52dafa")
	}
	if pet == nil || len(pet.Palette) == 0 {
		return fallback
	}
	pal := pet.Palette[mode]
	return colorOr(cmp.Or(pal.Glint, pal.Water), fallback)
}

func petAllowsSubagentSquad(pet *model.ThemeComposerPet) bool {
	return pet == nil || pet.Effects == nil || pet.Effects.SubagentSquad == nil || *pet.Effects.SubagentSquad
}

// 与 HUD 保持一致：处于高阶形态时，迷你跟班倒序复用更低阶段及基础形态精灵图。
func petSubagentSpecs(pet *model.ThemeComposerPet, mode, stage string) []spriteSpec {
	if pet == nil || !petAllowsSubagentSquad(pet) {
		return nil
	}
	stageIdx := -1
	if stage != "" {
		stageIdx = slices.IndexFunc(pet.Stages, func(st model.ThemeComposerPetStage) bool { return st.ID == stage })
	}
	if stageIdx < 0 {
		sp := petSpec(pet, mode, "")
		if sp.src == "" {
			return nil
		}
		return []spriteSpec{sp}
	}
	var pool []spriteSpec
	for i := stageIdx - 1; i >= 0; i-- {
		sp := petSpec(pet, mode, pet.Stages[i].ID)
		if sp.src != "" {
			pool = append(pool, sp)
		}
	}
	if base := petSpec(pet, mode, ""); base.src != "" {
		pool = append(pool, base)
	}
	return pool
}

func petPreviewStep(pose string) time.Duration {
	switch pose {
	case "turbo":
		return 75 * time.Millisecond
	case "stageUp":
		return 95 * time.Millisecond
	default:
		return 150 * time.Millisecond
	}
}

func drawPetEffects(p *ui.Painter, dst ui.Rect, accent s.Color, pose string, tick int, animate bool) float32 {
	switch pose {
	case "turbo":
		p.Fill(ui.Rect{X: dst.X + dst.W*.12, Y: dst.Y + dst.H*.82, W: dst.W * .76, H: 4}, accent.Alpha(.28), 2)
		shift := float32(0)
		if animate {
			shift = float32(tick%3) * 3
		}
		for i, ratio := range []float32{.34, .58} {
			w := float32(14 - i*4)
			p.Fill(ui.Rect{X: dst.X - w - 5 - shift, Y: dst.Y + dst.H*ratio, W: w, H: 2.5}, accent.Alpha(.55-float32(i)*.15), 1.25)
		}
		return 0
	case "stageUp":
		phase := float64(tick%12) / 12.0
		hop := float32(0)
		if animate {
			hop = float32(math.Sin(phase*math.Pi)) * 6
		}
		glowAlpha := float32(.22)
		if animate {
			glowAlpha = float32(.16 + .2*math.Sin(phase*math.Pi))
		}
		p.Fill(ui.Rect{X: dst.X + dst.W*.08, Y: dst.Y + dst.H*.78, W: dst.W * .84, H: 5}, accent.Alpha(glowAlpha), 2.5)
		for i, pt := range [][2]float32{{-.12, .18}, {1.04, .12}, {.5, -.08}} {
			pulse := float32(1)
			if animate {
				pulse = float32(.45 + .55*math.Sin((phase+float64(i)*.28)*math.Pi*2))
			}
			sz := float32(3.5) + pulse*1.5
			p.Fill(ui.Rect{X: dst.X + dst.W*pt[0], Y: dst.Y + dst.H*pt[1] - hop*.6, W: sz, H: sz}, accent.Alpha(.35+.55*pulse), sz*.5)
		}
		return -hop
	default:
		return 0
	}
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
	var squadBitmaps []*ui.Bitmap
	if pose == "subagent" {
		for _, subSpec := range petSubagentSpecs(pet, mode, stage) {
			if subArt := e.picture(subSpec.src, subSpec.render != "auto"); subArt != nil {
				if subBmp, ok := subArt.source.(*ui.Bitmap); ok {
					squadBitmaps = append(squadBitmaps, subBmp)
				}
			}
		}
	}
	accent := petAccentColor(pet, mode)
	box := ui.Box().Label(e.Mask(cmp.Or(pet.Name, e.T("hostThemeBadgePet")))).Style(s.Width(s.Fill), s.NoShrink(true), s.Height(s.Length(spec.size)))
	playing := kit.WatchMotion(box)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		tick := 0
		animate := playing() && !p.ReduceMotion() && pose != "sleep" && pose != "error"
		if animate {
			step := petPreviewStep(pose)
			tick = int(p.Now().UnixMilli()/step.Milliseconds()%24 + 24)
			p.RepaintAfter(step)
		}
		side := min(r.H, r.W)
		baseX := r.X + (r.W-side)*.5
		mini := side * .56
		if pose == "subagent" && len(squadBitmaps) > 0 {
			totalW := side + 2*(mini+2)
			baseX = r.X + max(0, (r.W-totalW)*.5)
		}
		dst := ui.Rect{X: baseX, Y: r.Y + float32(spec.offset), W: side, H: side}
		dy := drawPetEffects(p, dst, accent, pose, tick, animate)
		dst.Y += dy
		p.ImageRegion(bitmap, spriteFrame(w, h, mode == "dark", pose, tick), dst)
		if pose == "subagent" && len(squadBitmaps) > 0 {
			subPoses := [2]string{"walk", "tool"}
			for i := range 2 {
				sb := squadBitmaps[i%len(squadBitmaps)]
				sw, sh := sb.Size()
				frame := spriteFrame(sw, sh, mode == "dark", subPoses[i], tick+2+i*3)
				if frame.W == 0 {
					continue
				}
				subDst := ui.Rect{
					X: baseX + side + 2 + float32(i)*(mini+2),
					Y: dst.Y + side - mini,
					W: mini,
					H: mini,
				}
				p.ImageRegion(sb, frame, subDst, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, .86-float32(i)*.08)})
			}
		}
	})
	return ""
}
