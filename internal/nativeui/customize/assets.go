package customize

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"image"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/svgraster"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/wallpaper"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type artKey struct {
	src   string
	pixel bool
}
type artwork struct {
	source      ui.ImageSource
	motion      *wallpaper.Motion
	unsupported []string
}

func imageData(data string) (string, []byte) {
	header, encoded, ok := strings.Cut(data, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") || len(encoded) > base64.StdEncoding.EncodedLen(4<<20) {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", nil
	}
	return strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"), raw
}

// 源包只约束压缩后的字节大小。解码前再限制像素数，避免畸形尺寸耗尽内存。
func rasterOK(raw []byte, mime string) bool {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	return err == nil && (mime == "" || mime == "image/"+format) && (format == "png" || format == "jpeg" || format == "webp") && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 32768 && cfg.Height <= 32768 && int64(cfg.Width)*int64(cfg.Height) <= 32<<20
}

// 主题服务已校验内联壁纸，拖入图片只接受位图。
func decodeArt(data string, maxSide int, pixel bool) artwork {
	return decodePreview(data, maxSide, pixel, true)
}

func decodePreview(data string, maxSide int, pixel, animate bool) artwork {
	mime, raw := imageData(data)
	if mime == "image/svg+xml" {
		if len(raw) > 512<<10 {
			return artwork{}
		}
		if composite, ok := svgraster.RenderWithRasterImages(raw, maxSide, pixel); ok {
			art := artwork{source: composite}
			if animate && bytes.Contains(raw, []byte("@keyframes")) {
				art.motion = svgraster.PreviewMotion(raw, min(maxSide, 1080), pixel)
				art.unsupported = []string{"@keyframes"}
			}
			return art
		}
		svg, err := ui.ParseSVG(raw)
		if err != nil {
			return artwork{}
		}
		if w, h := svg.Size(); !(w > 0 && h > 0 && w <= 32768 && h <= 32768) {
			return artwork{}
		}
		art := artwork{source: svg, unsupported: svg.Unsupported()}
		if animate && bytes.Contains(raw, []byte("@keyframes")) {
			art.motion = svgraster.PreviewMotion(raw, min(1080, maxSide), pixel)
			if art.motion != nil {
				art.unsupported = slices.DeleteFunc(slices.Clone(art.unsupported), func(name string) bool {
					return name == "@keyframes" || strings.Join(strings.Fields(name), "") == "@media(prefers-reduced-motion:reduce)"
				})
			} else if !slices.Contains(art.unsupported, "@keyframes") {
				art.unsupported = append(art.unsupported, "@keyframes")
			}
		}
		return art
	}
	if !rasterOK(raw, mime) {
		return artwork{}
	}
	bitmap, err := ui.DecodeBitmapScaled(raw, maxSide)
	if err != nil {
		return artwork{}
	}
	if pixel {
		bitmap.Pixelated()
	}
	return artwork{source: bitmap}
}

func (e *workbench) data(src string) string {
	return cmp.Or(e.doc.Peek().InlineWallpapers[src], e.sources[src])
}

// 按可见场景解码。编辑颜色和透明度时复用同一图像，像素化版本与平滑版本分开。
func (e *workbench) picture(src string, pixel bool) *artwork {
	key := artKey{src, pixel}
	if signal := e.pictures[key]; signal != nil {
		return signal.Get()
	}
	data := e.data(src)
	if data == "" {
		return &artwork{}
	}
	if len(e.pictures) >= 16 {
		for k := range e.pictures {
			delete(e.pictures, k)
			break
		}
	}
	signal := ui.NewSignal[*artwork](nil)
	e.pictures[key] = signal
	job := "theme-art/" + src
	if pixel {
		job = "theme-pixel/" + src
	}
	var art artwork
	e.Load(job, func() error { art = decodeArt(data, 1600, pixel); return nil }, func(error) { signal.Set(&art) })
	return signal.Get()
}

func (e *workbench) wallpaper(spec *model.ThemeWallpaperSpec, mode string, strong bool, fit ui.Fit, alignTop bool) string {
	art := e.picture(spec.Src, spec.Rendering == "pixelated")
	if art == nil {
		return e.T("commonLoading")
	}
	if art.source == nil {
		ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(spec.Src), "."))
		if ext != "WEBP" && ext != "JPG" && ext != "JPEG" && ext != "PNG" && ext != "SVG" {
			ext = ""
		}
		return strings.TrimSpace(e.T("themeImgDecodeFailed") + " " + ext)
	}
	// 壁纸面板中的预览缩略图保持静止，场景画布才需要持续绘制。
	ui.Show(func() bool { return art.motion != nil && !ui.Current().Preferences().ReduceMotion }, func() {
		art.motion.View(fit).Style(layer, s.Opacity(wallOpacity(*spec, strong)))
	}, func() { drawStaticWallpaper(art, spec, mode, strong, fit, alignTop) })
	return ""
}

func drawStaticWallpaper(art *artwork, spec *model.ThemeWallpaperSpec, mode string, strong bool, fit ui.Fit, alignTop bool) {
	source := art.source
	if svg, ok := source.(*ui.SVG); ok {
		source = svg.WithDark(mode == "dark")
	}
	img := ui.Image(func() ui.ImageSource { return source }).Fit(fit)
	if alignTop {
		img.ObjectPosition(.5, 0)
	}
	img.Style(layer, s.Opacity(wallOpacity(*spec, strong))).IgnoreInput(true).AccessHidden(true)
}

func wallOpacity(spec model.ThemeWallpaperSpec, strong bool) float64 {
	if strong && spec.OpacityStrong > 0 {
		return spec.OpacityStrong
	}
	return cmp.Or(spec.OpacityDefault, spec.Opacity, 1.0)
}

func (e *workbench) imageWarning(art *artwork) {
	switch {
	case art == nil:
		ui.Text(e.T("commonLoading")).Style(s.TextColor(s.Palette.TextMuted))
	case art.source == nil:
		ui.Text(e.T("themeImgDecodeFailed")).Style(s.TextColor(s.Palette.Warning))
	case len(art.unsupported) > 0:
		ui.Text(e.T("themePreviewSimplifiedSVG")).Style(kit.MutedStyle, s.MaxLines(3)).Tooltip(strings.Join(art.unsupported, ", "))
	}
}
