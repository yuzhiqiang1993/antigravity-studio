package themes

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

const (
	MaxManifestBytes       = 64 << 10 // 64 KiB
	MaxThemeJSONBytes      = 64 << 10 // 64 KiB
	MaxThemesPerPack       = 32
	MaxSVGWallpaperBytes   = 512 << 10 // 512 KiB
	MaxRasterWallpaperSize = 4 << 20   // 4 MiB
	MaxArchiveTotalBytes   = 8 << 20   // 8 MiB
	MaxArchiveFiles        = 64
	ArchiveExtension       = ".agtheme"
)

var (
	packIDPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	unsafeSVGAttrRef  = regexp.MustCompile(`(?i)//|\b(?:https?:|javascript:|vbscript:|data\s*:\s*(?:text/html|image/svg\+xml|application/xhtml\+xml)|file:)`)
	unsafeSVGStyleURL = regexp.MustCompile(`(?i)(?:url|image-set)\s*\(\s*['"]?\s*(?:https?:|//|javascript:|vbscript:|data\s*:\s*(?:text/html|image/svg\+xml|application/xhtml\+xml)|file:)`)
	unsafeSVGImageSet = regexp.MustCompile(`(?i)\bimage-set\s*\(`)
	cssBlockCommentRe = regexp.MustCompile(`/\*[\s\S]*?\*/`)
	cssHexEscapeRe    = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})\s?`)
	cssSimpleEscapeRe = regexp.MustCompile(`\\([^\r\n\f0-9a-fA-F])`)
)

func normalizeSVGStyleForScan(raw []byte) []byte {
	s := cssBlockCommentRe.ReplaceAllString(string(raw), "")
	s = cssHexEscapeRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := cssHexEscapeRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		var code rune
		for _, ch := range sub[1] {
			code <<= 4
			switch {
			case ch >= '0' && ch <= '9':
				code |= ch - '0'
			case ch >= 'a' && ch <= 'f':
				code |= ch - 'a' + 10
			case ch >= 'A' && ch <= 'F':
				code |= ch - 'A' + 10
			}
		}
		if code <= 0 || code > utf8.MaxRune {
			return ""
		}
		return string(code)
	})
	s = cssSimpleEscapeRe.ReplaceAllString(s, "$1")
	return []byte(s)
}

// Antigravity /theme 规范保留的内置预设名称（导出到 Antigravity App 时给出提示）。
var reservedAntigravityLabels = map[string]string{
	"default":          "both",
	"catppuccin":       "both",
	"everforest":       "both",
	"gruvbox material": "both",
	"default light":    "light",
	"legacy light":     "light",
	"one light":        "light",
	"solarized light":  "light",
	"default dark":     "dark",
	"legacy dark":      "dark",
	"dracula":          "dark",
	"monokai":          "dark",
	"nord":             "dark",
	"one dark pro":     "dark",
	"solarized dark":   "dark",
	"tokyo night":      "dark",
	"vesper":           "dark",
}

// IsReservedAntigravityLabel 判断主题标签是否与 Antigravity App 内置预设同名。
func IsReservedAntigravityLabel(label, mode string) bool {
	scope, ok := reservedAntigravityLabels[strings.ToLower(strings.TrimSpace(label))]
	if !ok {
		return false
	}
	return scope == "both" || scope == strings.ToLower(strings.TrimSpace(mode))
}

// SanitizePackID 将包名或目录名归一为安全的 kebab-case 目录标识。
func SanitizePackID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, ArchiveExtension)
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == '.':
			if b.Len() > 0 && !lastDash {
				b.WriteRune(r)
				lastDash = r == '-'
			}
		default:
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if b.Len() >= 64 {
			break
		}
	}
	out := strings.Trim(b.String(), "-._")
	if out == "" || !packIDPattern.MatchString(out) {
		return ""
	}
	return out
}

// NormalizeHexColor 校验并规范化十六进制颜色；allowAlpha=false 时仅接受 #rgb 或 #rrggbb。
func NormalizeHexColor(raw string, allowAlpha bool) (string, bool) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") {
		return "", false
	}
	hexPart := s[1:]
	switch len(hexPart) {
	case 3:
		if !isASCIIHex(hexPart) {
			return "", false
		}
		return "#" + strings.ToLower(string([]byte{
			hexPart[0], hexPart[0], hexPart[1], hexPart[1], hexPart[2], hexPart[2],
		})), true
	case 6:
		if !isASCIIHex(hexPart) {
			return "", false
		}
		return "#" + strings.ToLower(hexPart), true
	case 8:
		if !allowAlpha || !isASCIIHex(hexPart) {
			return "", false
		}
		return "#" + strings.ToLower(hexPart), true
	default:
		return "", false
	}
}

func isASCIIHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ResolveContainedFile 解析并校验相对路径资产位于包目录之内（拒绝 URL、绝对路径、越界与符号链接逃逸）。
func ResolveContainedFile(packDir, relPath string) (string, error) {
	trimmed := strings.TrimSpace(relPath)
	if trimmed == "" {
		return "", errors.New("资产路径为空")
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "://") || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("资产路径必须为包内相对路径: %s", trimmed)
	}
	if filepath.IsAbs(trimmed) {
		return "", fmt.Errorf("禁止使用绝对路径: %s", trimmed)
	}
	cleanRel := filepath.Clean(filepath.FromSlash(trimmed))
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("资产路径越界: %s", trimmed)
	}

	rootReal, err := filepath.EvalSymlinks(packDir)
	if err != nil {
		return "", fmt.Errorf("解析主题目录失败: %w", err)
	}
	candidate := filepath.Join(rootReal, cleanRel)
	targetReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("读取资产文件失败: %w", err)
	}
	relToRoot, err := filepath.Rel(rootReal, targetReal)
	if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
		return "", fmt.Errorf("资产符号链接指向包目录外部: %s", trimmed)
	}
	info, err := os.Stat(targetReal)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("资产不是常规文件: %s", trimmed)
	}
	return targetReal, nil
}

// ValidateWallpaperFile 校验壁纸格式、大小上限与内容安全，返回 MIME 类型与原始字节。
func ValidateWallpaperFile(packDir, relPath string) (string, []byte, error) {
	absPath, err := ResolveContainedFile(packDir, relPath)
	if err != nil {
		return "", nil, err
	}
	ext := strings.ToLower(filepath.Ext(absPath))
	maxBytes, _, err := wallpaperFormatLimit(ext)
	if err != nil {
		return "", nil, err
	}
	data, exceeded, err := limitio.ReadFile(absPath, maxBytes)
	if err != nil {
		return "", nil, err
	}
	if exceeded {
		return "", nil, fmt.Errorf("壁纸超出体积限制（> %d 字节）", maxBytes)
	}
	if len(data) == 0 {
		return "", nil, errors.New("壁纸文件为空")
	}
	mimeType, err := ValidateWallpaperBytes(ext, data)
	if err != nil {
		return "", nil, err
	}
	return mimeType, data, nil
}

// ValidateWallpaperBytes 校验壁纸原始字节的格式、体积上限与内容安全，返回对应 MIME 类型。
func ValidateWallpaperBytes(ext string, data []byte) (string, error) {
	normExt := strings.ToLower(strings.TrimSpace(ext))
	maxBytes, expectedMime, err := wallpaperFormatLimit(normExt)
	if err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("壁纸文件为空")
	}
	if int64(len(data)) > maxBytes {
		return "", fmt.Errorf("壁纸超出体积限制（%d > %d 字节）", len(data), maxBytes)
	}
	if normExt == ".svg" {
		if err := ValidateSVGBytes(data); err != nil {
			return "", err
		}
		return expectedMime, nil
	}
	if err := validateRasterMagic(normExt, data); err != nil {
		return "", err
	}
	return expectedMime, nil
}

func wallpaperFormatLimit(ext string) (int64, string, error) {
	switch ext {
	case ".svg":
		return MaxSVGWallpaperBytes, "image/svg+xml", nil
	case ".webp":
		return MaxRasterWallpaperSize, "image/webp", nil
	case ".png":
		return MaxRasterWallpaperSize, "image/png", nil
	case ".jpg", ".jpeg":
		return MaxRasterWallpaperSize, "image/jpeg", nil
	default:
		return 0, "", fmt.Errorf("不支持的壁纸格式 %q（仅支持 svg/webp/png/jpg/jpeg）", ext)
	}
}

// ValidateSVGBytes 执行严格的 SVG 安全静态检查（对齐 /theme 规范并额外拦截脚本/外链/事件属性）。
func ValidateSVGBytes(data []byte) error {
	if len(data) == 0 || len(data) > MaxSVGWallpaperBytes {
		return fmt.Errorf("SVG 大小非法（允许 1..%d 字节）", MaxSVGWallpaperBytes)
	}
	if !utf8.Valid(data) {
		return errors.New("SVG 必须是合法的 UTF-8 编码")
	}
	lower := bytes.ToLower(data)
	if bytes.Contains(lower, []byte("<!doctype")) || bytes.Contains(lower, []byte("<!entity")) {
		return errors.New("SVG 禁止包含 DOCTYPE 或 XML 实体声明")
	}

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	seenRoot := false
	inStyle := false

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("SVG XML 结构无效: %w", err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return errors.New("SVG 禁止包含 XML 指令声明")
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !seenRoot {
				seenRoot = true
				if name != "svg" || t.Name.Space != "http://www.w3.org/2000/svg" {
					return errors.New("SVG 根元素必须为 <svg xmlns=\"http://www.w3.org/2000/svg\">")
				}
			}
			if name == "script" || name == "foreignobject" || name == "iframe" || name == "object" || name == "embed" {
				return fmt.Errorf("SVG 禁止包含危险元素 <%s>", name)
			}
			if name == "style" {
				inStyle = true
			}
			for _, attr := range t.Attr {
				attrName := strings.ToLower(attr.Name.Local)
				if attrName == "xmlns" || strings.EqualFold(attr.Name.Space, "xmlns") {
					continue
				}
				if strings.HasPrefix(attrName, "on") {
					return fmt.Errorf("SVG 禁止包含内联事件属性 %q", attr.Name.Local)
				}
				if name == "image" && attrName == "href" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(attr.Value)), "data:") {
					if !validEmbeddedBitmap(strings.TrimSpace(attr.Value)) {
						return errors.New("SVG 内嵌图片格式或内容无效")
					}
					continue
				}
				if unsafeSVGAttrRef.MatchString(attr.Value) {
					return fmt.Errorf("SVG 属性 %q 包含外部或脚本引用", attr.Name.Local)
				}
			}
		case xml.EndElement:
			if strings.ToLower(t.Name.Local) == "style" {
				inStyle = false
			}
		case xml.CharData:
			if inStyle {
				normStyle := normalizeSVGStyleForScan(t)
				if unsafeSVGStyleURL.Match(normStyle) || unsafeSVGImageSet.Match(normStyle) || bytes.Contains(bytes.ToLower(normStyle), []byte("@import")) {
					return errors.New("SVG <style> 禁止包含外链、image-set 或 @import")
				}
			}
		}
	}
	if !seenRoot {
		return errors.New("SVG 缺少根元素")
	}
	return nil
}

// Base64 中的连续斜杠不是外链。只对已核对类型和文件头的内嵌位图跳过 URL 扫描。
func validEmbeddedBitmap(value string) bool {
	header, payload, ok := strings.Cut(value, ",")
	if !ok {
		return false
	}
	payload, err := url.PathUnescape(payload)
	if err != nil {
		return false
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(payload, "="))
	if err != nil {
		return false
	}
	switch strings.ToLower(header) {
	case "data:image/png;base64":
		return validateRasterMagic(".png", data) == nil
	case "data:image/jpeg;base64", "data:image/jpg;base64":
		return validateRasterMagic(".jpg", data) == nil
	case "data:image/webp;base64":
		return validateRasterMagic(".webp", data) == nil
	case "data:image/avif;base64":
		return len(data) >= 12 && string(data[4:12]) == "ftypavif"
	case "data:image/gif;base64":
		return len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a")
	}
	return false
}

func validateRasterMagic(ext string, data []byte) error {
	switch ext {
	case ".png":
		if len(data) < 8 || !bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}) {
			return errors.New("PNG 文件头校验失败")
		}
	case ".jpg", ".jpeg":
		if len(data) < 3 || data[0] != 0xFF || data[1] != 0xD8 || data[2] != 0xFF {
			return errors.New("JPEG 文件头校验失败")
		}
	case ".webp":
		if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			return errors.New("WebP 文件头校验失败")
		}
	}
	return nil
}
