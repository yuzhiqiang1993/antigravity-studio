package control

import (
	"flag"
	"fmt"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *cliContext) cmdAccountCheck(args []string) int {
	target, flags := splitLeadingPositional(args)
	req := wire.AccountCheckRequest{Target: target}
	fs := newQuietFlagSet("account check")
	fs.StringVar(&req.Model, "model", "", "具体官方模型 ID")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	if target == "" && fs.NArg() == 1 {
		req.Target = fs.Arg(0)
	}
	if strings.TrimSpace(req.Target) == "" || target != "" && fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl account check <id|email> [--model ID]")
	}
	return postAndEmit(c, wire.PathAccountCheck, req)
}

func (c *cliContext) cmdAccountAvailability(args []string) int {
	if len(args) != 1 || isHelpToken(args[0]) {
		return c.emitArgError("用法: studioctl account availability <id|email>")
	}
	return postAndEmit(c, wire.PathAccountsAvailability, wire.AccountAvailabilityRequest{Target: strings.TrimSpace(args[0])})
}

func (c *cliContext) cmdAccountClaimReset(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account claim-reset")
	resetID := fs.String("reset-id", "", "预存重置券 reset_id")
	confirm := fs.Bool("confirm", false, "确认核销")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" || strings.TrimSpace(*resetID) == "" {
		return c.emitArgError("用法: studioctl account claim-reset <id|email> --reset-id ID --confirm")
	}
	return postAndEmit(c, wire.PathAccountsClaimReset, wire.AccountClaimResetRequest{
		Target: target, ResetID: strings.TrimSpace(*resetID), Confirm: *confirm,
	})
}

func (c *cliContext) cmdAccountRevoke(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("account revoke")
	confirm := fs.Bool("confirm", false, "确认撤销 Google 授权")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl account revoke <id|email> --confirm")
	}
	return postAndEmit(c, wire.PathAccountsRevoke, wire.AccountRevokeRequest{Target: target, Confirm: *confirm})
}

func (c *cliContext) cmdAccountWake(args []string) int {
	const usage = `用法:
  studioctl account wake status
  studioctl account wake quick <id|email> [--targets gemini,claude] [--prompt TEXT] --confirm
  studioctl account wake start [--account ID ...] [--targets gemini,claude] [--concurrency N] [--prompt TEXT] [--gemini-model ID] [--claude-model ID] --confirm
  studioctl account wake stop [id|email]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsWake, nil)
	case "quick":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("account wake quick")
		targets := fs.String("targets", "gemini", "")
		prompt := fs.String("prompt", "", "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsWake, wire.AccountWakeRequest{
			Action: "quick", Target: target, Targets: wire.SplitComma(*targets), Prompt: *prompt, Confirm: *confirm,
		})
	case "start":
		fs := newQuietFlagSet("account wake start")
		var accounts multiStringFlag
		fs.Var(&accounts, "account", "")
		targets := fs.String("targets", "gemini", "")
		prompt := fs.String("prompt", "", "")
		concurrency := fs.Int("concurrency", 0, "")
		geminiModel := fs.String("gemini-model", "", "")
		claudeModel := fs.String("claude-model", "", "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsWake, wire.AccountWakeRequest{
			Action: "start", Accounts: accounts, Targets: wire.SplitComma(*targets), Prompt: *prompt,
			Concurrency: *concurrency, GeminiModel: *geminiModel, ClaudeModel: *claudeModel, Confirm: *confirm,
		})
	case "stop":
		target := ""
		if len(args) > 1 {
			target = strings.TrimSpace(args[1])
		}
		return postAndEmit(c, wire.PathAccountsWake, wire.AccountWakeRequest{Action: "stop", Target: target})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdAccountClaudeScreen(args []string) int {
	const usage = `用法:
  studioctl account claude-screen status
  studioctl account claude-screen start [--account ID ...] [--models id1,id2] [--rounds N] [--concurrency N] --confirm
  studioctl account claude-screen stop
  studioctl account claude-screen apply --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsClaudeScreen, nil)
	case "start":
		fs := newQuietFlagSet("account claude-screen start")
		var accounts multiStringFlag
		fs.Var(&accounts, "account", "")
		models := fs.String("models", "", "")
		rounds := fs.Int("rounds", 1, "")
		concurrency := fs.Int("concurrency", 2, "")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsClaudeScreen, wire.AccountClaudeScreenRequest{
			Action: "start", Accounts: accounts, ModelIDs: wire.SplitComma(*models),
			Rounds: *rounds, Concurrency: *concurrency, Confirm: *confirm,
		})
	case "stop":
		return postAndEmit(c, wire.PathAccountsClaudeScreen, wire.AccountClaudeScreenRequest{Action: "stop"})
	case "apply":
		fs := newQuietFlagSet("account claude-screen apply")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsClaudeScreen, wire.AccountClaudeScreenRequest{Action: "apply", Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func bindLoginBrowserTargetFlags(fs *flag.FlagSet) (*string, *string, *string, *string, *bool) {
	mode := fs.String("browser-mode", "", "拉起登录的浏览器模式: system_default|managed_profile|system_profile|custom_browser")
	profileID := fs.String("profile-id", "", "托管浏览器 Profile ID")
	browserID := fs.String("browser", "", "系统或自定义浏览器 ID")
	profileDir := fs.String("profile-dir", "", "系统浏览器 Profile 目录名")
	autoBind := fs.Bool("auto-bind", false, "新账号登录成功后自动绑定该浏览器环境")
	return mode, profileID, browserID, profileDir, autoBind
}

func buildLoginBrowserTarget(mode, profileID, browserID, profileDir string) *model.BrowserLaunchTarget {
	m := strings.TrimSpace(mode)
	pid := strings.TrimSpace(profileID)
	bid := strings.TrimSpace(browserID)
	pdir := strings.TrimSpace(profileDir)
	if m == "" && pid == "" && bid == "" && pdir == "" {
		return nil
	}
	if m == "" && pid != "" {
		m = model.BrowserTargetManagedProfile
	}
	return &model.BrowserLaunchTarget{Mode: m, ProfileID: pid, BrowserID: bid, ProfileDirectory: pdir}
}
