package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/auth"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// proxyGuardError 表示浏览器无法使用指定的代理配置，避免静默回退到系统默认浏览器。
type proxyGuardError struct {
	reason string
}

func (e *proxyGuardError) Error() string { return e.reason }

// OpenOptions 定义一次外链打开的完整上下文（优先级：ExplicitTarget > AccountBinding > DefaultTarget > 系统默认）。
type OpenOptions struct {
	Config             model.ExternalBrowserConfig
	ProfilesRoot       string
	AccountID          string
	AccountEmail       string
	AccountProxy       *model.AccountProxyConfig
	GlobalOutbound     model.OutboundProxyConfig
	LocalProxyHints    []model.LocalProxyHint
	ExplicitTarget     *model.BrowserLaunchTarget
	ExtraURLs          []string
	FingerprintDaemons *FingerprintDaemonRegistry
	DisableFallbk      bool
	// checkProfileRunning 仅供单元测试注入；为空时扫描真实运行中的托管浏览器进程。
	checkProfileRunning func(profileDir string) bool
	// pickCDPPort 仅供单元测试注入；为空时从 18200..18899 挑选本地空闲端口。
	pickCDPPort func(seedLo uint32) int
	// launchProcess 仅供单元测试注入，生产代码始终直接拉起浏览器子进程。
	launchProcess func(exePath string, args []string) error
	// openSystemURL 仅供单元测试注入，生产代码复用 auth.OpenBrowserURL。
	openSystemURL func(context.Context, string) error
}

// ValidateExternalURL 严格仅放行无控制字符的 http/https 链接，防止命令注入。
func ValidateExternalURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("external URL is empty")
	}
	if strings.ContainsAny(trimmed, "\x00\r\n") {
		return "", fmt.Errorf("external URL contains control characters")
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", fmt.Errorf("仅允许打开 http/https 链接: %s", trimmed)
	}
	return trimmed, nil
}

// ResolveEffectiveTarget 按「显式覆盖 > 账号绑定 > 全局默认 > 系统默认」顺序解析实际打开目标。
func ResolveEffectiveTarget(cfg model.ExternalBrowserConfig, accountID string, override *model.BrowserLaunchTarget) model.BrowserLaunchTarget {
	if override != nil {
		if norm, err := model.NormalizeBrowserLaunchTarget(*override); err == nil {
			return norm
		}
	}
	if trimmedID := strings.TrimSpace(accountID); trimmedID != "" && cfg.AccountBindings != nil {
		if bound, ok := cfg.AccountBindings[trimmedID]; ok {
			if norm, err := model.NormalizeBrowserLaunchTarget(bound); err == nil {
				return norm
			}
		}
	}
	return cfg.EffectiveDefaultTarget()
}

// OpenURL 统一按配置目标拉起浏览器打开外部链接（支持通过 ExtraURLs 同窗附带打开如 IP 检测页）；
// 直接传入配置的代理，连接问题由浏览器处理。
func OpenURL(ctx context.Context, rawURL string, opts OpenOptions) (model.ExternalURLOpenResult, error) {
	targetURL, err := ValidateExternalURL(rawURL)
	if err != nil {
		return model.ExternalURLOpenResult{}, err
	}
	urls := []string{targetURL}
	for _, extra := range opts.ExtraURLs {
		if strings.TrimSpace(extra) == "" {
			continue
		}
		validExtra, extraErr := ValidateExternalURL(extra)
		if extraErr != nil {
			return model.ExternalURLOpenResult{}, extraErr
		}
		urls = append(urls, validExtra)
	}
	systemOpener := opts.openSystemURL
	if systemOpener == nil {
		systemOpener = auth.OpenBrowserURL
	}
	target := ResolveEffectiveTarget(opts.Config, opts.AccountID, opts.ExplicitTarget)
	if target.NeedsConfirmation {
		return model.ExternalURLOpenResult{}, fmt.Errorf("请先在账号的浏览器设置中确认本机浏览器和 Profile")
	}
	if target.Mode == model.BrowserTargetSystemDefault {
		for _, u := range urls {
			if err := systemOpener(ctx, u); err != nil {
				return model.ExternalURLOpenResult{}, err
			}
		}
		return model.ExternalURLOpenResult{Opened: true, ResolvedLabel: "system_default"}, nil
	}

	plan, planErr := buildLaunchPlan(target, urls, opts)
	if planErr == nil {
		planErr = startBrowserProcess(ctx, plan, opts)
	}
	if planErr == nil {
		return model.ExternalURLOpenResult{
			Opened:          true,
			ResolvedLabel:   plan.label,
			ProxyApplied:    plan.proxyApplied,
			TimezoneApplied: plan.timezoneApplied,
			FingerprintID:   plan.fingerprintID,
		}, nil
	}
	if err := ctx.Err(); err != nil {
		return model.ExternalURLOpenResult{}, err
	}
	// 新设备上的独立环境可能尚未安装对应浏览器，不能把它的链接交给其他登录环境。
	if target.Mode == model.BrowserTargetManagedProfile {
		if p := findManagedProfileByID(opts.Config.ManagedProfiles, target.ProfileID); p != nil && p.SyncID != "" {
			return model.ExternalURLOpenResult{}, fmt.Errorf("恢复的浏览器环境无法启动，请检查本机浏览器和环境设置: %w", planErr)
		}
	}
	var guardErr *proxyGuardError
	if opts.DisableFallbk || errors.As(planErr, &guardErr) {
		return model.ExternalURLOpenResult{}, planErr
	}
	for _, u := range urls {
		if fbErr := systemOpener(ctx, u); fbErr != nil {
			return model.ExternalURLOpenResult{}, fmt.Errorf("browser launch failed (%v) and fallback failed: %w", planErr, fbErr)
		}
	}
	return model.ExternalURLOpenResult{
		Opened:         true,
		UsedFallback:   true,
		FallbackReason: planErr.Error(),
		ResolvedLabel:  "system_default",
	}, nil
}

type launchPlan struct {
	exePath         string
	args            []string
	label           string
	proxyApplied    string
	timezoneApplied string
	fingerprintID   string
	daemonCfg       *FingerprintDaemonConfig
}

func buildLaunchPlan(target model.BrowserLaunchTarget, targetURLs []string, opts OpenOptions) (launchPlan, error) {
	switch target.Mode {
	case model.BrowserTargetManagedProfile:
		return buildManagedLaunchPlan(target.ProfileID, targetURLs, opts)
	case model.BrowserTargetSystemProfile, model.BrowserTargetCustomBrowser:
		return buildDirectBrowserLaunchPlan(target, targetURLs, opts)
	default:
		return launchPlan{}, fmt.Errorf("unsupported browser target mode: %s", target.Mode)
	}
}

func buildManagedLaunchPlan(profileID string, targetURLs []string, opts OpenOptions) (launchPlan, error) {
	profile := findManagedProfileByID(opts.Config.ManagedProfiles, profileID)
	if profile == nil {
		return launchPlan{}, fmt.Errorf("managed browser profile %q not found", profileID)
	}
	if profile.SyncBrowserID != "" && profile.BrowserID == "" {
		return launchPlan{}, fmt.Errorf("请先编辑恢复的浏览器环境，选择本机浏览器并保存")
	}
	cand, ok := findBrowserCandidate(profile.BrowserID, opts.Config.CustomBrowsers)
	if !ok || !cand.Available {
		return launchPlan{}, fmt.Errorf("browser %q is not installed or unavailable", profile.BrowserID)
	}
	exePath := resolveLaunchExecutable(cand.ExecutablePath)
	if exePath == "" {
		return launchPlan{}, fmt.Errorf("browser executable not found: %s", cand.ExecutablePath)
	}
	proxyRes := ResolveEffectiveProxy(cand.Engine, profile.ProxyMode, profile.CustomProxy, opts.AccountProxy, opts.GlobalOutbound)
	if proxyRes.Status != model.BrowserProxyStatusOK && proxyRes.Status != model.BrowserProxyStatusSystem {
		return launchPlan{}, &proxyGuardError{reason: proxyRes.Note}
	}
	profileDir, isExternal, err := ResolveManagedProfileDir(opts.ProfilesRoot, *profile)
	if err != nil {
		return launchPlan{}, err
	}
	if err := CheckManagedProfileDir(profileDir); err != nil {
		return launchPlan{}, err
	}
	ensureSharedMetaIfManaged(profileDir, isExternal, *profile)

	browserExtra, err := model.ParseHostLaunchArgs(cand.ExtraArgs)
	if err != nil {
		return launchPlan{}, err
	}
	profileExtra, err := model.ParseHostLaunchArgs(profile.ExtraArgs)
	if err != nil {
		return launchPlan{}, err
	}
	mergedExtra := append(browserExtra, profileExtra...)
	assembled := assembleManagedLaunch(cand.Engine, profileDir, *profile, proxyRes, mergedExtra, targetURLs, opts)
	return launchPlan{
		exePath:         exePath,
		args:            assembled.args,
		label:           fmt.Sprintf("%s · %s", cand.Name, profile.Name),
		proxyApplied:    proxyRes.ProxyURL,
		timezoneApplied: assembled.timezoneApplied,
		fingerprintID:   assembled.fingerprintID,
		daemonCfg:       assembled.daemonCfg,
	}, nil
}

func findManagedProfileByID(list []model.ManagedBrowserProfile, id string) *model.ManagedBrowserProfile {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func ensureSharedMetaIfManaged(profileDir string, isExternal bool, profile model.ManagedBrowserProfile) {
	if isExternal {
		return
	}
	if _, exists := ReadProfileMeta(profileDir); !exists {
		_ = WriteProfileMeta(profileDir, SharedProfileMeta{
			Version:     1,
			BrowserID:   profile.BrowserID,
			DisplayName: profile.Name,
			CreatedBy:   "antigravity-studio",
		})
	}
}

func buildDirectBrowserLaunchPlan(target model.BrowserLaunchTarget, targetURLs []string, opts OpenOptions) (launchPlan, error) {
	cand, ok := findBrowserCandidate(target.BrowserID, opts.Config.CustomBrowsers)
	if !ok || !cand.Available {
		return launchPlan{}, fmt.Errorf("browser %q is not installed or unavailable", target.BrowserID)
	}
	exePath := resolveLaunchExecutable(cand.ExecutablePath)
	if exePath == "" {
		return launchPlan{}, fmt.Errorf("browser executable not found: %s", cand.ExecutablePath)
	}
	extraArgs, err := model.ParseHostLaunchArgs(cand.ExtraArgs)
	if err != nil {
		return launchPlan{}, err
	}
	var args []string
	label := cand.Name
	if dir := strings.TrimSpace(target.ProfileDirectory); dir != "" {
		if err := validateSystemProfileExists(cand, dir); err != nil {
			return launchPlan{}, err
		}
		switch cand.Engine {
		case model.BrowserEngineChromium:
			args = append(args, "--profile-directory="+dir)
		case model.BrowserEngineGecko:
			args = append(args, "-P", dir)
		}
		label = fmt.Sprintf("%s · %s", cand.Name, dir)
	}
	args = append(args, extraArgs...)
	args = append(args, targetURLs...)
	return launchPlan{exePath: exePath, args: args, label: label}, nil
}

func validateSystemProfileExists(cand browserCandidate, profileDir string) error {
	switch cand.Engine {
	case model.BrowserEngineChromium:
		path := joinSystemProfileDir(cand.UserDataDir, profileDir)
		if path == "" || (cand.UserDataDir != "" && !isProfileDirectory(path)) {
			return fmt.Errorf("找不到 %s 的浏览器配置「%s」", cand.Name, profileDir)
		}
	case model.BrowserEngineGecko:
		if cand.ProfilesIniPath == "" {
			return nil
		}
		profiles := scanFirefoxProfiles(cand.ID, cand.Name, cand.ProfilesIniPath)
		for _, item := range profiles {
			if item.ProfileDirectory == profileDir {
				return nil
			}
		}
		return fmt.Errorf("找不到 %s 的浏览器配置「%s」，请检查配置列表和目录", cand.Name, profileDir)
	default:
		return fmt.Errorf("%s 不支持指定浏览器配置", cand.Name)
	}
	return nil
}

func joinSystemProfileDir(userDataDir, profileDir string) string {
	cleaned := strings.TrimSpace(profileDir)
	if cleaned == "" || strings.ContainsAny(cleaned, `/\`) || cleaned == ".." || cleaned == "." {
		return ""
	}
	return userDataDir + string(os.PathSeparator) + cleaned
}

type managedLaunchAssembly struct {
	args            []string
	timezoneApplied string
	fingerprintID   string
	daemonCfg       *FingerprintDaemonConfig
}

func assembleManagedLaunch(
	engine model.BrowserEngine,
	profileDir string,
	profile model.ManagedBrowserProfile,
	proxyRes EffectiveProxyResolution,
	extraArgs []string,
	targetURLs []string,
	opts OpenOptions,
) managedLaunchAssembly {
	var out managedLaunchAssembly
	switch engine {
	case model.BrowserEngineChromium:
		out = assembleChromiumManagedLaunch(profileDir, profile, proxyRes, extraArgs, opts)
	case model.BrowserEngineGecko:
		out.args = append(out.args, "--profile", profileDir)
	}
	out.args = append(out.args, extraArgs...)
	out.args = append(out.args, targetURLs...)
	return out
}

func assembleChromiumManagedLaunch(
	profileDir string,
	profile model.ManagedBrowserProfile,
	proxyRes EffectiveProxyResolution,
	extraArgs []string,
	opts OpenOptions,
) managedLaunchAssembly {
	var out managedLaunchAssembly
	fpEnabled := model.NormalizeBrowserFingerprintMode(profile.FingerprintMode) == model.BrowserFingerprintModeIsolated
	out.args = append(out.args,
		"--user-data-dir="+profileDir,
		"--no-first-run",
		"--no-default-browser-check",
	)
	if fpEnabled {
		out.args = append(out.args, "--disable-features=OptimizationHints,MediaRouter,Translate,CalculateNativeWinOcclusion")
	}
	if proxyRes.ProxyURL != "" {
		// 不附加 --proxy-bypass-list=<-loopback>，保留 localhost OAuth 回调直连。
		out.args = append(out.args, "--proxy-server="+proxyRes.ProxyURL)
	}
	if proxyRes.ProxyURL != "" || fpEnabled {
		out.args = append(out.args,
			"--webrtc-ip-handling-policy=disable_non_proxied_udp",
			"--enforce-webrtc-ip-handling-policy",
		)
	}
	mode := EffectiveTimezoneMode(profile.TimezoneMode, fpEnabled)
	hintTZ, region := "", ""
	if mode == model.BrowserTimezoneModeAuto && proxyRes.Port > 0 {
		hints := opts.LocalProxyHints
		if hints == nil && isLoopbackProxyHost(proxyRes.Host) {
			hints = ReadClashListenerHints()
		}
		if matched, ok := MatchLocalProxyHint(hints, proxyRes.Host, proxyRes.Port); ok {
			hintTZ, region = matched.Timezone, matched.Region
		}
	}
	if tz := ResolveEffectiveTimezone(mode, profile.Timezone, hintTZ, region); tz != "" {
		out.args = append(out.args, "--timezone="+tz)
		out.timezoneApplied = tz
	}
	lang := ""
	if v, err := model.ValidateBrowserLanguage(profile.Language); err == nil && v != "" {
		lang = v
		out.args = append(out.args, "--lang="+lang, "--accept-lang="+formatAcceptLanguageFlag(lang))
	}
	if !fpEnabled {
		// Windows 版 Chromium 不应用 --timezone。仅在确有时区设置时使用
		// 本机 CDP，不修改硬件、窗口尺寸、定位和用户偏好。
		if runtime.GOOS == "windows" && mode == model.BrowserTimezoneModeCustom && out.timezoneApplied != "" {
			out.configureNativeTimezone(profileDir, lang, extraArgs, opts)
		}
		return out
	}

	detectedEmail := DetectManagedProfileEmail(profileDir)
	seed := ResolveFingerprintSeed(profile.FingerprintSeed, opts.AccountEmail, profileDir, detectedEmail, profile.ID)
	fp := ApplyFingerprintOverride(DeriveAccountFingerprint(seed), profile.FingerprintOverride)
	out.fingerprintID = fp.FingerprintID
	if !hasCLIFlagPrefix(extraArgs, "--window-size=") {
		out.args = append(out.args, fmt.Sprintf("--window-size=%d,%d", fp.WindowWidth, fp.WindowHeight))
	}
	if !hasCLIFlagPrefix(extraArgs, "--window-position=") {
		out.args = append(out.args, fmt.Sprintf("--window-position=%d,%d", fp.WindowX, fp.WindowY))
	}

	if !isManagedProfileRunning(profileDir, opts) {
		_ = EnsureHardenedPreferences(profileDir, lang)
		if !hasCLIFlagPrefix(extraArgs, "--remote-debugging-port") {
			cdpLocale, cdpGeo := resolveRegionCDPOverrides(lang, out.timezoneApplied, fp)
			out.configureCDP(profileDir, fp.SeedLo, opts, FingerprintDaemonConfig{
				ShieldJS: BuildShieldScript(fp, lang), Locale: cdpLocale, Geolocation: cdpGeo,
			})
		}
	}
	return out
}

// EffectiveTimezoneMode 保持预览和启动一致。Windows 本机模式不能因识别到代理地区就开启调试端口。
func EffectiveTimezoneMode(mode model.BrowserTimezoneMode, isolated bool) model.BrowserTimezoneMode {
	mode = model.NormalizeBrowserTimezoneMode(mode)
	if runtime.GOOS == "windows" && !isolated && mode == model.BrowserTimezoneModeAuto {
		return model.BrowserTimezoneModeSystem
	}
	return mode
}

func (out *managedLaunchAssembly) configureNativeTimezone(dir, lang string, args []string, opts OpenOptions) {
	if opts.FingerprintDaemons == nil || strings.TrimSpace(os.Getenv("ANTIGRAVITY_STUDIO_FP_OFF")) == "1" ||
		hasCLIFlagPrefix(args, "--remote-debugging-port") || isManagedProfileRunning(dir, opts) {
		out.timezoneApplied = ""
		return
	}
	out.configureCDP(dir, 0, opts, FingerprintDaemonConfig{Locale: lang})
}

func (out *managedLaunchAssembly) configureCDP(dir string, seed uint32, opts OpenOptions, cfg FingerprintDaemonConfig) {
	pick := opts.pickCDPPort
	if pick == nil {
		pick = PickAvailableCDPPort
	}
	cfg.ProfileDir, cfg.Port, cfg.Timezone = dir, pick(seed), out.timezoneApplied
	out.args = append(out.args, fmt.Sprintf("--remote-debugging-port=%d", cfg.Port))
	out.daemonCfg = &cfg
}

func resolveRegionCDPOverrides(lang, timezone string, fp AccountFingerprintProfile) (string, *FingerprintGeolocation) {
	cdpLocale := strings.TrimSpace(lang)
	var geo *FingerprintGeolocation
	if preset, ok := model.LookupBrowserRegionByTimezone(timezone); ok {
		if cdpLocale == "" {
			cdpLocale = preset.Language
		}
		geo = DeriveDeterministicGeolocation(preset.Latitude, preset.Longitude, fp.SeedHi, fp.SeedLo)
	}
	return cdpLocale, geo
}

func isManagedProfileRunning(profileDir string, opts OpenOptions) bool {
	if opts.FingerprintDaemons != nil && opts.FingerprintDaemons.HasActive(profileDir) {
		return true
	}
	if opts.checkProfileRunning != nil {
		return opts.checkProfileRunning(profileDir)
	}
	running := RunningManagedProfileDirs(opts.ProfilesRoot, []string{profileDir})
	return IsProfileDirRunning(running, profileDir)
}

func formatAcceptLanguageFlag(lang string) string {
	if base, _, ok := strings.Cut(lang, "-"); ok && base != "" && !strings.EqualFold(base, lang) {
		return fmt.Sprintf("%s,%s;q=0.9", lang, strings.ToLower(base))
	}
	return lang
}

func hasCLIFlagPrefix(args []string, prefix string) bool {
	for _, item := range args {
		if strings.HasPrefix(strings.TrimSpace(item), prefix) {
			return true
		}
	}
	return false
}

func browserCommand(plan launchPlan) *exec.Cmd {
	return exec.Command(plan.exePath, plan.args...)
}

func startBrowserProcess(ctx context.Context, plan launchPlan, opts OpenOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.launchProcess != nil {
		return opts.launchProcess(plan.exePath, plan.args)
	}
	cmd := browserCommand(plan)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start browser process: %w", err)
	}
	if plan.daemonCfg != nil && opts.FingerprintDaemons != nil {
		opts.FingerprintDaemons.Start(*plan.daemonCfg)
	}
	// 浏览器可能把链接交给已有窗口并正常退出。只把启动期的异常退出视作失败。
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	cancelDaemon := func() {
		if plan.daemonCfg != nil && opts.FingerprintDaemons != nil {
			opts.FingerprintDaemons.Cancel(plan.daemonCfg.ProfileDir)
		}
	}
	select {
	case err := <-done:
		if err != nil {
			cancelDaemon()
			return fmt.Errorf("浏览器启动后异常退出: %w", err)
		}
	case <-ctx.Done():
		cancelDaemon()
		return ctx.Err()
	case <-time.After(250 * time.Millisecond):
	}
	return nil
}
