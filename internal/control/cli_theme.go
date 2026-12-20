package control

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *cliContext) cmdTheme(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl theme <list|validate|install|pack|apply|export-app|uninstall> [参数]")
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "list":
		return c.callAndEmit(http.MethodGet, pathThemes, nil)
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

func (c *cliContext) cmdThemeValidate(args []string) int {
	if len(args) == 0 {
		return c.emitArgError("用法: studioctl theme validate <目录或 .agtheme 路径>")
	}
	absPath, err := filepath.Abs(args[0])
	if err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, pathThemesValidate, themePathRequest{Path: absPath})
}

func (c *cliContext) cmdThemeInstall(args []string) int {
	fs := newQuietFlagSet("theme install")
	applyNow := fs.Bool("apply", false, "安装完成后立即应用该主题")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() == 0 {
		return c.emitArgError("用法: studioctl theme install [--apply] <目录或 .agtheme 路径>")
	}
	absPath, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return c.emitArgError(err.Error())
	}
	return postAndEmit(c, pathThemesInstall, themeInstallRequest{Path: absPath, Apply: *applyNow})
}

func (c *cliContext) cmdThemePack(args []string) int {
	fs := newQuietFlagSet("theme pack")
	output := fs.String("out", "", "输出 .agtheme 文件路径（留空则生成在源目录同级）")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() == 0 {
		return c.emitArgError("用法: studioctl theme pack [--out <path.agtheme>] <主题目录>")
	}
	absDir, err := filepath.Abs(fs.Arg(0))
	if err != nil {
		return c.emitArgError(err.Error())
	}
	absOut := strings.TrimSpace(*output)
	if absOut != "" {
		if resolved, absErr := filepath.Abs(absOut); absErr == nil {
			absOut = resolved
		}
	}
	return postAndEmit(c, pathThemesPack, themePackRequest{Dir: absDir, Output: absOut})
}

func (c *cliContext) cmdThemeApply(args []string) int {
	fs := newQuietFlagSet("theme apply")
	mode := fs.String("mode", "", "主题模式: system | light | dark")
	palette := fs.String("palette", "", "内置色板: white | red | green | blue")
	source := fs.String("source", "", "主题来源: builtin | preset | pack | antigravity_plugin")
	packID := fs.String("pack", "", "外部主题包 ID")
	label := fs.String("label", "", "主题显示标签（支持深浅同 label 自动配对）")
	themeID := fs.String("theme-id", "", "指定主题变体 ID")
	wallpaper := fs.String("wallpaper", "", "壁纸开关: on | off")
	opacity := fs.Float64("opacity", -1, "壁纸不透明度 (0.05..1.0)")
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
	return postAndEmit(c, pathThemesApply, req)
}

func (c *cliContext) cmdThemeExportApp(args []string) int {
	fs := newQuietFlagSet("theme export-app")
	source := fs.String("source", "", "主题来源: pack | preset（留空则优先本地包并自动兼容精选包）")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() == 0 {
		return c.emitArgError("用法: studioctl theme export-app [--source pack|preset] <pack_id>")
	}
	return postAndEmit(c, pathThemesExportApp, themeExportAppRequest{
		Source: strings.TrimSpace(*source),
		PackID: strings.TrimSpace(fs.Arg(0)),
	})
}

func (c *cliContext) cmdThemeUninstall(args []string) int {
	fs := newQuietFlagSet("theme uninstall")
	confirm := fs.Bool("confirm", false, "确认删除本地主题包")
	if err := fs.Parse(args); err != nil {
		return c.emitFlagError(err)
	}
	if fs.NArg() == 0 {
		return c.emitArgError("用法: studioctl theme uninstall <pack_id> --confirm")
	}
	return postAndEmit(c, pathThemesUninstall, themeUninstallRequest{
		PackID:  strings.TrimSpace(fs.Arg(0)),
		Confirm: *confirm,
	})
}
