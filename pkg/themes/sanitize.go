package themes

import (
	"encoding/base64"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	// MaxInlineCoverSVGBytes 列表封面内联 SVG 的体积上限（64 KiB），避免大图撑爆内存。
	MaxInlineCoverSVGBytes = 64 << 10
	// MaxInlineCoverRasterBytes 列表封面内联轻量位图（WebP/JPG/PNG）的体积上限（260 KiB）。
	MaxInlineCoverRasterBytes = 260 << 10
)

func attachInlineCover(
	summary *model.ThemePackSummary,
	variants []parsedVariant,
	loader func(src string) (string, []byte, error),
) {
	if summary == nil || len(variants) == 0 || loader == nil {
		return
	}
	chosen := pickCoverVariant(variants)
	summary.CoverBackground = chosen.summary.Preview.Background
	if chosen.wallpaperSrc == "" {
		return
	}
	mimeType, rawBytes, err := loader(chosen.wallpaperSrc)
	if err != nil {
		return
	}
	limit := MaxInlineCoverRasterBytes
	if mimeType == "image/svg+xml" {
		limit = MaxInlineCoverSVGBytes
	}
	if len(rawBytes) == 0 || len(rawBytes) > limit {
		return
	}
	summary.CoverDataURL = "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(rawBytes)
	summary.CoverRendering = chosen.variant.WallpaperRendering
}

func pickCoverVariant(variants []parsedVariant) parsedVariant {
	for _, v := range variants {
		if v.wallpaperSrc != "" && v.variant.Mode == "light" {
			return v
		}
	}
	for _, v := range variants {
		if v.wallpaperSrc != "" {
			return v
		}
	}
	for _, v := range variants {
		if v.variant.Mode == "light" {
			return v
		}
	}
	return variants[0]
}

func pickStudioWallpaper(wp rawThemeWallpapers, studio *model.ThemeStudioOptions) (string, *model.ThemeWallpaperSpec) {
	preferred := ""
	if studio != nil {
		preferred = strings.ToLower(strings.TrimSpace(studio.WallpaperSlot))
	}
	if preferred == "none" {
		return "", nil
	}
	if preferred == "home" && wp.Home != nil && strings.TrimSpace(wp.Home.Src) != "" {
		return "home", wp.Home
	}
	if wp.Background != nil && strings.TrimSpace(wp.Background.Src) != "" {
		return "background", wp.Background
	}
	if wp.Home != nil && strings.TrimSpace(wp.Home.Src) != "" {
		return "home", wp.Home
	}
	return "", nil
}

func sanitizeSeeds(in model.ThemeSeeds) model.ThemeSeeds {
	core := func(v string) string {
		c, ok := NormalizeHexColor(v, false)
		if !ok {
			return ""
		}
		return c
	}
	extra := func(v string) string {
		c, ok := NormalizeHexColor(v, true)
		if !ok {
			return ""
		}
		return c
	}
	return model.ThemeSeeds{
		Background:        core(in.Background),
		Foreground:        core(in.Foreground),
		Primary:           core(in.Primary),
		PrimaryForeground: core(in.PrimaryForeground),
		CodeForeground:    core(in.CodeForeground),
		Sidebar:           extra(in.Sidebar),
		Card:              extra(in.Card),
		HomeGlow:          extra(in.HomeGlow),
		Border:            extra(in.Border),
		CardBorder:        extra(in.CardBorder),
		Link:              extra(in.Link),
		Success:           extra(in.Success),
		Warning:           extra(in.Warning),
		Error:             extra(in.Error),
		SidebarStrong:     extra(in.SidebarStrong),
		CardStrong:        extra(in.CardStrong),
		BorderStrong:      extra(in.BorderStrong),
		CardBorderStrong:  extra(in.CardBorderStrong),
	}
}

func sanitizeSyntax(in model.ThemeSyntax) model.ThemeSyntax {
	col := func(v string) string {
		c, ok := NormalizeHexColor(v, true)
		if !ok {
			return ""
		}
		return c
	}
	return model.ThemeSyntax{
		Comment: col(in.Comment), Punctuation: col(in.Punctuation), Property: col(in.Property),
		Deleted: col(in.Deleted), Inserted: col(in.Inserted), Tag: col(in.Tag),
		Constant: col(in.Constant), Number: col(in.Number), String: col(in.String),
		AttrName: col(in.AttrName), Builtin: col(in.Builtin), Operator: col(in.Operator),
		Variable: col(in.Variable), AttrValue: col(in.AttrValue), Keyword: col(in.Keyword),
		Function: col(in.Function), ClassName: col(in.ClassName), Regex: col(in.Regex),
	}
}

func sanitizeStudioOptions(in *model.ThemeStudioOptions) *model.ThemeStudioOptions {
	if in == nil {
		return nil
	}
	out := &model.ThemeStudioOptions{}
	if in.AmbientGlow != nil {
		v := *in.AmbientGlow
		out.AmbientGlow = &v
	}
	switch strings.ToLower(strings.TrimSpace(in.SurfaceBlur)) {
	case "none", "subtle", "frosted":
		out.SurfaceBlur = strings.ToLower(strings.TrimSpace(in.SurfaceBlur))
	}
	if in.CardOpacity != nil {
		op := *in.CardOpacity
		if op < 0.65 {
			op = 0.65
		} else if op > 1 {
			op = 1
		}
		out.CardOpacity = &op
	}
	switch strings.ToLower(strings.TrimSpace(in.WallpaperSlot)) {
	case "background", "home", "none":
		out.WallpaperSlot = strings.ToLower(strings.TrimSpace(in.WallpaperSlot))
	}
	return out
}

func buildPreviewPalette(mode string, seeds model.ThemeSeeds) model.ThemePreviewPalette {
	bg, surface, sidebar, primary, fg := "#090d16", "#111827", "#0d131f", "#38bdf8", "#f8fafc"
	if mode == "light" {
		bg, surface, sidebar, primary, fg = "#ffffff", "#f8fafc", "#f1f5f9", "#0284c7", "#0f172a"
	}
	if seeds.Background != "" {
		bg = seeds.Background
	}
	if seeds.Card != "" {
		surface = seeds.Card
	} else {
		surface = bg
	}
	if seeds.Sidebar != "" {
		sidebar = seeds.Sidebar
	} else {
		sidebar = bg
	}
	if seeds.Primary != "" {
		primary = seeds.Primary
	}
	if seeds.Foreground != "" {
		fg = seeds.Foreground
	}
	return model.ThemePreviewPalette{
		Background: bg,
		Surface:    surface,
		Sidebar:    sidebar,
		Primary:    primary,
		Foreground: fg,
	}
}

func normalizeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "light") {
		return "light"
	}
	return "dark"
}

func normalizeRendering(rendering string) string {
	if strings.EqualFold(strings.TrimSpace(rendering), "pixelated") {
		return "pixelated"
	}
	return "auto"
}

func clampOpacity(raw, fallback float64) float64 {
	if raw <= 0 || raw > 1 {
		return fallback
	}
	return raw
}

func safeHTTPURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "http://") {
		return trimmed
	}
	return ""
}

func cleanTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		trimmed := strings.TrimSpace(t)
		if trimmed == "" || len(trimmed) > 32 {
			continue
		}
		key := strings.ToLower(trimmed)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, trimmed)
		if len(out) >= 8 {
			break
		}
	}
	return out
}
