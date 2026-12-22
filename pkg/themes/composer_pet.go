package themes

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	MaxComposerPetSpriteBytes     = 160 << 10 // 160 KiB（兼容 5 行高清精灵图）
	MaxComposerPetSpriteDimension = 1024
	ComposerPetCols               = 8
	ComposerPetMinFrameSize       = 16
	MaxComposerPetCaptionRunes    = 28
	MaxComposerPetNameRunes       = 48
	MaxComposerPetStages          = 4
	MaxComposerPetStageIDRunes    = 24
	MaxComposerPetStageTurns      = 999
)

var allowedComposerPetCaptionKeys = map[string]bool{
	"sleep":        true,
	"typing":       true,
	"thinking":     true,
	"deepThinking": true,
	"idea":         true,
	"stageUp":      true,
	"replying":     true,
	"replySpeed":   true,
	"replyTurbo":   true,
	"waitConfirm":  true,
	"compacting":   true,
	"switching":    true,
	"switched":     true,
	"toolFallback": true,
	"working":      true,
	"retrying":     true,
	"errQuota":     true,
	"errRate":      true,
	"errCtx":       true,
	"errAuth":      true,
	"errBusy":      true,
	"errNet":       true,
	"errGeneric":   true,
}

type validatedPetSprite struct {
	relPath     string
	absPath     string
	dataURL     string
	dual        bool
	rowsPerMode int
}

type validatedComposerPet struct {
	light           *model.ActiveComposerPetSlot
	dark            *model.ActiveComposerPetSlot
	sharedURL       string
	sharedStageURLs map[string]string
	spritePaths     []string
	spriteURLs      map[string]string
}

// ValidateComposerPet 校验 plugin.json 中的 composerPet 字段与精灵图文件，返回错误与告警列表。
func ValidateComposerPet(packDir string, raw *model.ThemeComposerPet) ([]string, []string) {
	if raw == nil {
		return nil, nil
	}
	_, errs, warns := loadValidatedComposerPet(packDir, raw)
	return errs, warns
}

// ReadPackComposerPetRaw 读取主题包 plugin.json 中声明的原始 composerPet 配置（未声明时返回 nil）。
func ReadPackComposerPetRaw(packDir string) *model.ThemeComposerPet {
	rawBytes, err := os.ReadFile(filepath.Join(packDir, "plugin.json"))
	if err != nil || int64(len(rawBytes)) > MaxManifestBytes {
		return nil
	}
	var doc struct {
		ComposerPet *model.ThemeComposerPet `json:"composerPet"`
	}
	if json.Unmarshal(StripJSONC(rawBytes), &doc) != nil {
		return nil
	}
	return doc.ComposerPet
}

func loadValidatedComposerPet(packDir string, raw *model.ThemeComposerPet) (*validatedComposerPet, []string, []string) {
	var errs, warns []string
	if raw.Version != 0 && raw.Version != 1 {
		errs = append(errs, fmt.Sprintf("composerPet.version 仅支持 1（收到 %d）", raw.Version))
	}
	if name := stripControlChars(strings.TrimSpace(raw.Name)); utf8.RuneCountInString(name) > MaxComposerPetNameRunes {
		errs = append(errs, fmt.Sprintf("composerPet.name 超过 %d 字符上限", MaxComposerPetNameRunes))
	}
	common, lightSp, darkSp, spritePaths, sErrs := loadPetSprites(packDir, raw)
	errs = append(errs, sErrs...)
	if common == nil && lightSp == nil && darkSp == nil && len(sErrs) == 0 {
		errs = append(errs, "composerPet 必须至少提供 sprite、spriteLight 或 spriteDark 之一")
		return nil, errs, warns
	}
	opts, oWarns := normalizePetOptions(raw)
	warns = append(warns, oWarns...)
	for k := range raw.Palette {
		if k != "light" && k != "dark" {
			warns = append(warns, fmt.Sprintf("composerPet.palette.%s 为未知键（仅支持 light / dark），已忽略", k))
		}
	}
	palLight, pErrL := sanitizePetPalette(raw.Palette, "light")
	palDark, pErrD := sanitizePetPalette(raw.Palette, "dark")
	captions, cErrs, cWarns := sanitizePetCaptions(raw.Captions, "composerPet.captions")
	errs = append(errs, pErrL...)
	errs = append(errs, pErrD...)
	errs = append(errs, cErrs...)
	warns = append(warns, cWarns...)

	spriteURLs := make(map[string]string)
	for _, sp := range []*validatedPetSprite{common, lightSp, darkSp} {
		if sp != nil {
			spriteURLs[sp.relPath] = sp.dataURL
		}
	}
	lightStages, darkStages, sharedStageURLs, stagePaths, stErrs, stWarns := loadPetStages(packDir, raw.Stages, opts, spriteURLs)
	spritePaths = append(spritePaths, stagePaths...)
	errs = append(errs, stErrs...)
	warns = append(warns, stWarns...)

	if len(errs) > 0 {
		return nil, errs, warns
	}
	res := assembleValidatedPet(common, lightSp, darkSp, spritePaths, opts, palLight, palDark, captions)
	res.spriteURLs = spriteURLs
	res.sharedStageURLs = sharedStageURLs
	if res.light != nil && len(lightStages) > 0 {
		res.light.Stages = lightStages
	}
	if res.dark != nil && len(darkStages) > 0 {
		res.dark.Stages = darkStages
	}
	return res, nil, warns
}

type normalizedPetOptions struct {
	rendering     string
	facing        string
	displaySize   int
	narrowSize    int
	groundOffset  int
	ripple        bool
	bubbles       bool
	subagentSquad bool
}

func loadPetSprites(packDir string, raw *model.ThemeComposerPet) (common, lightSp, darkSp *validatedPetSprite, paths, errs []string) {
	return loadPetSpriteGroup(packDir, "composerPet", raw.SheetLayout, raw.Sprite, raw.SpriteLight, raw.SpriteDark)
}

func loadPetSpriteGroup(packDir, prefix, rawLayout, sprite, spriteLight, spriteDark string) (common, lightSp, darkSp *validatedPetSprite, paths, errs []string) {
	layout := strings.ToLower(strings.TrimSpace(rawLayout))
	if layout != "" && layout != "single-4x8" && layout != "dual-8x8" && layout != "single-5x8" && layout != "dual-10x8" {
		errs = append(errs, fmt.Sprintf("%s.sheetLayout 仅支持 single-4x8、dual-8x8、single-5x8 或 dual-10x8（收到 %q）", prefix, rawLayout))
	}
	check := func(field, rel, expect string) *validatedPetSprite {
		if strings.TrimSpace(rel) == "" {
			return nil
		}
		sp, err := validatePetSpriteFile(packDir, rel, expect)
		if err != nil {
			errs = append(errs, field+": "+err.Error())
			return nil
		}
		paths = append(paths, sp.absPath)
		return sp
	}
	singleExpect := "single"
	if layout == "single-4x8" || layout == "single-5x8" {
		singleExpect = layout
	}
	common = check(prefix+".sprite", sprite, layout)
	lightSp = check(prefix+".spriteLight", spriteLight, singleExpect)
	darkSp = check(prefix+".spriteDark", spriteDark, singleExpect)
	return common, lightSp, darkSp, paths, errs
}

func loadPetStages(
	packDir string,
	rawStages []model.ThemeComposerPetStage,
	baseOpts normalizedPetOptions,
	spriteURLs map[string]string,
) (lightOut, darkOut []model.ActiveComposerPetStage, shared map[string]string, paths, errs, warns []string) {
	if len(rawStages) == 0 {
		return nil, nil, nil, nil, nil, nil
	}
	if len(rawStages) > MaxComposerPetStages {
		errs = append(errs, fmt.Sprintf("composerPet.stages 最多支持 %d 个进阶阶段（收到 %d 个）", MaxComposerPetStages, len(rawStages)))
		return nil, nil, nil, nil, errs, nil
	}
	seenIDs := make(map[string]bool, len(rawStages))
	shared = make(map[string]string)
	for i, st := range rawStages {
		prefix := fmt.Sprintf("composerPet.stages[%d]", i)
		id := strings.TrimSpace(st.ID)
		if !isValidPetStageID(id) {
			errs = append(errs, fmt.Sprintf("%s.id 须为 1..%d 位小写字母/数字/连字符/下划线（收到 %q）", prefix, MaxComposerPetStageIDRunes, st.ID))
			continue
		}
		if seenIDs[id] {
			errs = append(errs, fmt.Sprintf("%s.id %q 重复", prefix, id))
			continue
		}
		seenIDs[id] = true
		if st.MinTurns < 0 || st.MinTurns > MaxComposerPetStageTurns {
			errs = append(errs, fmt.Sprintf("%s.minTurns 须在 0..%d 范围内（收到 %d）", prefix, MaxComposerPetStageTurns, st.MinTurns))
		}
		if st.MinContextPct < 0 || st.MinContextPct > 100 {
			errs = append(errs, fmt.Sprintf("%s.minContextPct 须在 0..100 范围内（收到 %d）", prefix, st.MinContextPct))
		}
		if st.MinTurns <= 0 && st.MinContextPct <= 0 {
			errs = append(errs, fmt.Sprintf("%s 必须至少设置正整数 minTurns 或 minContextPct 之一", prefix))
		}
		stCommon, stLight, stDark, stPaths, sErrs := loadPetSpriteGroup(packDir, prefix, st.SheetLayout, st.Sprite, st.SpriteLight, st.SpriteDark)
		paths = append(paths, stPaths...)
		errs = append(errs, sErrs...)
		if stCommon == nil && stLight == nil && stDark == nil && len(sErrs) == 0 {
			errs = append(errs, fmt.Sprintf("%s 必须至少提供 sprite、spriteLight 或 spriteDark 之一", prefix))
		}
		for _, sp := range []*validatedPetSprite{stCommon, stLight, stDark} {
			if sp != nil {
				spriteURLs[sp.relPath] = sp.dataURL
			}
		}
		captions, cErrs, cWarns := sanitizePetCaptions(st.Captions, prefix+".captions")
		errs = append(errs, cErrs...)
		warns = append(warns, cWarns...)

		stRendering := baseOpts.rendering
		if r := strings.ToLower(strings.TrimSpace(st.Rendering)); r != "" {
			if r == "pixelated" || r == "auto" {
				stRendering = r
			} else {
				warns = append(warns, fmt.Sprintf("%s.rendering %q 无效，已继承基础设置", prefix, st.Rendering))
			}
		}
		stFacing := baseOpts.facing
		if f := strings.ToLower(strings.TrimSpace(st.Facing)); f != "" {
			if f == "left" || f == "right" {
				stFacing = f
			} else {
				warns = append(warns, fmt.Sprintf("%s.facing %q 无效，已继承基础设置", prefix, st.Facing))
			}
		}
		stDisplay := baseOpts.displaySize
		if st.DisplaySize != 0 {
			stDisplay = clampInt(st.DisplaySize, 28, 64)
		}
		stNarrow := baseOpts.narrowSize
		if st.NarrowSize != 0 {
			stNarrow = clampInt(st.NarrowSize, 24, 52)
		}
		stGround := baseOpts.groundOffset
		if st.GroundOffsetY != nil {
			stGround = clampInt(*st.GroundOffsetY, -10, 20)
		}

		makeStage := func(sp *validatedPetSprite, useShared bool) model.ActiveComposerPetStage {
			url := sp.dataURL
			if useShared {
				url = ""
			}
			return model.ActiveComposerPetStage{
				ID:            id,
				MinTurns:      st.MinTurns,
				MinContextPct: st.MinContextPct,
				SpriteDataURL: url,
				DualSheet:     sp.dual,
				RowsPerMode:   sp.rowsPerMode,
				Rendering:     stRendering,
				DisplaySize:   stDisplay,
				NarrowSize:    stNarrow,
				Facing:        stFacing,
				GroundOffsetY: stGround,
				Captions:      captions,
			}
		}
		if stCommon != nil && stLight == nil && stDark == nil {
			shared[id] = stCommon.dataURL
			lightOut = append(lightOut, makeStage(stCommon, true))
			darkOut = append(darkOut, makeStage(stCommon, true))
			continue
		}
		if stLight != nil {
			lightOut = append(lightOut, makeStage(stLight, false))
		} else if stCommon != nil {
			lightOut = append(lightOut, makeStage(stCommon, false))
		}
		if stDark != nil {
			darkOut = append(darkOut, makeStage(stDark, false))
		} else if stCommon != nil {
			darkOut = append(darkOut, makeStage(stCommon, false))
		}
	}
	if len(shared) == 0 {
		shared = nil
	}
	return lightOut, darkOut, shared, paths, errs, warns
}

func isValidPetStageID(id string) bool {
	if id == "" || len(id) > MaxComposerPetStageIDRunes {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func normalizePetOptions(raw *model.ThemeComposerPet) (normalizedPetOptions, []string) {
	var warns []string
	opts := normalizedPetOptions{
		rendering:     "pixelated",
		facing:        "left",
		displaySize:   clampIntOrDefault(raw.DisplaySize, 28, 64, 44),
		narrowSize:    clampIntOrDefault(raw.NarrowSize, 24, 52, 36),
		groundOffset:  9,
		ripple:        true,
		bubbles:       true,
		subagentSquad: true,
	}
	if r := strings.ToLower(strings.TrimSpace(raw.Rendering)); r != "" {
		if r == "pixelated" || r == "auto" {
			opts.rendering = r
		} else {
			warns = append(warns, fmt.Sprintf("composerPet.rendering %q 无效，已回退 pixelated", raw.Rendering))
		}
	}
	if f := strings.ToLower(strings.TrimSpace(raw.Facing)); f != "" {
		if f == "left" || f == "right" {
			opts.facing = f
		} else {
			warns = append(warns, fmt.Sprintf("composerPet.facing %q 无效，已回退 left", raw.Facing))
		}
	}
	if raw.GroundOffsetY != nil {
		opts.groundOffset = clampInt(*raw.GroundOffsetY, -10, 20)
	}
	if raw.Effects != nil {
		if raw.Effects.Ripple != nil {
			opts.ripple = *raw.Effects.Ripple
		}
		if raw.Effects.Bubbles != nil {
			opts.bubbles = *raw.Effects.Bubbles
		}
		if raw.Effects.SubagentSquad != nil {
			opts.subagentSquad = *raw.Effects.SubagentSquad
		}
	}
	return opts, warns
}

func assembleValidatedPet(
	common, lightSp, darkSp *validatedPetSprite,
	spritePaths []string,
	opts normalizedPetOptions,
	palLight, palDark *model.ThemeComposerPetPalette,
	captions map[string]map[string]string,
) *validatedComposerPet {
	makeSlot := func(sp *validatedPetSprite, shared bool, pal *model.ThemeComposerPetPalette) *model.ActiveComposerPetSlot {
		if sp == nil {
			return nil
		}
		url := sp.dataURL
		if shared {
			url = ""
		}
		return &model.ActiveComposerPetSlot{
			SpriteDataURL: url,
			DualSheet:     sp.dual,
			RowsPerMode:   sp.rowsPerMode,
			Rendering:     opts.rendering,
			DisplaySize:   opts.displaySize,
			NarrowSize:    opts.narrowSize,
			Facing:        opts.facing,
			GroundOffsetY: opts.groundOffset,
			Palette:       pal,
			Ripple:        opts.ripple,
			Bubbles:       opts.bubbles,
			SubagentSquad: opts.subagentSquad,
			Captions:      captions,
		}
	}
	res := &validatedComposerPet{spritePaths: spritePaths}
	if common != nil && lightSp == nil && darkSp == nil {
		res.sharedURL = common.dataURL
		res.light = makeSlot(common, true, palLight)
		res.dark = makeSlot(common, true, palDark)
		return res
	}
	if lightSp != nil {
		res.light = makeSlot(lightSp, false, palLight)
	} else if common != nil {
		res.light = makeSlot(common, false, palLight)
	}
	if darkSp != nil {
		res.dark = makeSlot(darkSp, false, palDark)
	} else if common != nil {
		res.dark = makeSlot(common, false, palDark)
	}
	return res
}

func validatePetSpriteFile(packDir, relPath, expectedLayout string) (*validatedPetSprite, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	if !strings.HasPrefix(cleaned, "assets/") {
		return nil, fmt.Errorf("精灵图必须位于 assets/ 目录下: %s", relPath)
	}
	absPath, err := ResolveContainedFile(packDir, cleaned)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	mime := ""
	switch ext {
	case ".png":
		mime = "image/png"
	case ".webp":
		mime = "image/webp"
	default:
		return nil, fmt.Errorf("仅支持 .png 或 .webp 透明精灵图（收到 %q）", ext)
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > MaxComposerPetSpriteBytes {
		return nil, fmt.Errorf("精灵图体积须在 1..%d 字节内（当前 %d 字节）", MaxComposerPetSpriteBytes, len(data))
	}
	if err := validateRasterMagic(ext, data); err != nil {
		return nil, err
	}
	w, h, err := decodePetSpriteDimensions(ext, data)
	if err != nil {
		return nil, err
	}
	if w <= 0 || h <= 0 || w > MaxComposerPetSpriteDimension || h > MaxComposerPetSpriteDimension {
		return nil, fmt.Errorf("精灵图尺寸超出上限 %dx%d（当前 %dx%d）", MaxComposerPetSpriteDimension, MaxComposerPetSpriteDimension, w, h)
	}
	if w%ComposerPetCols != 0 {
		return nil, fmt.Errorf("精灵图宽度 %d 必须能被 %d 列整除", w, ComposerPetCols)
	}
	frame := w / ComposerPetCols
	if frame < ComposerPetMinFrameSize {
		return nil, fmt.Errorf("单格尺寸 %dpx 过小（至少 %dpx）", frame, ComposerPetMinFrameSize)
	}
	var (
		dual        bool
		rowsPerMode int
	)
	switch expectedLayout {
	case "single-4x8":
		if h != frame*4 {
			return nil, fmt.Errorf("single-4x8 高度应为 %dpx（4 行 × %dpx），实际 %dpx", frame*4, frame, h)
		}
		dual, rowsPerMode = false, 4
	case "single-5x8":
		if h != frame*5 {
			return nil, fmt.Errorf("single-5x8 高度应为 %dpx（5 行 × %dpx），实际 %dpx", frame*5, frame, h)
		}
		dual, rowsPerMode = false, 5
	case "dual-8x8":
		if h != frame*8 {
			return nil, fmt.Errorf("dual-8x8 高度应为 %dpx（8 行 × %dpx），实际 %dpx", frame*8, frame, h)
		}
		dual, rowsPerMode = true, 4
	case "dual-10x8":
		if h != frame*10 {
			return nil, fmt.Errorf("dual-10x8 高度应为 %dpx（10 行 × %dpx），实际 %dpx", frame*10, frame, h)
		}
		dual, rowsPerMode = true, 5
	case "single":
		switch h {
		case frame * 4:
			dual, rowsPerMode = false, 4
		case frame * 5:
			dual, rowsPerMode = false, 5
		default:
			return nil, fmt.Errorf("精灵图 %dx%d 不符合 4×8（高 %d）或 5×8（高 %d）标准网格", w, h, frame*4, frame*5)
		}
	default:
		switch h {
		case frame * 4:
			dual, rowsPerMode = false, 4
		case frame * 5:
			dual, rowsPerMode = false, 5
		case frame * 8:
			dual, rowsPerMode = true, 4
		case frame * 10:
			dual, rowsPerMode = true, 5
		default:
			return nil, fmt.Errorf("精灵图 %dx%d 不符合 4×8（高 %d）、5×8（高 %d）、8×8（高 %d）或 10×8（高 %d）标准网格", w, h, frame*4, frame*5, frame*8, frame*10)
		}
	}
	return &validatedPetSprite{
		relPath:     cleaned,
		absPath:     absPath,
		dataURL:     "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data),
		dual:        dual,
		rowsPerMode: rowsPerMode,
	}, nil
}

func decodePetSpriteDimensions(ext string, data []byte) (int, int, error) {
	if ext == ".png" {
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return 0, 0, fmt.Errorf("解析 PNG 尺寸失败: %w", err)
		}
		return cfg.Width, cfg.Height, nil
	}
	return decodeWebPDimensions(data)
}

func decodeWebPDimensions(data []byte) (int, int, error) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, errors.New("WebP 文件头无效")
	}
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		w := 1 + (int(data[24]) | int(data[25])<<8 | int(data[26])<<16)
		h := 1 + (int(data[27]) | int(data[28])<<8 | int(data[29])<<16)
		return w, h, nil
	case "VP8L":
		if data[20] != 0x2F {
			return 0, 0, errors.New("VP8L 签名无效")
		}
		bits := binary.LittleEndian.Uint32(data[21:25])
		return int(bits&0x3FFF) + 1, int((bits>>14)&0x3FFF) + 1, nil
	case "VP8 ":
		if data[23] != 0x9D || data[24] != 0x01 || data[25] != 0x2A {
			return 0, 0, errors.New("VP8 帧头无效")
		}
		w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3FFF)
		h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3FFF)
		return w, h, nil
	default:
		return 0, 0, fmt.Errorf("不支持的 WebP 块类型 %q", chunk)
	}
}

func sanitizePetPalette(palMap map[string]model.ThemeComposerPetPalette, mode string) (*model.ThemeComposerPetPalette, []string) {
	if len(palMap) == 0 {
		return nil, nil
	}
	raw, ok := palMap[mode]
	if !ok {
		return nil, nil
	}
	var errs []string
	check := func(field, val string) string {
		trimmed := strings.TrimSpace(val)
		if trimmed == "" {
			return ""
		}
		hexColor, valid := NormalizeHexColor(trimmed, false)
		if !valid {
			errs = append(errs, fmt.Sprintf("composerPet.palette.%s.%s 须为不透明 Hex 色（收到 %q）", mode, field, val))
			return ""
		}
		return hexColor
	}
	out := model.ThemeComposerPetPalette{
		Water: check("water", raw.Water),
		Glint: check("glint", raw.Glint),
		Paper: check("paper", raw.Paper),
		Ink:   check("ink", raw.Ink),
	}
	if out == (model.ThemeComposerPetPalette{}) {
		return nil, errs
	}
	return &out, errs
}

func sanitizePetCaptions(raw map[string]map[string]string, prefix string) (map[string]map[string]string, []string, []string) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	var errs, warns []string
	out := make(map[string]map[string]string)
	for localeKey, entries := range raw {
		norm := NormalizeLocaleTag(localeKey)
		if norm == "" {
			errs = append(errs, fmt.Sprintf("%s 不支持语言 %q（仅允许 zh-CN 与 en）", prefix, localeKey))
			continue
		}
		for k, v := range entries {
			if !allowedComposerPetCaptionKeys[k] {
				warns = append(warns, fmt.Sprintf("%s.%s.%s 为未知键，已忽略", prefix, localeKey, k))
				continue
			}
			clean := stripControlChars(strings.TrimSpace(v))
			if clean == "" {
				continue
			}
			if utf8.RuneCountInString(clean) > MaxComposerPetCaptionRunes {
				errs = append(errs, fmt.Sprintf("%s.%s.%s 超过 %d 字符上限", prefix, localeKey, k, MaxComposerPetCaptionRunes))
				continue
			}
			if out[norm] == nil {
				out[norm] = make(map[string]string)
			}
			out[norm][k] = clean
		}
	}
	if len(out) == 0 {
		return nil, errs, warns
	}
	return out, errs, warns
}

func stripControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func clampIntOrDefault(val, lo, hi, fallback int) int {
	if val == 0 {
		return fallback
	}
	return clampInt(val, lo, hi)
}

func clampInt(val, lo, hi int) int {
	if val < lo {
		return lo
	}
	if val > hi {
		return hi
	}
	return val
}
