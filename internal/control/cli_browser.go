package control

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *cliContext) cmdBrowser(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl browser <list|create|update|bind|default|open|close|clear-cache|delete|custom|root|launch-urls|proxy-candidates> [参数]")
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "list":
		return c.callAndEmit(http.MethodGet, wire.PathBrowser, nil)
	case "proxy-candidates":
		return c.cmdBrowserCandidates(rest)
	case "create":
		return c.cmdBrowserCreate(rest)
	case "update":
		return c.cmdBrowserUpdate(rest)
	case "bind":
		return c.cmdBrowserBind(rest)
	case "default":
		return c.cmdBrowserDefault(rest)
	case "open":
		return c.cmdBrowserOpen(rest)
	case "close":
		return c.cmdBrowserClose(rest)
	case "clear-cache":
		return c.cmdBrowserClearCache(rest)
	case "delete":
		return c.cmdBrowserDelete(rest)
	case "custom":
		return c.cmdBrowserCustom(rest)
	case "root":
		return c.cmdBrowserRoot(rest)
	case "launch-urls":
		return c.cmdBrowserLaunchURLs(rest)
	default:
		return c.emitArgError(fmt.Sprintf("未知 browser 子命令 %q，可选: list|create|update|bind|default|open|close|clear-cache|delete|custom|root|launch-urls|proxy-candidates", sub))
	}
}

type fpOverrideFlags struct {
	cores  *int
	memory *int
	vendor *string
	gpu    *string
	width  *int
	height *int
}

func bindFingerprintOverrideFlags(fs *flag.FlagSet) fpOverrideFlags {
	return fpOverrideFlags{
		cores:  fs.Int("fp-cores", 0, ""),
		memory: fs.Int("fp-memory", 0, ""),
		vendor: fs.String("fp-vendor", "", ""),
		gpu:    fs.String("fp-gpu", "", ""),
		width:  fs.Int("fp-width", 0, ""),
		height: fs.Int("fp-height", 0, ""),
	}
}

func (f fpOverrideFlags) build(setFlags map[string]bool) *model.BrowserFingerprintOverride {
	if setFlags != nil &&
		!setFlags["fp-cores"] && !setFlags["fp-memory"] &&
		!setFlags["fp-vendor"] && !setFlags["fp-gpu"] &&
		!setFlags["fp-width"] && !setFlags["fp-height"] {
		return nil
	}
	ov := &model.BrowserFingerprintOverride{
		HardwareConcurrency: *f.cores,
		DeviceMemory:        *f.memory,
		WebGLVendor:         strings.TrimSpace(*f.vendor),
		WebGLRenderer:       strings.TrimSpace(*f.gpu),
		WindowWidth:         *f.width,
		WindowHeight:        *f.height,
	}
	if ov.HardwareConcurrency == 0 && ov.DeviceMemory == 0 &&
		ov.WebGLVendor == "" && ov.WebGLRenderer == "" &&
		ov.WindowWidth == 0 && ov.WindowHeight == 0 {
		return nil
	}
	return ov
}

func (c *cliContext) cmdBrowserCreate(args []string) int {
	fs := flag.NewFlagSet("browser create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "")
	browserID := fs.String("browser", "chrome", "")
	proxyMode := fs.String("proxy-mode", "account", "")
	proxyProto := fs.String("proxy-protocol", "http", "")
	proxyHost := fs.String("proxy-host", "", "")
	proxyPort := fs.Int("proxy-port", 0, "")
	region := fs.String("region", "", "")
	tzMode := fs.String("timezone-mode", "auto", "")
	tz := fs.String("timezone", "", "")
	lang := fs.String("lang", "", "")
	fpMode := fs.String("fingerprint-mode", "isolated", "")
	fpSeed := fs.String("fingerprint-seed", "", "")
	fpOv := bindFingerprintOverrideFlags(fs)
	extraArgs := fs.String("extra-args", "", "")
	dir := fs.String("dir", "", "")
	note := fs.String("note", "", "")
	bindAccount := fs.String("bind", "", "")
	if err := fs.Parse(args); err != nil || strings.TrimSpace(*name) == "" {
		return c.emitArgError("用法: studioctl browser create --name 名称 [--browser chrome] [--proxy-mode account|custom|global|system] [--proxy-protocol http|socks5 --proxy-host 127.0.0.1 --proxy-port 7890] [--region US|US-WEST|JP|SG|GB|DE|FR|NL|KR|TW|HK|CA|AU] [--timezone-mode auto|system|custom --timezone America/New_York] [--lang en-US] [--fingerprint-mode isolated|off] [--fp-gpu \"Apple M4\" --fp-cores 16 --fp-memory 32 --fp-width 1440 --fp-height 900] [--dir 已有目录] [--bind 账号]")
	}
	var customProxy *model.BrowserCustomProxy
	if strings.TrimSpace(*proxyHost) != "" || *proxyPort > 0 {
		customProxy = &model.BrowserCustomProxy{Protocol: *proxyProto, Host: strings.TrimSpace(*proxyHost), Port: *proxyPort}
	}
	return postAndEmit(c, wire.PathBrowserProfileCreate, wire.BrowserProfileCreateRequest{
		Name:                strings.TrimSpace(*name),
		BrowserID:           strings.TrimSpace(*browserID),
		ProxyMode:           strings.TrimSpace(*proxyMode),
		CustomProxy:         customProxy,
		Region:              strings.TrimSpace(*region),
		TimezoneMode:        strings.TrimSpace(*tzMode),
		Timezone:            strings.TrimSpace(*tz),
		Language:            strings.TrimSpace(*lang),
		FingerprintMode:     strings.TrimSpace(*fpMode),
		FingerprintSeed:     strings.TrimSpace(*fpSeed),
		FingerprintOverride: fpOv.build(nil),
		ExtraArgs:           strings.TrimSpace(*extraArgs),
		DirectoryPath:       strings.TrimSpace(*dir),
		Note:                strings.TrimSpace(*note),
		BindAccount:         strings.TrimSpace(*bindAccount),
	})
}

func (c *cliContext) cmdBrowserUpdate(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return c.emitArgError("用法: studioctl browser update <profile_id|account_email> [--browser 本机浏览器ID] [--name 名称] [--proxy-mode ...] [--proxy-host H --proxy-port P] [--timezone-mode ...] [--timezone TZ] [--lang en-US] [--fingerprint-mode isolated|off] [--fp-gpu \"Apple M4\" --fp-cores 16 --fp-memory 32 --fp-width 1440 --fp-height 900] [--reset-fp] [--bind 账号|--unbind]")
	}
	profileID := strings.TrimSpace(args[0])
	fs := flag.NewFlagSet("browser update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	browserID := fs.String("browser", "", "")
	name := fs.String("name", "", "")
	proxyMode := fs.String("proxy-mode", "", "")
	proxyProto := fs.String("proxy-protocol", "http", "")
	proxyHost := fs.String("proxy-host", "", "")
	proxyPort := fs.Int("proxy-port", 0, "")
	region := fs.String("region", "", "")
	tzMode := fs.String("timezone-mode", "", "")
	tz := fs.String("timezone", "", "")
	lang := fs.String("lang", "", "")
	fpMode := fs.String("fingerprint-mode", "", "")
	fpSeed := fs.String("fingerprint-seed", "", "")
	fpOv := bindFingerprintOverrideFlags(fs)
	resetFP := fs.Bool("reset-fp", false, "")
	extraArgs := fs.String("extra-args", "", "")
	note := fs.String("note", "", "")
	bindAccount := fs.String("bind", "", "")
	unbind := fs.Bool("unbind", false, "")
	if err := fs.Parse(args[1:]); err != nil {
		return c.emitArgError("无效的 browser update 参数")
	}
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	req := wire.BrowserProfileUpdateRequest{
		ID:                       profileID,
		BrowserID:                strings.TrimSpace(*browserID),
		Name:                     strings.TrimSpace(*name),
		ProxyMode:                strings.TrimSpace(*proxyMode),
		Region:                   strings.TrimSpace(*region),
		TimezoneMode:             strings.TrimSpace(*tzMode),
		FingerprintMode:          strings.TrimSpace(*fpMode),
		FingerprintOverride:      fpOv.build(setFlags),
		ResetFingerprintOverride: *resetFP,
	}
	if setFlags["proxy-host"] || setFlags["proxy-port"] {
		req.CustomProxy = &model.BrowserCustomProxy{Protocol: *proxyProto, Host: strings.TrimSpace(*proxyHost), Port: *proxyPort}
	}
	if setFlags["timezone"] {
		v := strings.TrimSpace(*tz)
		req.Timezone = &v
	}
	if setFlags["lang"] {
		v := strings.TrimSpace(*lang)
		req.Language = &v
	}
	if setFlags["fingerprint-seed"] {
		v := strings.TrimSpace(*fpSeed)
		req.FingerprintSeed = &v
	}
	if setFlags["extra-args"] {
		v := strings.TrimSpace(*extraArgs)
		req.ExtraArgs = &v
	}
	if setFlags["note"] {
		v := strings.TrimSpace(*note)
		req.Note = &v
	}
	if setFlags["bind"] || *unbind {
		req.UpdateBinding = true
		if !*unbind {
			req.BindAccount = strings.TrimSpace(*bindAccount)
		}
	}
	return postAndEmit(c, wire.PathBrowserProfileUpdate, req)
}

func (c *cliContext) cmdBrowserBind(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return c.emitArgError("用法: studioctl browser bind <account_id|email> --mode system_default|managed_profile|system_profile|custom_browser [--profile-id ID] [--browser ID] [--profile-dir DIR]")
	}
	accountTarget := strings.TrimSpace(args[0])
	fs := flag.NewFlagSet("browser bind", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("mode", "", "")
	profileID := fs.String("profile-id", "", "")
	browserID := fs.String("browser", "", "")
	profileDir := fs.String("profile-dir", "", "")
	if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*mode) == "" {
		return c.emitArgError("请指定 --mode（system_default|managed_profile|system_profile|custom_browser）")
	}
	return postAndEmit(c, wire.PathBrowserBind, wire.BrowserBindRequest{
		Target:           accountTarget,
		Mode:             strings.TrimSpace(*mode),
		ProfileID:        strings.TrimSpace(*profileID),
		BrowserID:        strings.TrimSpace(*browserID),
		ProfileDirectory: strings.TrimSpace(*profileDir),
	})
}

func (c *cliContext) cmdBrowserDefault(args []string) int {
	fs := flag.NewFlagSet("browser default", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	mode := fs.String("mode", "", "")
	profileID := fs.String("profile-id", "", "")
	browserID := fs.String("browser", "", "")
	profileDir := fs.String("profile-dir", "", "")
	if err := fs.Parse(args); err != nil || strings.TrimSpace(*mode) == "" {
		return c.emitArgError("用法: studioctl browser default --mode system_default|managed_profile|system_profile|custom_browser [--profile-id ID] [--browser ID] [--profile-dir DIR]")
	}
	return postAndEmit(c, wire.PathBrowserDefault, model.BrowserLaunchTarget{
		Mode:             strings.TrimSpace(*mode),
		ProfileID:        strings.TrimSpace(*profileID),
		BrowserID:        strings.TrimSpace(*browserID),
		ProfileDirectory: strings.TrimSpace(*profileDir),
	})
}

func (c *cliContext) cmdBrowserOpen(args []string) int {
	fs := flag.NewFlagSet("browser open", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var urls []string
	fs.Func("url", "", func(v string) error {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			urls = append(urls, trimmed)
		}
		return nil
	})
	account := fs.String("account", "", "")
	profileID := fs.String("profile-id", "", "")
	if err := fs.Parse(args); err != nil {
		return c.emitArgError("用法: studioctl browser open [--account id|email] [--profile-id ID] [--url https://... [--url https://...]]")
	}
	for _, extra := range fs.Args() {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	req := wire.BrowserOpenRequest{URLs: urls, Target: strings.TrimSpace(*account)}
	if strings.TrimSpace(*profileID) != "" {
		req.OverrideTarget = &model.BrowserLaunchTarget{
			Mode:      model.BrowserTargetManagedProfile,
			ProfileID: strings.TrimSpace(*profileID),
		}
	}
	return postAndEmit(c, wire.PathBrowserOpen, req)
}

func (c *cliContext) cmdBrowserClose(args []string) int {
	fs := flag.NewFlagSet("browser close", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	all := fs.Bool("all", false, "")
	includeSystem := fs.Bool("include-system", false, "")
	mode := fs.String("mode", "", "")
	browserID := fs.String("browser", "", "")
	profileDir := fs.String("profile-dir", "", "")
	confirm := fs.Bool("confirm", false, "")
	pos, err := parseInterspersedFlags(fs, args)
	if err != nil {
		return c.emitArgError("用法: studioctl browser close [<profile_id> | --mode system_profile|custom_browser --browser ID [--profile-dir DIR] --confirm | --all [--include-system --confirm]]")
	}
	if *all {
		return postAndEmit(c, wire.PathBrowserProfileClose, wire.BrowserProfileCloseRequest{All: true, IncludeSystem: *includeSystem, Confirm: *confirm})
	}
	if strings.TrimSpace(*mode) != "" || strings.TrimSpace(*browserID) != "" {
		m := strings.TrimSpace(*mode)
		if m == "" {
			m = model.BrowserTargetSystemProfile
		}
		return postAndEmit(c, wire.PathBrowserProfileClose, wire.BrowserProfileCloseRequest{
			Target:  &model.BrowserLaunchTarget{Mode: m, BrowserID: strings.TrimSpace(*browserID), ProfileDirectory: strings.TrimSpace(*profileDir)},
			Confirm: *confirm,
		})
	}
	if len(pos) == 0 {
		return c.emitArgError("请指定 <profile_id>、--mode/--browser 或 --all")
	}
	return postAndEmit(c, wire.PathBrowserProfileClose, wire.BrowserProfileCloseRequest{ProfileID: strings.TrimSpace(pos[0])})
}

func (c *cliContext) cmdBrowserDelete(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return c.emitArgError("用法: studioctl browser delete <profile_id> --confirm")
	}
	profileID := strings.TrimSpace(args[0])
	fs := flag.NewFlagSet("browser delete", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	confirm := fs.Bool("confirm", false, "")
	if err := fs.Parse(args[1:]); err != nil {
		return c.emitArgError("用法: studioctl browser delete <profile_id> --confirm")
	}
	return postAndEmit(c, wire.PathBrowserProfileDelete, wire.BrowserProfileDeleteRequest{ProfileID: profileID, Confirm: *confirm})
}

func (c *cliContext) cmdBrowserRoot(args []string) int {
	fs := flag.NewFlagSet("browser root", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "")
	reset := fs.Bool("reset", false, "")
	if err := fs.Parse(args); err != nil || (!*reset && strings.TrimSpace(*dir) == "") {
		return c.emitArgError("用法: studioctl browser root --dir <绝对路径> | --reset")
	}
	return postAndEmit(c, wire.PathBrowserRoot, wire.BrowserRootRequest{Dir: strings.TrimSpace(*dir), Reset: *reset})
}

func (c *cliContext) cmdBrowserLaunchURLs(args []string) int {
	fs := flag.NewFlagSet("browser launch-urls", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var urls []string
	fs.Func("url", "", func(v string) error {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			urls = append(urls, trimmed)
		}
		return nil
	})
	reset := fs.Bool("reset", false, "")
	if err := fs.Parse(args); err != nil {
		return c.emitArgError("用法: studioctl browser launch-urls --url https://... [--url https://...] | --reset")
	}
	for _, extra := range fs.Args() {
		if trimmed := strings.TrimSpace(extra); trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	if !*reset && len(urls) == 0 {
		return c.emitArgError("用法: studioctl browser launch-urls --url https://... [--url https://...] | --reset")
	}
	return postAndEmit(c, wire.PathBrowserLaunchURLs, wire.BrowserLaunchURLsRequest{URLs: urls, Reset: *reset})
}

func (c *cliContext) cmdBrowserClearCache(args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return c.emitArgError("用法: studioctl browser clear-cache <profile_id|account_email>")
	}
	return postAndEmit(c, wire.PathBrowserProfileClearCache, wire.BrowserProfileClearCacheRequest{ProfileID: strings.TrimSpace(args[0])})
}

func (c *cliContext) cmdBrowserCustom(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, "用法: studioctl browser custom <add|remove> [参数]")
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "add":
		fs := flag.NewFlagSet("browser custom add", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name := fs.String("name", "", "")
		engine := fs.String("engine", "chromium", "")
		exePath := fs.String("path", "", "")
		extraArgs := fs.String("extra-args", "", "")
		if err := fs.Parse(args[1:]); err != nil || strings.TrimSpace(*name) == "" || strings.TrimSpace(*exePath) == "" {
			return c.emitArgError("用法: studioctl browser custom add --name 名称 --path 可执行文件路径 [--engine chromium|gecko|generic] [--extra-args '...']")
		}
		return postAndEmit(c, wire.PathBrowserCustomAdd, model.AddCustomBrowserRequest{
			Name:           strings.TrimSpace(*name),
			Engine:         strings.TrimSpace(*engine),
			ExecutablePath: strings.TrimSpace(*exePath),
			ExtraArgs:      strings.TrimSpace(*extraArgs),
		})
	case "remove":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			return c.emitArgError("用法: studioctl browser custom remove <browser_id>")
		}
		return postAndEmit(c, wire.PathBrowserCustomRemove, wire.BrowserCustomRemoveRequest{BrowserID: strings.TrimSpace(args[1])})
	default:
		return c.emitArgError("用法: studioctl browser custom <add|remove> [参数]")
	}
}
