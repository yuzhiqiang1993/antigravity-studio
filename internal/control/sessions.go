package control

import (
	"cmp"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type sessionSetRequest struct {
	ID     string  `json:"id"`
	Pinned *bool   `json:"pinned,omitempty"`
	Title  *string `json:"title,omitempty"`
}

type sessionsResponse struct {
	Items                     []sessionSummary `json:"items"`
	SourceDetectionIncomplete bool             `json:"source_detection_incomplete"`
	Truncated                 bool             `json:"truncated,omitempty"`
	Changed                   *bool            `json:"changed,omitempty"`
}

type sessionSummary struct {
	ID                   string   `json:"id"`
	Title                string   `json:"title"`
	SourceHosts          []string `json:"source_hosts"`
	SourceInferredHosts  []string `json:"source_inferred_hosts,omitempty"`
	UpdatedAtEpochMillis int64    `json:"updated_at_epoch_millis"`
	Pinned               bool     `json:"pinned"`
}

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
` + handoffReuseNotice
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
		req := sessionSetRequest{ID: ids[0]}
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

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	for key, values := range q {
		if (key != "query" && key != "host" && key != "days") || len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			err = fmt.Errorf("会话筛选条件无效")
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "只支持 query、host 和 days，筛选条件不能为空或重复")
		return
	}
	filter := model.SessionFilter{Query: strings.ToLower(strings.TrimSpace(q.Get("query")))}
	if q.Has("host") {
		host := model.NormalizeCoreHostType(q.Get("host"))
		switch host {
		case "":
			writeError(w, http.StatusBadRequest, "INVALID_HOST", "客户端仅支持 app、ide、vscode、cli")
			return
		case model.HostTypeApp:
			host = model.SessionSourceStandaloneApp
		case model.HostTypeExtension:
			host = model.SessionSourceVSCode
		}
		filter.SourceType = &host
	}
	var since int64
	if q.Has("days") {
		days, err := strconv.ParseUint(q.Get("days"), 10, 16)
		if err != nil || days == 0 {
			writeError(w, http.StatusBadRequest, "INVALID_DAYS", "days 需为正整数，最多 65535 天")
			return
		}
		since = time.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
	}
	catalog, err := s.studioService.GetSessionsWithStatus(filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SESSION_READ_FAILED", "未能读取会话列表")
		return
	}
	// Studio 列表默认置顶优先，查找上次聊天时只看更新时间。
	slices.SortFunc(catalog.Items, func(a, b model.SessionItem) int {
		return cmp.Or(cmp.Compare(b.UpdatedAtEpochMillis, a.UpdatedAtEpochMillis), cmp.Compare(a.ID, b.ID))
	})
	out := sessionsResponse{Items: []sessionSummary{}, SourceDetectionIncomplete: catalog.SourceDetectionIncomplete}
	for _, item := range catalog.Items {
		if item.UpdatedAtEpochMillis < since {
			break
		}
		// 不允许通过关键词猜测隐藏的正文或凭据。ID 和工作区名仍可匹配。
		if filter.Query != "" && hiddenSessionTitle(item) && !strings.Contains(strings.ToLower(item.ID), filter.Query) &&
			!strings.Contains(strings.ToLower(item.WorkspaceName), filter.Query) {
			continue
		}
		if len(out.Items) == 20 {
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, summarizeSession(item))
	}
	env := Envelope{OK: true, Data: responseData(out)}
	if out.SourceDetectionIncomplete {
		env.Warnings = []string{"会话来源检测不完整，未匹配到的会话仍可能存在。"}
	}
	writeEnvelope(w, http.StatusOK, env)
}

func hiddenSessionTitle(item model.SessionItem) bool {
	return item.TitleFromContent || strings.ContainsAny(item.Title, `/\`) || privateIssueText.MatchString(item.Title)
}

func summarizeSession(item model.SessionItem) sessionSummary {
	hosts := func(sources []string) []string {
		out := slices.Clone(sources)
		for i, source := range out {
			if source == model.SessionSourceStandaloneApp {
				out[i] = model.HostTypeApp
			}
		}
		return out
	}
	title := item.Title
	if hiddenSessionTitle(item) {
		title = "[已隐藏]"
	} else if text := []rune(title); len(text) > 120 {
		title = string(text[:120]) + "…"
	}
	return sessionSummary{ID: item.ID, Title: title, SourceHosts: hosts(item.SourceHosts),
		SourceInferredHosts: hosts(item.SourceInferredHosts), UpdatedAtEpochMillis: item.UpdatedAtEpochMillis, Pinned: item.IsPinned}
}

type sessionEditor interface {
	GetSessionsWithStatus(model.SessionFilter) (model.SessionCatalogResult, error)
	TogglePinSession(string) error
	RenameSession(string, string) error
}

// 底层只提供翻转操作，控制面必须串行检查和更新，避免两次相同的置顶请求互相抵消。
var sessionSetMu sync.Mutex

func (s *Server) handleSessionSet(w http.ResponseWriter, r *http.Request) {
	var req sessionSetRequest
	if err := decodeJSONBody(w, r, &req); err != nil || strings.TrimSpace(req.ID) == "" || (req.Pinned == nil) == (req.Title == nil) {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "请指定完整会话 ID，并且只设置 pinned 或 title 其中一项")
		return
	}
	if req.Title != nil {
		*req.Title = strings.TrimSpace(*req.Title)
		if *req.Title == "" || strings.ContainsAny(*req.Title, "\r\n") {
			writeError(w, http.StatusBadRequest, "INVALID_TITLE", "请提供非空的单行标题")
			return
		}
	}
	sessionSetMu.Lock()
	defer sessionSetMu.Unlock()
	updateSession(w, s.studioService, req)
}

func exactSession(svc sessionEditor, id string) (model.SessionItem, string) {
	catalog, err := svc.GetSessionsWithStatus(model.SessionFilter{Query: id})
	if err != nil || catalog.SourceDetectionIncomplete {
		return model.SessionItem{}, "未能完整读取会话来源，请稍后重试"
	}
	var found model.SessionItem
	for _, item := range catalog.Items {
		if item.ID != id {
			continue
		}
		if found.ID != "" || item.SourceDetectionIncomplete || len(item.SourceHosts) != 1 || item.SourceHosts[0] != item.SourceType {
			return model.SessionItem{}, "无法唯一确定会话来源，请在 Studio 中核对"
		}
		found = item
	}
	if found.ID == "" {
		return found, "未找到对应会话，请从列表复制完整 ID"
	}
	return found, ""
}

func updateSession(w http.ResponseWriter, svc sessionEditor, req sessionSetRequest) {
	before, issue := exactSession(svc, req.ID)
	if issue != "" {
		writeError(w, http.StatusConflict, "SESSION_UNAVAILABLE", issue)
		return
	}
	matches := func(item model.SessionItem) bool {
		if req.Pinned != nil {
			return item.IsPinned == *req.Pinned
		}
		return !item.TitleFromContent && item.Title == *req.Title
	}
	changed := !matches(before)
	var err error
	if changed {
		if req.Pinned != nil {
			err = svc.TogglePinSession(req.ID)
		} else {
			err = svc.RenameSession(req.ID, *req.Title)
		}
	}
	after, issue := exactSession(svc, req.ID)
	if err != nil || issue != "" || after.SourceType != before.SourceType || !matches(after) {
		writeError(w, http.StatusConflict, "SESSION_UPDATE_UNVERIFIED", "会话可能已部分更新，未能完整确认，请重新查询后核对")
		return
	}
	out := sessionsResponse{Items: []sessionSummary{summarizeSession(after)}, Changed: &changed}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}
