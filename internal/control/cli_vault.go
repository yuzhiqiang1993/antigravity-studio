package control

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

const candidateUsage = `用法: studioctl browser proxy-candidates <list|add|update|delete> --account 账号ID或邮箱 [--account ...]
  list                         查询本机备选代理
  add    --proxy 地址 [--proxy 地址 ...]   向每个指定账号追加，保留原值并去重
  update --from 原地址 --proxy 新地址 --confirm
  delete --proxy 地址 [--proxy 地址 ...] --confirm
地址可用端口号（默认 http://127.0.0.1）或无账密的本机 HTTP/SOCKS5 URL。每号最多 64 条。
仅修改备选列表，不切换当前代理。查看密码保护可用 --book-password-env STUDIO_SYNC_BOOK_PASSWORD。`

func (c *cliContext) cmdBrowserCandidates(args []string) int {
	if len(args) == 0 || isHelpToken(args[0]) || len(args) == 2 && isHelpToken(args[1]) {
		fmt.Fprintln(c.stdout, candidateUsage)
		return 0
	}
	action := args[0]
	switch action {
	case "list", "add", "update", "delete":
	default:
		return c.emitArgError(candidateUsage)
	}
	var req wire.BrowserCandidatesRequest
	fs := newQuietFlagSet("browser proxy-candidates")
	fs.Var((*multiStringFlag)(&req.Accounts), "account", "")
	fs.Var((*multiStringFlag)(&req.Proxies), "proxy", "")
	fs.StringVar(&req.From, "from", "", "")
	fs.BoolVar(&req.Confirm, "confirm", false, "")
	env := fs.String("book-password-env", "", "")
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || len(req.Accounts) == 0 {
		return c.emitArgError(candidateUsage)
	}
	if *env != "" {
		if !strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil {
			return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
		}
	}
	return postAndEmit(c, wire.PathBrowserCandidates+action, req)
}

func (c *cliContext) cmdVault(args []string) int {
	const usage = `用法:
  studioctl vault list [--book-password-env STUDIO_SYNC_BOOK_PASSWORD]
  studioctl vault set <account_id|entry_id|email> [--status TEXT | --clear-status]
                      [--cooling-days N [--cooling-start UNIX|RFC3339] | --clear-cooling]
                      [--browser-mode managed_profile|system_profile|custom_browser|system_default --profile-id ID --browser ID --profile-dir DIR | --clear-browser]
                      [--book-password-env STUDIO_SYNC_BOOK_PASSWORD]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		fs := newQuietFlagSet("vault list")
		env := fs.String("book-password-env", "", "")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		var req wire.VaultTrackingListRequest
		if *env != "" && (!strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil) {
			return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
		}
		return postAndEmit(c, wire.PathVaultTrackingList, req)
	case "set":
		return c.cmdVaultSet(args[1:], usage)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdVaultSet(args []string, usage string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("vault set")
	status := fs.String("status", "", "")
	clearStatus := fs.Bool("clear-status", false, "")
	coolingDays := fs.Int("cooling-days", 0, "")
	coolingStart := fs.String("cooling-start", "", "")
	clearCooling := fs.Bool("clear-cooling", false, "")
	bMode := fs.String("browser-mode", "", "")
	profileID := fs.String("profile-id", "", "")
	browserID := fs.String("browser", "", "")
	profileDir := fs.String("profile-dir", "", "")
	clearBrowser := fs.Bool("clear-browser", false, "")
	env := fs.String("book-password-env", "", "")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError(usage)
	}
	req := wire.VaultTrackingUpdateRequest{}
	req.Target = target
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if *clearStatus {
		empty := ""
		req.Status = &empty
	} else if seen["status"] {
		req.Status = status
	}
	if *clearCooling {
		req.ClearCooling = true
	} else {
		if seen["cooling-days"] {
			req.CoolingDays = coolingDays
		}
		if seen["cooling-start"] {
			ts, err := parseCoolingStart(*coolingStart)
			if err != nil {
				return c.emitArgError("cooling-start 仅支持 Unix 秒时间戳、RFC3339 或 YYYY-MM-DD HH:MM:SS")
			}
			req.CoolingStart = &ts
		}
	}
	if *clearBrowser {
		req.ClearProfile = true
	} else if bt := buildLoginBrowserTarget(*bMode, *profileID, *browserID, *profileDir); bt != nil {
		req.Profile = bt
	}
	if *env != "" && (!strings.HasPrefix(*env, "STUDIO_SYNC_") || fillCLISyncEnvSecrets("", *env, nil, &req.PasswordBookMaster) != nil) {
		return c.emitArgError("请指定本机已设置的 STUDIO_SYNC_ 查看密码环境变量名")
	}
	return postAndEmit(c, wire.PathVaultTrackingUpdate, req)
}

func parseCoolingStart(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, fmt.Errorf("empty")
	}
	var sec int64
	if _, err := fmt.Sscan(trimmed, &sec); err == nil && sec > 0 && fmt.Sprintf("%d", sec) == trimmed {
		return sec, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, fmt.Errorf("invalid")
}
