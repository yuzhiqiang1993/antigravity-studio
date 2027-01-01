package customize

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"os"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/nativeui/kit"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type photograph struct {
	img    image.Image
	slot   string
	accent s.Color
}

type crop struct {
	x, y, zoom, blur, wash float64
	tint                   s.Color
}

func loadPhoto(raw []byte, mime, slot string) *photograph {
	var img image.Image
	if mime == "image/svg+xml" {
		svg, err := ui.ParseSVG(raw)
		if err != nil || len(svg.Unsupported()) > 0 {
			return nil
		}
		img = svg.Image(1600, 900, nil)
	} else {
		if !rasterOK(raw, mime) {
			return nil
		}
		var err error
		img, _, err = image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil
		}
	}
	return &photograph{img: img, slot: slot, accent: sampleAccent(img)}
}

func (e *workbench) dropPhoto(path, slot string) {
	var photo *photograph
	badSize, badFile := errors.New(e.T("themeImgInvalidSize")), errors.New(e.T("themeImgDecodeFailed"))
	e.Do(writeKey, func() error {
		const limit = 25 << 20
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
			return badSize
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return err
		}
		if len(raw) > limit {
			return badSize
		}
		// 拖入的位图只做像素处理，SVG 原件须经服务选择器校验。
		photo = loadPhoto(raw, "", slot)
		if photo == nil {
			return badFile
		}
		return nil
	}, func() { e.photo.Set(photo) })
}

func (e *workbench) imageStudio(photo *photograph, panel ui.Element) {
	title := e.T("themeImgStudioTitle")
	start := crop{50, 36, 100, 0, 10, colorsFor(e.current(), false).bg}
	if photo.slot == "chat" {
		start.blur = 8
		start.wash = 38
	}
	settings := ui.NewSignal(start)
	preview := ui.NewSignal[ui.ImageSource](nil)
	ui.Watch(settings.Get, func(options, _ crop) {
		var bm *ui.Bitmap
		e.Load("theme-crop", func() error { bm = ui.NewBitmap(renderCrop(photo.img, options, 640, 360)); return nil }, func(error) { preview.Set(bm) })
	})
	closeDialog := func() { e.photo.Set(nil) }
	ui.Watch(e.photo.Get, func(next, prev *photograph) {
		if next == nil && prev == photo && e.busy() {
			e.photo.Set(photo)
		}
	})
	kit.DialogScaffold(panel, kit.DialogSpec{
		Title:         title,
		Icon:          "image",
		Width:         680,
		CloseLabel:    e.T("commonClose"),
		OnClose:       closeDialog,
		CloseDisabled: e.busy,
	}, func() {
		ui.Image(preview).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(255), s.MaxHeight(func() s.Length { return s.Px(ui.Current().Size().Get().Height * .32) }), s.Radius(10))
		ui.Column().Style(kit.DialogCardStyle).Children(func() {
			for _, option := range []struct {
				key    string
				lo, hi float64
				value  func(*crop) *float64
			}{
				{"themeImgFocusX", 0, 100, func(c *crop) *float64 { return &c.x }},
				{"themeImgFocusY", 0, 100, func(c *crop) *float64 { return &c.y }},
				{"themeImgZoom", 100, 170, func(c *crop) *float64 { return &c.zoom }},
				{"themeImgBlur", 0, 16, func(c *crop) *float64 { return &c.blur }},
				{"themeImgWash", 0, 70, func(c *crop) *float64 { return &c.wash }},
			} {
				label := e.T(option.key)
				n := ui.NewSignal(*option.value(&start))
				ui.Watch(settings.Get, func(current, _ crop) { n.Set(*option.value(&current)) })
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(label).Style(s.Width(130), s.MaxWidth(s.Percent(38)), s.MaxLines(2)).TooltipTruncated()
					ui.Slider(n, option.lo, option.hi).Label(label).Style(s.Grow(1)).OnChange(func() {
						current := settings.Peek()
						*option.value(&current) = math.Round(n.Peek())
						settings.Set(current)
					})
					unit := "%.0f%%"
					if option.key == "themeImgBlur" {
						unit = "%.0f px"
					}
					ui.Textf(unit, n).Style(s.Width(54))
				})
			}
		})
		kit.Toolbar(func() {
			kit.DialogOutlineButton(e.T("themeImgReset"), "rotate-ccw", func() { settings.Set(start) })
			kit.Spacer()
			ui.Box().Style(s.Width(24), s.Height(24), s.Radius(6), s.Background(photo.accent))
			for _, mode := range []string{"light", "dark"} {
				key := "themeImgExtractLight"
				if mode == "dark" {
					key = "themeImgExtractDark"
				}
				kit.DialogOutlineButton(e.T(key), "palette", func() {
					e.extract(photo.accent, mode)
					options := settings.Peek()
					options.tint = colorsFor(e.current(), false).bg
					settings.Set(options)
				}).Disabled(e.busy)
			}
		})
	}, func() {
		kit.DialogOutlineButton(e.T("commonClose"), "", closeDialog).Disabled(e.busy).Style(s.MarginRight(s.AutoMargin))
		kit.DialogOutlineButton(e.T("themeImgApplyBoth"), "", func() { e.applyCrop(photo, settings.Peek(), true) }).Disabled(e.busy)
		kit.DialogPrimaryButton(e.T("themeImgApplySlot"), "check", func() { e.applyCrop(photo, settings.Peek(), false) }).Disabled(e.busy)
	})
}

func (e *workbench) extract(accent s.Color, mode string) {
	idx := e.variant.Peek()
	for i, v := range e.doc.Peek().Variants {
		if v.Mode == mode {
			idx = i
			break
		}
	}
	e.change("", func(d *draft, v *model.EditableThemeVariant) {
		other := "dark"
		if mode == "dark" {
			other = "light"
		}
		src := baseVariant(d.PackID, v.Label, other)
		src.Seeds.Primary = hex(accent)
		generated := paired(src, d.PackID)
		if d.Variants[idx].Mode != mode {
			idx = len(d.Variants)
			d.Variants = append(d.Variants, generated)
		} else {
			d.Variants[idx].Seeds = generated.Seeds
			d.Variants[idx].Syntax = generated.Syntax
		}
	})
	e.variant.Set(idx)
	e.resetControls()
	if mode == "dark" {
		e.Toast(e.T("themeImgExtractedDark"))
	} else {
		e.Toast(e.T("themeImgExtractedLight"))
	}
}

func (e *workbench) applyCrop(photo *photograph, options crop, both bool) {
	var first, second string
	e.Do(writeKey, func() error {
		var err error
		first, err = jpegURL(renderCrop(photo.img, options, 1600, 900))
		if err == nil && both {
			options.blur = max(10, options.blur)
			options.wash = max(44, options.wash)
			second, err = jpegURL(renderCrop(photo.img, options, 1600, 900))
		}
		return err
	}, func() {
		if e.photo.Peek() != photo {
			return
		}
		e.change("", func(d *draft, v *model.EditableThemeVariant) {
			if both {
				assignImage(d, v, "home", first, ".jpg", .96)
				assignImage(d, v, "chat", second, ".jpg", .68)
			} else {
				assignImage(d, v, photo.slot, first, ".jpg", .92)
			}
		})
		e.photo.Set(nil)
		if both {
			e.showSlot("home")
			e.Toast(e.T("themeImgAppliedBoth"))
		} else {
			e.showSlot(photo.slot)
			e.Toast(e.T("themeImgAppliedSlot"))
		}
	})
}

func jpegURL(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
		return "", err
	}
	if buf.Len() > 4<<20 {
		return "", image.ErrFormat
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// 按色相统计饱和度加权样本，避免大片黑白背景掩盖小面积主题色。
func sampleAccent(img image.Image) s.Color {
	type bucket struct{ r, g, b, w float64 }
	var colors [12]bucket
	b := img.Bounds()
	for y := range 27 {
		for x := range 48 {
			r, g, bb, a := img.At(b.Min.X+x*b.Dx()/48, b.Min.Y+y*b.Dy()/27).RGBA()
			if a < 0x7800 {
				continue
			}
			c := s.RGB(uint8(r*255/a), uint8(g*255/a), uint8(bb*255/a))
			l, ch, h := lch(c)
			weight := float64(ch * ch * (1 - float32(math.Abs(float64(l-.55)))))
			bin := &colors[int((h+360)/30)%12]
			bin.r += float64(c.R) * weight
			bin.g += float64(c.G) * weight
			bin.b += float64(c.B) * weight
			bin.w += weight
		}
	}
	var best bucket
	for _, entry := range colors {
		if entry.w > best.w {
			best = entry
		}
	}
	if best.w < .01 {
		return s.Hex("#4f6d9a")
	}
	return s.RGB(uint8(best.r/best.w), uint8(best.g/best.w), uint8(best.b/best.w))
}

func renderCrop(src image.Image, options crop, w, h int) *image.RGBA {
	bounds := src.Bounds()
	sw, sh := float64(bounds.Dx()), float64(bounds.Dy())
	scale := max(float64(w)/sw, float64(h)/sh) * max(1, options.zoom/100)
	left, top := (sw-float64(w)/scale)*options.x/100, (sh-float64(h)/scale)*options.y/100
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	wash := uint32(min(100, max(0, options.wash)) * 255 / 100)
	mix := func(v, a uint32, tint uint8) uint8 {
		flat := (v >> 8) + (255-(a>>8))*uint32(tint)/255
		return uint8((flat*(255-wash) + uint32(tint)*wash) / 255)
	}
	for y := range h {
		sy := bounds.Min.Y + min(bounds.Dy()-1, max(0, int(top+float64(y)/scale)))
		for x := range w {
			sx := bounds.Min.X + min(bounds.Dx()-1, max(0, int(left+float64(x)/scale)))
			r, g, b, a := src.At(sx, sy).RGBA()
			dst.SetRGBA(x, y, color.RGBA{R: mix(r, a, options.tint.R), G: mix(g, a, options.tint.G), B: mix(b, a, options.tint.B), A: 255})
		}
	}
	if radius := int(math.Round(options.blur * float64(w) / 1600)); radius > 0 {
		tmp := image.NewRGBA(dst.Bounds())
		blurAxis(dst.Pix, tmp.Pix, w, h, 4, dst.Stride, radius)
		blurAxis(tmp.Pix, dst.Pix, h, w, dst.Stride, 4, radius)
	}
	return dst
}

// 两次一维滑动窗口即可模糊整幅壁纸，边缘延伸最后一个像素。
func blurAxis(src, dst []byte, span, lines, step, stride, radius int) {
	for line := range lines {
		for ch := range 4 {
			base := line*stride + ch
			pixel := func(pos int) int { return int(src[base+min(span-1, max(0, pos))*step]) }
			sum := 0
			for i := -radius; i <= radius; i++ {
				sum += pixel(i)
			}
			for x := range span {
				dst[base+x*step] = byte(sum / (2*radius + 1))
				sum += pixel(x+radius+1) - pixel(x-radius)
			}
		}
	}
}
