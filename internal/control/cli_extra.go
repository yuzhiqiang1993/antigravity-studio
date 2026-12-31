package control

import (
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func (c *cliContext) cmdAccountTags(args []string) int {
	const usage = "用法: studioctl account tags <list|create <tag>|rename <old> <new>|delete <tag> --confirm>"
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "list":
		return c.callAndEmit(http.MethodGet, wire.PathAccountsTags, nil)
	case "create":
		if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsTags, wire.AccountTagRequest{Action: "create", Tag: strings.TrimSpace(args[1])})
	case "rename":
		if len(args) != 3 || strings.TrimSpace(args[1]) == "" || strings.TrimSpace(args[2]) == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsTags, wire.AccountTagRequest{Action: "rename", Tag: strings.TrimSpace(args[1]), NewTag: strings.TrimSpace(args[2])})
	case "delete":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("account tags delete")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathAccountsTags, wire.AccountTagRequest{Action: "delete", Tag: target, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdAccountCleanInvalid(args []string) int {
	fs := newQuietFlagSet("account clean-invalid")
	confirm := fs.Bool("confirm", false, "确认清理失效账号")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl account clean-invalid [--confirm]")
	}
	return postAndEmit(c, wire.PathAccountsCleanInvalid, wire.ConfirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdHostLaunchPreview(args []string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("host launch-preview")
	verify := fs.Bool("verify", false, "同时执行启动配置真实探测")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError("用法: studioctl host launch-preview <app|ide|vscode|cli> [--verify]")
	}
	q := url.Values{"host": {target}}
	if *verify {
		q.Set("verify", "true")
	}
	return c.callAndEmit(http.MethodGet, wire.PathHostsLaunchPreview+"?"+q.Encode(), nil)
}

func (c *cliContext) cmdHostMigrateEnv(args []string) int {
	fs := newQuietFlagSet("host migrate-env")
	confirm := fs.Bool("confirm", false, "确认迁移共享外部环境变量")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl host migrate-env --confirm")
	}
	return postAndEmit(c, wire.PathHostsMigrateEnv, wire.ConfirmOnlyRequest{Confirm: *confirm})
}

func (c *cliContext) cmdModelsSync(args []string) int {
	fs := newQuietFlagSet("models sync")
	retry := fs.Bool("retry", false, "刷新代理连接池后重试上游同步")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法: studioctl models sync [--retry]")
	}
	return postAndEmit(c, wire.PathModelsSync, wire.ModelsSyncRequest{RetryUpstream: *retry})
}

func (c *cliContext) cmdBYOKModel(args []string) int {
	const usage = `用法:
  studioctl byok model update <binding_id> [--name TEXT] [--vendor TEXT] [--context-window N] [--output-limit N]
                               [--tools=true|false] [--vision=true|false] [--fast=true|false]
                               [--reasoning=true|false] [--reasoning-levels low,medium,high] [--auto-reasoning VALUE] [--thinking-budget N] [--min-thinking-budget N]
  studioctl byok model remove <binding_id> --confirm`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "update":
		return c.cmdBYOKModelUpdate(args[1:], usage)
	case "remove", "delete":
		target, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("byok model remove")
		confirm := fs.Bool("confirm", false, "")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathBYOKModelRemove, wire.RemoveModelRequest{BindingID: target, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdBYOKModelUpdate(args []string, usage string) int {
	target, flags := splitLeadingPositional(args)
	fs := newQuietFlagSet("byok model update")
	name := fs.String("name", "", "")
	vendor := fs.String("vendor", "", "")
	ctxWin := fs.Int64("context-window", 0, "")
	outLimit := fs.Int64("output-limit", 0, "")
	tools := fs.Bool("tools", false, "")
	vision := fs.Bool("vision", false, "")
	fast := fs.Bool("fast", false, "")
	reasoning := fs.Bool("reasoning", false, "")
	levels := fs.String("reasoning-levels", "", "")
	autoReasoning := fs.String("auto-reasoning", "", "")
	budget := fs.Int("thinking-budget", 0, "")
	minBudget := fs.Int("min-thinking-budget", 0, "")
	if err := fs.Parse(flags); err != nil {
		return c.emitFlagError(err)
	}
	target = singleTarget(target, fs.Args())
	if target == "" {
		return c.emitArgError(usage)
	}
	req := model.ControlBYOKModelUpdateRequest{BindingID: target}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			req.DisplayName = name
		case "vendor":
			req.Vendor = vendor
		case "context-window":
			req.ContextWindow = ctxWin
		case "output-limit":
			req.OutputLimit = outLimit
		case "tools":
			req.Tools = tools
		case "vision":
			req.Vision = vision
		case "fast":
			req.ShowFast = fast
		case "reasoning":
			req.Reasoning = reasoning
		case "reasoning-levels":
			list := wire.SplitComma(*levels)
			req.ReasoningLevels = &list
		case "auto-reasoning":
			req.AutoReasoning = autoReasoning
		case "thinking-budget":
			req.ThinkingBudget = budget
		case "min-thinking-budget":
			req.MinThinkingBudget = minBudget
		}
	})
	return postAndEmit(c, wire.PathBYOKModelUpdate, req)
}

func (c *cliContext) cmdSessionExtra(sub string, args []string, usage string) int {
	switch sub {
	case "subagents":
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			return c.emitArgError("用法: studioctl session subagents <session_id>")
		}
		return c.callAndEmit(http.MethodGet, wire.PathSessionSubagents+"?id="+url.QueryEscape(strings.TrimSpace(args[0])), nil)
	case "generate-title":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session generate-title")
		rejected := fs.String("rejected", "", "逗号分隔的已拒绝标题")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" {
			return c.emitArgError("用法: studioctl session generate-title <session_id> [--rejected t1,t2]")
		}
		return postAndEmit(c, wire.PathSessionGenerateTitle, wire.SessionGenerateTitleRequest{ID: target, RejectedTitles: wire.SplitComma(*rejected)})
	case "move":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session move")
		ws := fs.String("workspace", "", "目标工作区绝对路径")
		confirm := fs.Bool("confirm", false, "确认迁移工作区")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		if target == "" || strings.TrimSpace(*ws) == "" {
			return c.emitArgError("用法: studioctl session move <session_id> --workspace /path/to/dir --confirm")
		}
		return postAndEmit(c, wire.PathSessionMove, wire.SessionMoveRequest{ID: target, Workspace: *ws, Confirm: *confirm})
	case "delete":
		target, flags := splitLeadingPositional(args)
		fs := newQuietFlagSet("session delete")
		confirm := fs.Bool("confirm", false, "确认永久删除会话")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		target = singleTarget(target, fs.Args())
		ids := wire.SplitComma(target)
		if len(ids) == 0 {
			return c.emitArgError("用法: studioctl session delete <id1[,id2]> --confirm")
		}
		return postAndEmit(c, wire.PathSessionDelete, wire.SessionDeleteRequest{IDs: ids, Confirm: *confirm})
	case "workspace-import":
		fs := newQuietFlagSet("session workspace-import")
		path := fs.String("path", "", ".code-workspace 文件或目录路径")
		apply := fs.Bool("apply", false, "按推荐方案写入 Antigravity App 原生项目配置")
		confirm := fs.Bool("confirm", false, "确认执行写入")
		if err := fs.Parse(args); err != nil || fs.NArg() != 0 || strings.TrimSpace(*path) == "" {
			return c.emitArgError("用法: studioctl session workspace-import --path /path/to/workspace [--apply --confirm]")
		}
		return postAndEmit(c, wire.PathSessionWorkspaceImport, wire.WorkspaceImportRequest{Path: *path, Apply: *apply, Confirm: *confirm})
	default:
		return c.emitArgError(usage)
	}
}
