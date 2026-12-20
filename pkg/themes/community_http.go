package themes

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
)

func fetchFromMirrors(
	ctx context.Context,
	transport http.RoundTripper,
	urls []string,
	maxBytes int64,
) ([]byte, int, error) {
	client := &http.Client{Transport: transport}
	var lastErr error
	for idx, target := range urls {
		data, err := fetchSingleURL(ctx, client, target, maxBytes)
		if err == nil {
			return data, idx, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("未配置有效的社区主题源地址")
	}
	return nil, -1, lastErr
}

func fetchSingleURL(ctx context.Context, client *http.Client, target string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json, application/octet-stream, */*")
	req.Header.Set("User-Agent", "Antigravity-Studio-Themes")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d (%s)", resp.StatusCode, target)
	}
	data, exceeded, err := limitio.Read(resp.Body, maxBytes)
	if err != nil {
		return nil, err
	}
	if exceeded {
		return nil, fmt.Errorf("响应体超出 %d 字节限制", maxBytes)
	}
	return data, nil
}

func buildAssetMirrorURLs(primaryBase, fallbackBase, relPath string) (string, string) {
	cleanRel, ok := validateRelativeRegistryPath(relPath)
	if !ok {
		return "", ""
	}
	primary := primaryBase + "/" + cleanRel
	fallback := ""
	if fallbackBase != "" {
		fallback = fallbackBase + "/" + cleanRel
	}
	return primary, fallback
}

func validateRelativeRegistryPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "://") {
		return "", false
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", false
	}
	return cleaned, true
}

func sanitizeBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return trimmed
}

func sanitizeExternalURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return trimmed
}

func collectCandidateURLs(primary, fallback string) []string {
	var out []string
	if u := sanitizeExternalURL(primary); u != "" {
		out = append(out, u)
	}
	if u := sanitizeExternalURL(fallback); u != "" && (len(out) == 0 || out[0] != u) {
		out = append(out, u)
	}
	return out
}

func isValidSHA256Hex(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 64 {
		return false
	}
	_, err := hex.DecodeString(trimmed)
	return err == nil
}

func normalizeThemeModeValue(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "light") {
		return "light"
	}
	return "dark"
}

func cleanTagSlice(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if trimmed := strings.TrimSpace(t); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func withDefaultTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, timeout)
}
