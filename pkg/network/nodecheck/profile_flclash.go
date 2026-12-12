package nodecheck

import (
	"crypto/md5"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"
)

func providerCachePath(source Source, key string, cfg map[string]any, providers map[string]any) (string, bool) {
	if source.Client != "FlClash" {
		path, _ := cfg["path"].(string)
		return localProviderPath(source.Path, path)
	}
	return flClashProviderCachePath(source, key, cfg, providers)
}

// FlClash confines each provider to its numeric profile's cache, ignoring the original path.
// lib/common/task.dart uses MD5(name + "@" + url), or MD5(section + "/" + name).
func flClashProviderCachePath(source Source, key string, cfg map[string]any, providers map[string]any) (string, bool) {
	root := filepath.Dir(source.Path)
	id := strings.TrimSuffix(filepath.Base(source.Path), filepath.Ext(source.Path))
	if filepath.Base(root) != "profiles" {
		return "", false
	}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return "", false
	}
	url, _ := cfg["url"].(string)
	identity := "proxy-providers/" + key
	if url != "" {
		identity = key + "@" + url
	}
	candidates := []string{identity}
	if url != "" && uniqueProviderURL(url, providers) {
		// Older FlClash versions keyed caches by URL. Shared URLs are ambiguous.
		candidates = append(candidates, url)
	}
	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	canonicalRoot, err = filepath.Abs(canonicalRoot)
	if err != nil {
		return "", false
	}
	for _, candidate := range candidates {
		digest := md5.Sum([]byte(candidate))
		rel := filepath.Join("providers", id, "proxies", hex.EncodeToString(digest[:]))
		path, ok := localProviderPath(source.Path, rel)
		if ok && path == filepath.Join(canonicalRoot, rel) {
			return path, true
		}
	}
	return "", false
}

func uniqueProviderURL(url string, providers map[string]any) bool {
	matches := 0
	for _, raw := range providers {
		cfg, ok := raw.(map[string]any)
		if ok && cfg["url"] == url {
			matches++
		}
	}
	return matches == 1
}
