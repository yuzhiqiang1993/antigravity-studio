//go:build darwin

package svgraster

import (
	"crypto/sha256"
	"image"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type darwinCGRect struct {
	_          structs.HostLayout
	X, Y, W, H float64
}

const (
	darwinCGPremultipliedLast = 1
	darwinCGByteOrder32Big    = 4 << 12
	darwinMaxDecodePixels     = 16 << 20
	darwinMaxDecodeSide       = 8192
)

var darwinImgIO struct {
	once         sync.Once
	ok           bool
	cfDataCreate func(allocator uintptr, bytes unsafe.Pointer, length int) uintptr
	cfRelease    func(cf uintptr)
	srcFromData  func(data, options uintptr) uintptr
	srcCount     func(src uintptr) uintptr
	srcCreateImg func(src, index, options uintptr) uintptr
	imgWidth     func(img uintptr) uintptr
	imgHeight    func(img uintptr) uintptr
	imgRelease   func(img uintptr)
	spaceRGB     func() uintptr
	spaceRelease func(space uintptr)
	ctxBitmap    func(data unsafe.Pointer, width, height, bpc, bpr, space uintptr, info uint32) uintptr
	ctxDrawImg   func(ctx uintptr, rect darwinCGRect, img uintptr)
	ctxRelease   func(ctx uintptr)
}

func loadDarwinImageIO() bool {
	darwinImgIO.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		ioLib, err := purego.Dlopen("/System/Library/Frameworks/ImageIO.framework/ImageIO", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&darwinImgIO.cfDataCreate, cf, "CFDataCreate")
		purego.RegisterLibFunc(&darwinImgIO.cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&darwinImgIO.srcFromData, ioLib, "CGImageSourceCreateWithData")
		purego.RegisterLibFunc(&darwinImgIO.srcCount, ioLib, "CGImageSourceGetCount")
		purego.RegisterLibFunc(&darwinImgIO.srcCreateImg, ioLib, "CGImageSourceCreateImageAtIndex")
		purego.RegisterLibFunc(&darwinImgIO.imgWidth, cg, "CGImageGetWidth")
		purego.RegisterLibFunc(&darwinImgIO.imgHeight, cg, "CGImageGetHeight")
		purego.RegisterLibFunc(&darwinImgIO.imgRelease, cg, "CGImageRelease")
		purego.RegisterLibFunc(&darwinImgIO.spaceRGB, cg, "CGColorSpaceCreateDeviceRGB")
		purego.RegisterLibFunc(&darwinImgIO.spaceRelease, cg, "CGColorSpaceRelease")
		purego.RegisterLibFunc(&darwinImgIO.ctxBitmap, cg, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&darwinImgIO.ctxDrawImg, cg, "CGContextDrawImage")
		purego.RegisterLibFunc(&darwinImgIO.ctxRelease, cg, "CGContextRelease")
		darwinImgIO.ok = true
	})
	return darwinImgIO.ok
}

// 静态封面、悬停预览和工坊共用只读像素，限制缓存总大小及条目数。
var imageIOCache = struct {
	sync.Mutex
	images map[[32]byte]*image.RGBA
	bytes  int
}{images: make(map[[32]byte]*image.RGBA)}

func decodePlatformRaster(raw []byte) image.Image {
	if len(raw) == 0 || !loadDarwinImageIO() {
		return nil
	}
	key := sha256.Sum256(raw)
	imageIOCache.Lock()
	cached := imageIOCache.images[key]
	imageIOCache.Unlock()
	if cached != nil {
		return cached
	}
	out := decodeImageIO(raw)
	if out == nil {
		return nil
	}
	const budget = 20 << 20
	if len(out.Pix) <= budget {
		imageIOCache.Lock()
		defer imageIOCache.Unlock()
		if existing := imageIOCache.images[key]; existing != nil {
			return existing
		}
		if len(imageIOCache.images) >= 256 || imageIOCache.bytes+len(out.Pix) > budget {
			clear(imageIOCache.images)
			imageIOCache.bytes = 0
		}
		imageIOCache.images[key] = out
		imageIOCache.bytes += len(out.Pix)
	}
	return out
}

// 通过 macOS 原生 ImageIO 解码 Go 标准库未内置的格式（如 AVIF）。
func decodeImageIO(raw []byte) *image.RGBA {
	cfData := darwinImgIO.cfDataCreate(0, unsafe.Pointer(&raw[0]), len(raw))
	runtime.KeepAlive(raw)
	if cfData == 0 {
		return nil
	}
	defer darwinImgIO.cfRelease(cfData)

	src := darwinImgIO.srcFromData(cfData, 0)
	if src == 0 {
		return nil
	}
	defer darwinImgIO.cfRelease(src)
	if darwinImgIO.srcCount(src) == 0 {
		return nil
	}

	cgImg := darwinImgIO.srcCreateImg(src, 0, 0)
	if cgImg == 0 {
		return nil
	}
	defer darwinImgIO.imgRelease(cgImg)

	w, h := int(darwinImgIO.imgWidth(cgImg)), int(darwinImgIO.imgHeight(cgImg))
	if w <= 0 || h <= 0 || w > darwinMaxDecodeSide || h > darwinMaxDecodeSide || int64(w)*int64(h) > darwinMaxDecodePixels {
		return nil
	}
	space := darwinImgIO.spaceRGB()
	if space == 0 {
		return nil
	}
	defer darwinImgIO.spaceRelease(space)

	out := image.NewRGBA(image.Rect(0, 0, w, h))
	ctx := darwinImgIO.ctxBitmap(
		unsafe.Pointer(&out.Pix[0]),
		uintptr(w), uintptr(h), 8, uintptr(out.Stride), space,
		darwinCGPremultipliedLast|darwinCGByteOrder32Big,
	)
	if ctx == 0 {
		return nil
	}
	defer darwinImgIO.ctxRelease(ctx)
	darwinImgIO.ctxDrawImg(ctx, darwinCGRect{W: float64(w), H: float64(h)}, cgImg)
	runtime.KeepAlive(out.Pix)
	return out
}
