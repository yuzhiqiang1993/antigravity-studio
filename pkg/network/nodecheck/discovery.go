package nodecheck

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type sourceRoot struct {
	path, client, index string
}

// Discover reads known local directories only. It never starts a client or core.
func Discover(ctx context.Context, readLabels func(context.Context, string) map[string]string) ([]Source, []string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil
	}
	return discoverAt(ctx, home, runtime.GOOS, os.Getenv, readLabels)
}

func discoverAt(ctx context.Context, home, platform string, env func(string) string, readLabels func(context.Context, string) map[string]string) ([]Source, []string) {
	roots := discoveryRoots(home, platform, env)
	kernelPaths, portable := kernelCandidates(home, platform, env)
	roots = append(roots, portable...)
	var sources []Source
	seen := make(map[string]bool)
	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		labels, excluded := profileIndex(root)
		if root.client == "FlClash" && readLabels != nil {
			if db := insideFile(root.path, "database.sqlite"); db != "" {
				for id, label := range readLabels(ctx, db) {
					if filepath.Base(id) == id && !strings.ContainsAny(id, `/\\`) {
						labels[id+".yaml"] = SafeLabel(label)
					}
				}
			}
		}
		for _, file := range profileFiles(root.path, root.client) {
			path := insideFile(root.path, file)
			if path == "" || seen[path] || excluded[filepath.Base(file)] {
				continue
			}
			seen[path] = true
			source := ManualSource(path)
			source.Client = root.client
			if label := labels[filepath.Base(file)]; label != "" {
				source.Label = label
			}
			sources = append(sources, source)
		}
	}
	var kernels []string
	for _, path := range kernelPaths {
		if ctx.Err() != nil {
			break
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil && !seen[resolved] && ValidKernel(resolved) {
			seen[resolved] = true
			kernels = append(kernels, resolved)
		}
	}
	return sources, kernels
}

// ManualSource returns only a safe display label. Path remains backend-only.
func ManualSource(path string) Source {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Source{}
	}
	label := SafeLabel(strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs)))
	if label == "" {
		label = "Local configuration"
	}
	return Source{Path: abs, Label: label, Client: "Clash"}
}

// ValidKernel checks a selected file without executing it. Runtime capability is checked separately.
func ValidKernel(path string) bool {
	if !filepath.IsAbs(path) || strings.Contains(strings.ToLower(filepath.Base(path)), "flclashcore") {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(path), ".exe")
	}
	return info.Mode().Perm()&0111 != 0
}

func discoveryRoots(home, platform string, env func(string) string) []sourceRoot {
	data, config := env("XDG_DATA_HOME"), env("XDG_CONFIG_HOME")
	if data == "" || !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	if config == "" || !filepath.IsAbs(config) {
		config = filepath.Join(home, ".config")
	}
	flclash := filepath.Join(data, "com.follow.clash")
	if platform == "darwin" {
		data = filepath.Join(home, "Library", "Application Support")
		config = data
		flclash = filepath.Join(data, "com.follow.clash")
	} else if platform == "windows" {
		data = env("APPDATA")
		if data == "" {
			data = filepath.Join(home, "AppData", "Roaming")
		}
		config = data
		flclash = filepath.Join(data, "com.follow", "clash")
	}
	roots := []sourceRoot{
		{flclash, "FlClash", ""},
		{filepath.Join(data, "io.github.clash-verge-rev.clash-verge-rev"), "Clash Verge Rev", "profiles.yaml"},
		{filepath.Join(config, "mihomo-party"), "Clash Party", "profile.yaml"},
		{filepath.Join(config, "clash-party"), "Clash Party", "profile.yaml"},
		{filepath.Join(home, ".config", "mihomo"), "Mihomo", ""},
		{filepath.Join(home, ".config", "clash"), "Clash", ""},
	}
	if platform == "linux" {
		roots = append(roots, sourceRoot{filepath.Join(data, "FlClash"), "FlClash", ""})
	}
	return roots
}

func profileFiles(root, client string) []string {
	var result []string
	dir, err := os.Open(filepath.Join(root, "profiles"))
	if err == nil {
		defer dir.Close()
		entries, _ := dir.ReadDir(500)
		for _, entry := range entries {
			if !entry.IsDir() && isYAML(entry.Name()) {
				result = append(result, filepath.Join("profiles", entry.Name()))
			}
		}
	}
	if client == "Mihomo" || client == "Clash" {
		result = append(result, "config.yaml", "config.yml")
	}
	slices.Sort(result)
	return result
}

func isYAML(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".yaml" || ext == ".yml"
}

// insideFile excludes symbolic links escaping the known application directory.
func insideFile(root, file string) string {
	absRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	path, err := filepath.EvalSymlinks(filepath.Join(absRoot, file))
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(absRoot, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}
