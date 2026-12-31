package control

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// parseInterspersedFlags 支持位置参数与 --flag 任意混排（兼容外部 AI 常见的 `<arg> --mode dark --confirm` 写法）。
func parseInterspersedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var positionals []string
	rest := args
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}
		rem := fs.Args()
		if len(rem) == 0 {
			break
		}
		if rem[0] == "--" {
			positionals = append(positionals, rem[1:]...)
			break
		}
		positionals = append(positionals, rem[0])
		rest = rem[1:]
	}
	return positionals, nil
}

func (c *cliContext) cmdTheme(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl theme <list|editable|community|install-community|activate|apply|save|validate|install|pack|export-app|uninstall> [参数]")
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "list":
		return c.callAndEmit(http.MethodGet, wire.PathThemes, nil)
	case "editable":
		return c.cmdThemeEditable(rest)
	case "community":
		return c.cmdThemeCommunity(rest)
	case "install-community":
		return c.cmdThemeCommunityInstall(rest)
	case "activate":
		return c.cmdThemeActivate(rest)
	case "save":
		return c.cmdThemeSave(rest)
	case "validate":
		return c.cmdThemeValidate(rest)
	case "install":
		return c.cmdThemeInstall(rest)
	case "pack":
		return c.cmdThemePack(rest)
	case "apply":
		return c.cmdThemeApply(rest)
	case "export-app":
		return c.cmdThemeExportApp(rest)
	case "uninstall", "remove":
		return c.cmdThemeUninstall(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 theme 子命令 %q", sub))
	}
}

func (c *cliContext) cmdThemeCommunity(args []string) int {
	fs := newQuietFlagSet("theme community")
	fresh := fs.Bool("fresh", false, "跳过本地缓存，强制从社区仓库拉取最新主题清单")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	endpoint := wire.PathThemesCommunity
	if *fresh {
		endpoint += "?force=1"
	}
	return c.callAndEmit(http.MethodGet, endpoint, nil)
}

func (c *cliContext) cmdThemeCommunityInstall(args []string) int {
	fs := newQuietFlagSet("theme install-community")
	activate := fs.Bool("activate", false, "安装完成后立即设为 Antigravity 宿主当前主题")
	mode := fs.String("mode", "", "双模式主题激活偏好: light | dark")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme install-community [--activate] [--mode light|dark] <theme_id_or_uid>")
	}
	return postAndEmit(c, wire.PathThemesCommunityInstall, wire.ThemeCommunityInstallRequest{
		ThemeID:  strings.TrimSpace(pos[0]),
		Activate: *activate,
		Mode:     strings.TrimSpace(*mode),
	})
}

func (c *cliContext) cmdThemeActivate(args []string) int {
	fs := newQuietFlagSet("theme activate")
	source := fs.String("source", "", "主题来源: antigravity_plugin | pack（留空自动识别）")
	mode := fs.String("mode", "", "双模式主题激活偏好: light | dark")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme activate [--source antigravity_plugin|pack] [--mode light|dark] <pack_id>")
	}
	return postAndEmit(c, wire.PathThemesActivate, wire.ThemeActivateHostRequest{
		Source: strings.TrimSpace(*source),
		PackID: strings.TrimSpace(pos[0]),
		Mode:   strings.TrimSpace(*mode),
	})
}

func (c *cliContext) cmdThemeSave(args []string) int {
	fs := newQuietFlagSet("theme save")
	filePath := fs.String("file", "", "包含 SaveThemePackDraftRequest 的 JSON 文件路径")
	fromStdin := fs.Bool("stdin", false, "从标准输入读取主题草稿 JSON")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	var (
		raw []byte
		err error
	)
	switch {
	case strings.TrimSpace(*filePath) != "":
		raw, err = os.ReadFile(strings.TrimSpace(*filePath))
	case *fromStdin:
		raw, err = io.ReadAll(io.LimitReader(c.stdin, wire.MaxBodyBytes+1))
		if err == nil && len(raw) > wire.MaxBodyBytes {
			return c.emitArgError("主题草稿 JSON 超出 2 MiB 大小限制")
		}
	default:
		return c.emitArgError("用法: studioctl theme save --file <draft.json> 或 --stdin")
	}
	if err != nil {
		return c.emitArgError("读取主题草稿失败: " + err.Error())
	}
	var req model.SaveThemePackDraftRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return c.emitArgError("解析主题草稿 JSON 失败: " + err.Error())
	}
	return postAndEmit(c, wire.PathThemesSave, req)
}

func (c *cliContext) cmdThemeValidate(args []string) int {
	if len(args) == 0 {
		return c.emitArgError("用法: studioctl theme validate <目录或 .agtheme 路径>")
	}
	absPath, err := filepath.Abs(args[0])
	if err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, wire.PathThemesValidate, wire.ThemePathRequest{Path: absPath})
}

func (c *cliContext) cmdThemeInstall(args []string) int {
	fs := newQuietFlagSet("theme install")
	toHost := fs.Bool("host", false, "直接安装至 Antigravity 宿主插件目录")
	activate := fs.Bool("activate", false, "安装至宿主插件目录并立即设为宿主当前生效主题")
	mode := fs.String("mode", "", "双模式主题激活偏好: light | dark")
	applyNow := fs.Bool("apply", false, "安装至 Studio 主题库后立即在 Studio 中应用")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme install [--host] [--activate] [--mode light|dark] [--apply] <目录或 .agtheme 路径>")
	}
	absPath, err := filepath.Abs(pos[0])
	if err != nil {
		return c.emitArgError(err.Error())
	}
	target := "studio"
	if *toHost || *activate {
		target = "host"
	}
	return postAndEmit(c, wire.PathThemesInstall, wire.ThemeInstallRequest{
		Path:     absPath,
		Target:   target,
		Apply:    *applyNow,
		Activate: *activate,
		Mode:     strings.TrimSpace(*mode),
	})
}

func (c *cliContext) cmdThemePack(args []string) int {
	fs := newQuietFlagSet("theme pack")
	output := fs.String("out", "", "输出 .agtheme 文件路径（留空则生成在源目录同级）")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme pack [--out <path.agtheme>] <主题目录>")
	}
	absDir, err := filepath.Abs(pos[0])
	if err != nil {
		return c.emitArgError(err.Error())
	}
	absOut := strings.TrimSpace(*output)
	if absOut != "" {
		if resolved, absErr := filepath.Abs(absOut); absErr == nil {
			absOut = resolved
		}
	}
	return postAndEmit(c, wire.PathThemesPack, wire.ThemePackRequest{Dir: absDir, Output: absOut})
}

func (c *cliContext) cmdThemeApply(args []string) int {
	fs := newQuietFlagSet("theme apply")
	mode := fs.String("mode", "", "主题模式: system | light | dark")
	palette := fs.String("palette", "", "内置色板: white | red | green | blue")
	source := fs.String("source", "", "主题来源: builtin | pack | antigravity_plugin")
	packID := fs.String("pack", "", "外部主题包 ID")
	label := fs.String("label", "", "主题显示标签（支持深浅同 label 自动配对）")
	themeID := fs.String("theme-id", "", "指定主题变体 ID")
	wallpaper := fs.String("wallpaper", "", "壁纸开关: on | off")
	opacity := fs.Float64("opacity", -1, "壁纸不透明度 (0.05..1.0)")
	discover := fs.Bool("discover-app-plugins", false, "是否发现 ~/.gemini/config/plugins 中的宿主主题插件")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	req := model.ApplyThemeRequest{}
	if v := strings.TrimSpace(*mode); v != "" {
		req.ThemeMode = &v
	}
	if v := strings.TrimSpace(*palette); v != "" {
		req.ThemePalette = &v
		if strings.TrimSpace(*source) == "" && strings.TrimSpace(*packID) == "" {
			builtin := model.ThemeSourceBuiltin
			req.Source = &builtin
		}
	}
	if v := strings.TrimSpace(*source); v != "" {
		req.Source = &v
	}
	if v := strings.TrimSpace(*packID); v != "" {
		req.PackID = &v
	}
	if v := strings.TrimSpace(*label); v != "" {
		req.ThemeLabel = &v
	}
	if v := strings.TrimSpace(*themeID); v != "" {
		req.ThemeID = &v
	}
	if v := strings.ToLower(strings.TrimSpace(*wallpaper)); v == "on" || v == "true" {
		b := true
		req.WallpaperEnabled = &b
	} else if v == "off" || v == "false" {
		b := false
		req.WallpaperEnabled = &b
	}
	if *opacity > 0 {
		op := *opacity
		req.WallpaperOpacity = &op
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "discover-app-plugins" {
			req.DiscoverAppPlugins = discover
		}
	})
	return postAndEmit(c, wire.PathThemesApply, req)
}

func (c *cliContext) cmdThemeExportApp(args []string) int {
	fs := newQuietFlagSet("theme export-app")
	source := fs.String("source", "", "主题来源: pack（Studio 本地主题包）")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme export-app [--source pack] <pack_id>")
	}
	return postAndEmit(c, wire.PathThemesExportApp, wire.ThemeExportAppRequest{
		Source: strings.TrimSpace(*source),
		PackID: strings.TrimSpace(pos[0]),
	})
}

func (c *cliContext) cmdThemeUninstall(args []string) int {
	fs := newQuietFlagSet("theme uninstall")
	target := fs.String("target", "", "卸载目标: host | studio（留空自动识别）")
	confirm := fs.Bool("confirm", false, "确认删除主题插件或本地主题包")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) == 0 {
		return c.emitArgError("用法: studioctl theme uninstall [--target host|studio] <pack_id> --confirm")
	}
	return postAndEmit(c, wire.PathThemesUninstall, wire.ThemeUninstallRequest{
		PackID:  strings.TrimSpace(pos[0]),
		Target:  strings.TrimSpace(*target),
		Confirm: *confirm,
	})
}

func (c *cliContext) cmdThemeEditable(args []string) int {
	fs := newQuietFlagSet("theme editable")
	source := fs.String("source", "", "主题来源: antigravity_plugin | pack | preset（留空自动识别）")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitFlagError(err)
	}
	if len(pos) != 1 || strings.TrimSpace(pos[0]) == "" {
		return c.emitArgError("用法: studioctl theme editable [--source antigravity_plugin|pack|preset] <pack_id>")
	}
	q := url.Values{"pack_id": {strings.TrimSpace(pos[0])}}
	if strings.TrimSpace(*source) != "" {
		q.Set("source", strings.TrimSpace(*source))
	}
	return c.callAndEmit(http.MethodGet, wire.PathThemesEditable+"?"+q.Encode(), nil)
}
