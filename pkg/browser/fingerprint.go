package browser

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// AccountFingerprintProfile 描述单个托管浏览器环境的确定性硬件与渲染指纹画像。
// 派生算法与 account-dock 的 fingerprint_shield 保持 1:1 跨语言对齐，确保同邮箱在不同客户端拉起时零漂移。
type AccountFingerprintProfile struct {
	FingerprintID       string
	SeedHi              uint32
	SeedLo              uint32
	HardwareConcurrency uint8
	DeviceMemory        uint8
	WebGLVendor         string
	WebGLRenderer       string
	WebGLShortName      string
	WindowWidth         int
	WindowHeight        int
	WindowX             int
	WindowY             int
	CanvasStride        uint8
	CanvasDelta         int8
	AudioBiasPPM        int16
}

type fpHardwareSpec struct {
	cores  uint8
	memory uint8
}

type fpGPUProfile struct {
	vendor    string
	renderer  string
	shortName string
}

var fpHardwareSpecs = []fpHardwareSpec{
	{8, 8},
	{8, 16},
	{10, 16},
	{12, 16},
	{12, 32},
	{14, 32},
	{16, 32},
}

var fpMacOSGPUProfiles = []fpGPUProfile{
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M1, Unspecified Version)", "Apple M1"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M1 Pro, Unspecified Version)", "Apple M1 Pro"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M2, Unspecified Version)", "Apple M2"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M2 Pro, Unspecified Version)", "Apple M2 Pro"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M3, Unspecified Version)", "Apple M3"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M3 Pro, Unspecified Version)", "Apple M3 Pro"},
	{"Google Inc. (Apple)", "ANGLE (Apple, ANGLE Metal Renderer: Apple M4, Unspecified Version)", "Apple M4"},
}

var fpDesktopGPUProfiles = []fpGPUProfile{
	{"Google Inc. (NVIDIA)", "ANGLE (NVIDIA, NVIDIA GeForce RTX 3060 Direct3D11 vs_5_0 ps_5_0, D3D11)", "RTX 3060"},
	{"Google Inc. (NVIDIA)", "ANGLE (NVIDIA, NVIDIA GeForce RTX 3070 Direct3D11 vs_5_0 ps_5_0, D3D11)", "RTX 3070"},
	{"Google Inc. (NVIDIA)", "ANGLE (NVIDIA, NVIDIA GeForce RTX 4060 Direct3D11 vs_5_0 ps_5_0, D3D11)", "RTX 4060"},
	{"Google Inc. (NVIDIA)", "ANGLE (NVIDIA, NVIDIA GeForce RTX 4070 Direct3D11 vs_5_0 ps_5_0, D3D11)", "RTX 4070"},
	{"Google Inc. (Intel)", "ANGLE (Intel, Intel(R) Iris(R) Xe Graphics Direct3D11 vs_5_0 ps_5_0, D3D11)", "Intel Iris Xe"},
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func hashFingerprintSeed(seed string) (uint64, uint64) {
	normalized := strings.ToLower(strings.TrimSpace(seed))
	var h1 uint64 = 0xcbf29ce484222325
	for i := 0; i < len(normalized); i++ {
		h1 ^= uint64(normalized[i])
		h1 *= 0x100000001b3
	}
	s1 := splitMix64(h1)
	s2 := splitMix64(s1 ^ 0x4cf5ad432745937f)
	return s1, s2
}

// DeriveAccountFingerprint 根据确定性种子（通常为小写邮箱）派生恒定硬件与渲染指纹配置。
func DeriveAccountFingerprint(seed string) AccountFingerprintProfile {
	return deriveAccountFingerprintForOS(seed, runtime.GOOS)
}

// ResolveFingerprintGPU 将简短预设名（如 "Apple M4"、"RTX 4070"）解析为规范 WebGL vendor/renderer；
// 若传入完整自定义字符串则原样保留。
func ResolveFingerprintGPU(vendor, renderer string) (string, string) {
	v := strings.TrimSpace(vendor)
	r := strings.TrimSpace(renderer)
	if r == "" {
		return v, ""
	}
	for _, g := range append(append([]fpGPUProfile(nil), fpMacOSGPUProfiles...), fpDesktopGPUProfiles...) {
		if strings.EqualFold(r, g.shortName) || strings.EqualFold(r, g.renderer) {
			if v == "" {
				v = g.vendor
			}
			return v, g.renderer
		}
	}
	return v, r
}

// ApplyFingerprintOverride 在确定性派生画像之上叠加用户显式指定的模拟硬件参数（零值保持派生值不变）。
func ApplyFingerprintOverride(base AccountFingerprintProfile, ov *model.BrowserFingerprintOverride) AccountFingerprintProfile {
	if ov == nil {
		return base
	}
	out := base
	if ov.HardwareConcurrency >= 2 && ov.HardwareConcurrency <= 64 {
		out.HardwareConcurrency = uint8(ov.HardwareConcurrency)
	}
	if ov.DeviceMemory >= 2 && ov.DeviceMemory <= 128 {
		out.DeviceMemory = uint8(ov.DeviceMemory)
	}
	vendor, renderer := ResolveFingerprintGPU(ov.WebGLVendor, ov.WebGLRenderer)
	if vendor != "" {
		out.WebGLVendor = vendor
	}
	if renderer != "" {
		out.WebGLRenderer = renderer
		out.WebGLShortName = inferGPUShortName(renderer)
	}
	if ov.WindowWidth >= 640 && ov.WindowWidth <= 3840 {
		out.WindowWidth = ov.WindowWidth
	}
	if ov.WindowHeight >= 480 && ov.WindowHeight <= 2160 {
		out.WindowHeight = ov.WindowHeight
	}
	return out
}

// ToFingerprintView 将生效的指纹画像转换为面向前端与 AI 控制面的结构化视图。
func ToFingerprintView(fp AccountFingerprintProfile, customized bool) *model.BrowserFingerprintView {
	return &model.BrowserFingerprintView{
		FingerprintID:       fp.FingerprintID,
		HardwareConcurrency: int(fp.HardwareConcurrency),
		DeviceMemory:        int(fp.DeviceMemory),
		WebGLVendor:         fp.WebGLVendor,
		WebGLRenderer:       fp.WebGLRenderer,
		WebGLShortName:      fp.WebGLShortName,
		WindowWidth:         fp.WindowWidth,
		WindowHeight:        fp.WindowHeight,
		IsCustomized:        customized,
	}
}

func inferGPUShortName(renderer string) string {
	for _, g := range fpMacOSGPUProfiles {
		if strings.EqualFold(g.renderer, renderer) || strings.Contains(renderer, g.shortName) {
			return g.shortName
		}
	}
	for _, g := range fpDesktopGPUProfiles {
		if strings.EqualFold(g.renderer, renderer) || strings.Contains(renderer, g.shortName) {
			return g.shortName
		}
	}
	trimmed := strings.TrimSpace(renderer)
	if len(trimmed) > 28 {
		return trimmed[:28]
	}
	return trimmed
}

func deriveAccountFingerprintForOS(seed string, goos string) AccountFingerprintProfile {
	s1, s2 := hashFingerprintSeed(seed)
	seedHi := uint32(s1 >> 32)
	seedLo := uint32(s1 & 0xffffffff)

	hw := fpHardwareSpecs[s1%uint64(len(fpHardwareSpecs))]
	gpus := fpDesktopGPUProfiles
	if goos == "darwin" {
		gpus = fpMacOSGPUProfiles
	}
	gpu := gpus[s2%uint64(len(gpus))]

	delta := int8(1)
	if (s2 & 1) != 0 {
		delta = -1
	}

	return AccountFingerprintProfile{
		FingerprintID:       fmt.Sprintf("%08X", seedHi^seedLo),
		SeedHi:              seedHi,
		SeedLo:              seedLo,
		HardwareConcurrency: hw.cores,
		DeviceMemory:        hw.memory,
		WebGLVendor:         gpu.vendor,
		WebGLRenderer:       gpu.renderer,
		WebGLShortName:      gpu.shortName,
		WindowWidth:         1240 + int((s1>>8)%14)*16,
		WindowHeight:        780 + int((s1>>16)%10)*16,
		WindowX:             36 + int((s2>>8)%10)*14,
		WindowY:             32 + int((s2>>16)%7)*12,
		CanvasStride:        uint8(13 + (s1>>24)%23),
		CanvasDelta:         delta,
		AudioBiasPPM:        int16(1 + (s2>>24)%17),
	}
}

// ResolveFingerprintSeed 按「显式种子 > 绑定邮箱 > 目录名邮箱 > Local State 邮箱 > Profile ID」顺序解析稳定指纹种子。
func ResolveFingerprintSeed(explicitSeed, boundEmail, profileDir, detectedEmail, fallbackID string) string {
	if s := strings.TrimSpace(explicitSeed); s != "" {
		return strings.ToLower(s)
	}
	if e := NormalizeManagedEmailDir(boundEmail); e != "" {
		return e
	}
	if dir := strings.TrimSpace(profileDir); dir != "" {
		if e := NormalizeManagedEmailDir(filepath.Base(dir)); e != "" {
			return e
		}
	}
	if e := NormalizeManagedEmailDir(detectedEmail); e != "" {
		return e
	}
	return strings.ToLower(strings.TrimSpace(fallbackID))
}

// FormatFingerprintSummary 生成紧凑指纹摘要，便于在 UI 中直接对照核验。
func FormatFingerprintSummary(fp AccountFingerprintProfile) string {
	shortID := fp.FingerprintID
	if len(shortID) > 6 {
		shortID = shortID[:6]
	}
	return fmt.Sprintf("FP #%s · %s · %dC/%dG", shortID, fp.WebGLShortName, fp.HardwareConcurrency, fp.DeviceMemory)
}
