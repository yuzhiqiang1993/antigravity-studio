package svgraster

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	"math"
	"strings"
	"sync"
)

// 多层 SVG 可含数十张独立 AVIF。限制并行解码数量，绘制仍严格按文档顺序。
func decodeRasterLayers(ops []svgRasterOp) map[string]*image.RGBA {
	cache := make(map[string]*image.RGBA)
	var pending []string
	for _, op := range ops {
		href := op.def.href
		if _, ok := cache[href]; !ok {
			cache[href] = nil
			pending = append(pending, href)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	budget := 32 << 20
	for i := range min(4, len(pending)) {
		wg.Go(func() {
			for j := i; j < len(pending); j += 4 {
				href := pending[j]
				img := decodeEmbeddedRaster(href)
				mu.Lock()
				if img != nil {
					budget -= len(img.Pix) / 4
					if budget < 0 {
						mu.Unlock()
						return
					}
					cache[href] = img
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return cache
}

func decodeEmbeddedRaster(href string) *image.RGBA {
	meta, payload, ok := strings.Cut(href, ",")
	if !ok {
		return nil
	}
	raw, err := decodeSVGDataPayload(meta, payload)
	if err != nil || len(raw) == 0 || len(raw) > 4<<20 {
		return nil
	}
	var decoded image.Image
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width > 0 && cfg.Height > 0 && int64(cfg.Width)*int64(cfg.Height) <= 16<<20 {
		decoded, _, _ = image.Decode(bytes.NewReader(raw))
	}
	if decoded == nil {
		decoded = decodePlatformRaster(raw)
	}
	if decoded == nil {
		return nil
	}
	if rgba, ok := decoded.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba
	}
	b := decoded.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), decoded, b.Min, draw.Src)
	return out
}

func decodeSVGDataPayload(meta, payload string) ([]byte, error) {
	// 兼容普通 base64 与 URL-encoded base64（如 %2F、%2B）。
	data := unescapePercent(payload)
	if !strings.Contains(strings.ToLower(meta), ";base64") {
		return data, nil
	}
	clean := make([]byte, 0, len(data))
	for _, c := range data {
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '=' {
			continue
		}
		clean = append(clean, c)
	}
	return base64.RawStdEncoding.DecodeString(string(clean))
}

func unescapePercent(s string) []byte {
	if !strings.ContainsRune(s, '%') {
		return []byte(s)
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := hexNibble(s[i+1]); ok1 {
				if lo, ok2 := hexNibble(s[i+2]); ok2 {
					out = append(out, hi<<4|lo)
					i += 2
					continue
				}
			}
		}
		out = append(out, s[i])
	}
	return out
}

func hexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func drawSVGImageOp(dst, src *image.RGBA, op svgRasterOp, rootToPx aff2d) {
	if op.opacity <= 0 {
		return
	}
	sw, sh := float64(src.Bounds().Dx()), float64(src.Bounds().Dy())
	if sw <= 0 || sh <= 0 {
		return
	}
	x := parseSVGLength(op.def.x, op.vw, 0)
	y := parseSVGLength(op.def.y, op.vh, 0)
	w, h := sw, sh
	if op.def.hasW && op.def.hasH {
		w = parseSVGLength(op.def.w, op.vw, sw)
		h = parseSVGLength(op.def.h, op.vh, sh)
	} else if op.def.hasW {
		w = parseSVGLength(op.def.w, op.vw, sw)
		h = w * sh / sw
	} else if op.def.hasH {
		h = parseSVGLength(op.def.h, op.vh, sh)
		w = h * sw / sh
	}
	if w <= 0 || h <= 0 {
		return
	}

	elemToPx := rootToPx.mul(op.ctm).mul(aff2d{a: 1, d: 1, e: x, f: y})
	srcToElem := viewBoxMatrix(rectF{x1: sw, y1: sh}, w, h, op.def.par)
	srcToPx := elemToPx.mul(srcToElem)
	inv, ok := srcToPx.invert()
	if !ok {
		return
	}

	// 目标裁剪区域 = 画布边界 ∩ 元素视口框 ∩ 祖先 clipPath / 嵌套 svg 视口。
	clipPx := rectF{x0: 0, y0: 0, x1: float64(dst.Bounds().Dx()), y1: float64(dst.Bounds().Dy())}
	clipPx = clipPx.intersect(transformBounds(elemToPx, rectF{x1: w, y1: h}))
	if op.clip != nil {
		clipPx = clipPx.intersect(transformBounds(rootToPx, *op.clip))
	}
	if clipPx.empty() {
		return
	}

	minX, maxX := max(0, int(math.Floor(clipPx.x0))), min(dst.Bounds().Dx(), int(math.Ceil(clipPx.x1)))
	minY, maxY := max(0, int(math.Floor(clipPx.y0))), min(dst.Bounds().Dy(), int(math.Ceil(clipPx.y1)))
	alphaScale := min(1, max(0, op.opacity))
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	for py := minY; py < maxY; py++ {
		dy := float64(py) + 0.5
		rowOff := py * dst.Stride
		for px := minX; px < maxX; px++ {
			sx, sy := inv.apply(float64(px)+0.5, dy)
			if sx < 0 || sy < 0 || sx >= sw || sy >= sh {
				continue
			}
			sr, sg, sb, sa := sampleRGBA(src, srcW, srcH, sx, sy, op.pixelated)
			if sa == 0 {
				continue
			}
			if alphaScale < 0.999 {
				sr = uint8(float64(sr)*alphaScale + 0.5)
				sg = uint8(float64(sg)*alphaScale + 0.5)
				sb = uint8(float64(sb)*alphaScale + 0.5)
				sa = uint8(float64(sa)*alphaScale + 0.5)
				if sa == 0 {
					continue
				}
			}
			blendPremulPixel(dst.Pix[rowOff+px*4:], sr, sg, sb, sa)
		}
	}
}

func sampleRGBA(src *image.RGBA, w, h int, sx, sy float64, pixelated bool) (r, g, b, a uint8) {
	if pixelated {
		ix, iy := min(w-1, max(0, int(sx))), min(h-1, max(0, int(sy)))
		off := iy*src.Stride + ix*4
		return src.Pix[off], src.Pix[off+1], src.Pix[off+2], src.Pix[off+3]
	}
	fx, fy := sx-0.5, sy-0.5
	x0 := min(w-1, max(0, int(math.Floor(fx))))
	y0 := min(h-1, max(0, int(math.Floor(fy))))
	x1, y1 := min(w-1, x0+1), min(h-1, y0+1)
	tx, ty := min(1, max(0, fx-float64(x0))), min(1, max(0, fy-float64(y0)))
	w00, w10, w01, w11 := (1-tx)*(1-ty), tx*(1-ty), (1-tx)*ty, tx*ty
	o00, o10 := y0*src.Stride+x0*4, y0*src.Stride+x1*4
	o01, o11 := y1*src.Stride+x0*4, y1*src.Stride+x1*4
	ch := func(k int) uint8 {
		v := float64(src.Pix[o00+k])*w00 + float64(src.Pix[o10+k])*w10 + float64(src.Pix[o01+k])*w01 + float64(src.Pix[o11+k])*w11
		return uint8(min(255, max(0, v+0.5)))
	}
	return ch(0), ch(1), ch(2), ch(3)
}

func blendImageOver(dst, src *image.RGBA) {
	w := min(dst.Bounds().Dx(), src.Bounds().Dx())
	h := min(dst.Bounds().Dy(), src.Bounds().Dy())
	for y := 0; y < h; y++ {
		dRow, sRow := y*dst.Stride, y*src.Stride
		for x := 0; x < w; x++ {
			so := sRow + x*4
			sa := src.Pix[so+3]
			if sa == 0 {
				continue
			}
			blendPremulPixel(dst.Pix[dRow+x*4:], src.Pix[so], src.Pix[so+1], src.Pix[so+2], sa)
		}
	}
}

func blendPremulPixel(dst []byte, sr, sg, sb, sa uint8) {
	if sa == 255 {
		dst[0], dst[1], dst[2], dst[3] = sr, sg, sb, 255
		return
	}
	inv := uint32(255 - sa)
	dst[0] = uint8(min(255, uint32(sr)+(uint32(dst[0])*inv+127)/255))
	dst[1] = uint8(min(255, uint32(sg)+(uint32(dst[1])*inv+127)/255))
	dst[2] = uint8(min(255, uint32(sb)+(uint32(dst[2])*inv+127)/255))
	dst[3] = uint8(min(255, uint32(sa)+(uint32(dst[3])*inv+127)/255))
}
