package control

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func (c *cliContext) cmdSession(args []string) int {
	const usage = `studioctl session list [--query TEXT] [--host app|ide|vscode|cli] [--days N]
studioctl session set <id> (--pin | --unpin | --title TEXT)
studioctl session subagents <id>
studioctl session generate-title <id> [--rejected t1,t2]
studioctl session move <id> --workspace /path/to/dir --confirm
studioctl session delete <id1[,id2]> --confirm
studioctl session workspace-import --path /path/to/workspace [--apply --confirm]
studioctl session projects
studioctl session handoff <id> --to cli|app [--project ID] [--confirm]
默认仅预览。app 指 App、IDE 和 VS Code 共享库，有项目时需指定项目 ID。
` + wire.HandoffReuseNotice
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch args[0] {
	case "projects":
		if len(args) != 1 {
			return c.emitArgError(usage)
		}
		return c.callAndEmit(http.MethodGet, wire.PathSessionProjects, nil)
	case "handoff":
		return c.cmdSessionHandoff(args[1:], usage)
	case "list":
		fs := newQuietFlagSet("session list")
		fs.String("query", "", "按标题、会话 ID 或工作区名查找")
		fs.String("host", "", "客户端")
		fs.String("days", "", "最近天数")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		q := url.Values{}
		fs.Visit(func(f *flag.Flag) { q.Set(f.Name, f.Value.String()) })
		return c.callAndEmit(http.MethodGet, wire.PathSessions+"?"+q.Encode(), nil)
	case "set":
		fs := newQuietFlagSet("session set")
		pin := fs.Bool("pin", false, "置顶")
		unpin := fs.Bool("unpin", false, "取消置顶")
		title := fs.String("title", "", "新标题")
		ids, err := parseInterspersedFlags(fs, args[1:])
		if err != nil || len(ids) != 1 || fs.NFlag() != 1 {
			return c.emitArgError(usage)
		}
		req := wire.SessionSetRequest{ID: ids[0]}
		if *pin || *unpin {
			req.Pinned = pin
		} else if strings.TrimSpace(*title) != "" {
			req.Title = title
		} else {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathSessionSet, req)
	case "subagents", "generate-title", "move", "delete", "workspace-import":
		return c.cmdSessionExtra(args[0], args[1:], usage)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdSessionHandoff(args []string, usage string) int {
	fs := newQuietFlagSet("session handoff")
	var req wire.HandoffRequest
	once := func(dst *string) func(string) error {
		return func(v string) error {
			if v == "" || *dst != "" {
				return errors.New("参数不能为空或重复")
			}
			*dst = v
			return nil
		}
	}
	fs.Func("to", "目标 cli 或 app", once(&req.To))
	fs.Func("project", "目标项目 ID", once(&req.Project))
	fs.BoolVar(&req.Confirm, "confirm", false, "确认创建副本")
	ids, err := parseInterspersedFlags(fs, args)
	if err != nil || len(ids) != 1 {
		return c.emitArgError(usage)
	}
	req.ID = ids[0]
	if !req.Valid() {
		return c.emitArgError(usage)
	}
	return postAndEmit(c, wire.PathSessionHandoff, req)
}
