// Command docshots 离屏渲染 Antigravity Studio 原生界面，批量导出文档与首页使用的高清截图。
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type options struct {
	outDir     string
	lang       string
	scale      float32
	width      float32
	height     float32
	only       map[string]bool
	themesRepo string
}

func main() {
	var (
		outDir     = flag.String("out", "img/zh", "output directory for screenshots")
		lang       = flag.String("lang", "zh-CN", "Studio UI language")
		scale      = flag.Float64("scale", 2, "pixel scale factor (1 or 2)")
		width      = flag.Float64("width", 1400, "logical window width in DIP")
		height     = flag.Float64("height", 880, "logical window height in DIP")
		onlyFlag   = flag.String("only", "", "comma-separated shot names to render (empty = all)")
		themesRepo = flag.String("themes-repo", "", "optional local antigravity-themes repo directory for offline community gallery")
	)
	flag.Parse()

	opts := options{
		outDir:     *outDir,
		lang:       *lang,
		scale:      float32(*scale),
		width:      float32(*width),
		height:     float32(*height),
		themesRepo: resolveThemesRepo(*themesRepo),
	}
	if strings.TrimSpace(*onlyFlag) != "" {
		opts.only = make(map[string]bool)
		for item := range strings.SplitSeq(*onlyFlag, ",") {
			if name := strings.TrimSpace(item); name != "" {
				opts.only[name] = true
			}
		}
	}

	if err := run(opts); err != nil {
		fmt.Fprintf(os.Stderr, "docshots failed: %v\n", err)
		os.Exit(1)
	}
}

func resolveThemesRepo(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	candidates := []string{
		filepath.Join("..", "antigravity-themes"),
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "registry.json")); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(dir); err == nil {
				return abs
			}
		}
	}
	return ""
}

func run(opts options) error {
	if err := os.MkdirAll(opts.outDir, 0755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(opts.outDir, "guide"), 0755); err != nil {
		return fmt.Errorf("create guide output dir: %w", err)
	}

	env, err := buildDemoEnv(opts)
	if err != nil {
		return fmt.Errorf("build demo env: %w", err)
	}
	defer env.Close()

	results, err := captureAll(env, opts)
	if err != nil {
		return err
	}
	fmt.Printf("docshots: rendered %d screenshots into %s\n", len(results), opts.outDir)
	for _, r := range results {
		fmt.Printf("  %-34s %dx%d  (%d KB)\n", r.name, r.width, r.height, r.bytes/1024)
	}
	return nil
}
