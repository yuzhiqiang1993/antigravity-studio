package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	var (
		goBin      = flag.String("go", "go", "path to real go binary")
		repoRoot   = flag.String("repo", ".", "path to repository root")
		modulePath = flag.String("module", "github.com/yuzhiqiang1993/antigravity-studio-core-go", "Go module path")
		inOverlay  = flag.String("in-overlay", "", "optional existing Go -overlay JSON path")
		outOverlay = flag.String("out-overlay", "", "output merged Go -overlay JSON path")
		hudOverlay = flag.String("hud", "", "optional obfuscated composer_hud.js path")
		workDir    = flag.String("work-dir", "", "temporary directory for generated encrypted/rewritten sources")
		buildTags  = flag.String("tags", "", "comma-separated Go build tags for target build")
	)
	flag.Parse()

	if *outOverlay == "" || *workDir == "" {
		fmt.Fprintln(os.Stderr, "releaseobf: -out-overlay and -work-dir are required")
		os.Exit(2)
	}

	absRepo, err := filepath.Abs(*repoRoot)
	if err != nil {
		fatalf("resolve repo root: %v", err)
	}
	absWork, err := filepath.Abs(*workDir)
	if err != nil {
		fatalf("resolve work dir: %v", err)
	}
	if err := os.RemoveAll(absWork); err != nil {
		fatalf("clean work dir: %v", err)
	}
	if err := os.MkdirAll(absWork, 0o755); err != nil {
		fatalf("mkdir work dir: %v", err)
	}

	replace := make(map[string]string)
	if *inOverlay != "" {
		raw, err := os.ReadFile(*inOverlay)
		if err != nil {
			fatalf("read input overlay %s: %v", *inOverlay, err)
		}
		var parsed struct {
			Replace map[string]string `json:"Replace"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			fatalf("parse input overlay %s: %v", *inOverlay, err)
		}
		for k, v := range parsed.Replace {
			replace[filepath.Clean(k)] = v
		}
	}

	packedAssets, err := PackFrontendOverlay(replace, absRepo, filepath.Join(absWork, "vfs"))
	if err != nil {
		fatalf("pack encrypted frontend overlay: %v", err)
	}

	// 若未启用 AST 重写（例如仅单元测试 shim 路径），也确保 HUD overlay 兜底映射存在
	absHud := ""
	if *hudOverlay != "" {
		absHud, err = filepath.Abs(*hudOverlay)
		if err != nil {
			fatalf("resolve hud overlay: %v", err)
		}
	}

	mangledMethods, rewrittenFiles, err := ObfuscateGoPackages(
		*goBin,
		absRepo,
		*modulePath,
		*buildTags,
		absHud,
		absWork,
		replace,
	)
	if err != nil {
		fatalf("obfuscate Go AST packages: %v", err)
	}

	// 移除 composer_hud.js 在 Replace 中可能残留的明文映射（已由 AST 编译期加密内联进 cdp_client.go）
	delete(replace, filepath.Join(absRepo, "pkg", "host", "composer_hud.js"))

	if err := writeOverlayJSON(*outOverlay, replace); err != nil {
		fatalf("write output overlay: %v", err)
	}
	fmt.Fprintf(os.Stderr, "[releaseobf] OK: %d frontend assets encrypted, %d internal exported methods mangled across %d Go files\n",
		packedAssets, mangledMethods, rewrittenFiles)
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[releaseobf] FAILED: "+format+"\n", args...)
	os.Exit(1)
}
