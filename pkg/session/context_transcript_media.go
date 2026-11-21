package session

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	// 附件媒体基础 Token 占位估算（按 Gemini 标准分片基线）
	attachmentTokensImage    int64 = 258
	attachmentTokensAudio    int64 = 512
	attachmentTokensVideo    int64 = 1024
	attachmentTokensDocument int64 = 512
	imageTileEdgePx                = 768
	imageSmallThresholdPx          = 384
	maxImageTilesPerFile           = 64
	maxImageHeaderReadBytes        = 64 * 1024
)

type attachmentTotals struct {
	count  int
	tokens int64
}

func (a *attachmentTotals) addByMime(mime string) {
	a.count++
	lower := strings.ToLower(strings.TrimSpace(mime))
	switch {
	case strings.HasPrefix(lower, "video/"):
		a.tokens += attachmentTokensVideo
	case strings.HasPrefix(lower, "audio/"):
		a.tokens += attachmentTokensAudio
	case strings.Contains(lower, "pdf"):
		a.tokens += attachmentTokensDocument
	default:
		a.tokens += attachmentTokensImage
	}
}

func (a *attachmentTotals) addMedia(mime, uriOrURL, inlineB64 string) {
	lower := strings.ToLower(strings.TrimSpace(mime))
	if strings.HasPrefix(lower, "video/") || strings.HasPrefix(lower, "audio/") || strings.Contains(lower, "pdf") {
		a.addByMime(mime)
		return
	}
	a.count++
	if w, h, ok := probeImageDimensionsFromRef(uriOrURL, inlineB64); ok {
		a.tokens += calcImageTileTokens(w, h)
		return
	}
	a.tokens += attachmentTokensImage
}

func (a *attachmentTotals) addDataURI(text string) {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(trimmed, "data:audio/"):
		a.addByMime("audio/mpeg")
	case strings.HasPrefix(trimmed, "data:video/"):
		a.addByMime("video/mp4")
	default:
		a.addMedia("image/png", text, "")
	}
}

func calcImageTileTokens(w, h int) int64 {
	if w <= 0 || h <= 0 || (w <= imageSmallThresholdPx && h <= imageSmallThresholdPx) {
		return attachmentTokensImage
	}
	tilesX := (w + imageTileEdgePx - 1) / imageTileEdgePx
	tilesY := (h + imageTileEdgePx - 1) / imageTileEdgePx
	tiles := min(max(tilesX*tilesY, 1), maxImageTilesPerFile)
	return int64(tiles) * attachmentTokensImage
}

func probeImageDimensionsFromRef(uriOrURL, inlineB64 string) (int, int, bool) {
	b64 := strings.TrimSpace(inlineB64)
	ref := strings.TrimSpace(uriOrURL)
	if b64 == "" && strings.HasPrefix(strings.ToLower(ref), "data:image/") {
		if idx := strings.Index(ref, ","); idx > 0 && strings.Contains(strings.ToLower(ref[:idx]), ";base64") {
			b64 = strings.TrimSpace(ref[idx+1:])
		}
	}
	if b64 != "" {
		if head := decodeBase64Prefix(b64, maxImageHeaderReadBytes); len(head) > 0 {
			return probeImageDimensions(head)
		}
		return 0, 0, false
	}
	if ref == "" || strings.HasPrefix(strings.ToLower(ref), "http://") || strings.HasPrefix(strings.ToLower(ref), "https://") {
		return 0, 0, false
	}
	localPath := resolveLocalMediaPath(ref)
	if localPath == "" {
		return 0, 0, false
	}
	fi, err := os.Stat(localPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 {
		return 0, 0, false
	}
	f, err := os.Open(localPath)
	if err != nil {
		return 0, 0, false
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, maxImageHeaderReadBytes))
	if err != nil || len(head) == 0 {
		return 0, 0, false
	}
	return probeImageDimensions(head)
}

func decodeBase64Prefix(encoded string, maxDecodedBytes int) []byte {
	clean := strings.TrimSpace(encoded)
	if clean == "" || maxDecodedBytes <= 0 {
		return nil
	}
	maxChars := ((maxDecodedBytes + 2) / 3) * 4
	if len(clean) > maxChars {
		clean = clean[:maxChars]
	}
	clean = strings.TrimRight(clean, "=")
	if clean == "" {
		return nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(clean); err == nil {
		return decoded
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(clean); err == nil {
		return decoded
	}
	return nil
}

func resolveLocalMediaPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "file://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		p := u.Path
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}
		// Windows file:///C:/... 形式去掉前导斜杠
		if len(p) >= 3 && p[0] == '/' && ((p[1] >= 'A' && p[1] <= 'Z') || (p[1] >= 'a' && p[1] <= 'z')) && p[2] == ':' {
			p = p[1:]
		}
		trimmed = filepath.FromSlash(p)
	}
	if !filepath.IsAbs(trimmed) {
		return ""
	}
	return filepath.Clean(trimmed)
}

func probeImageDimensions(head []byte) (int, int, bool) {
	if len(head) < 8 {
		return 0, 0, false
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(head)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height, true
	}
	return parseWebPDimensions(head)
}

func parseWebPDimensions(data []byte) (int, int, bool) {
	if len(data) < 30 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(data[12:16]) {
	case "VP8 ":
		if data[23] == 0x9d && data[24] == 0x01 && data[25] == 0x2a {
			w := int(binary.LittleEndian.Uint16(data[26:28]) & 0x3fff)
			h := int(binary.LittleEndian.Uint16(data[28:30]) & 0x3fff)
			if w > 0 && h > 0 {
				return w, h, true
			}
		}
	case "VP8L":
		if data[20] == 0x2f {
			bits := binary.LittleEndian.Uint32(data[21:25])
			w := int(bits&0x3fff) + 1
			h := int((bits>>14)&0x3fff) + 1
			if w > 0 && h > 0 {
				return w, h, true
			}
		}
	case "VP8X":
		w := (int(data[24]) | int(data[25])<<8 | int(data[26])<<16) + 1
		h := (int(data[27]) | int(data[28])<<8 | int(data[29])<<16) + 1
		if w > 0 && h > 0 {
			return w, h, true
		}
	}
	return 0, 0, false
}
