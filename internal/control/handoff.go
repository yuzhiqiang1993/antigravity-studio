package control

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const handoffReuseNotice = "相同会话、目标和项目会复用最近 64 条接力记录中的副本。Studio 重启或记录淘汰后，请先核对已有副本。"

type handoffRequest struct {
	ID      string `json:"id"`
	To      string `json:"to"`
	Project string `json:"project,omitempty"`
	Confirm bool   `json:"confirm"`
}

// 拒绝拼错或重复的目标字段，避免带确认的请求静默落到默认项目。
func (req *handoffRequest) UnmarshalJSON(raw []byte) error {
	type wire handoffRequest
	return jsonv2.Unmarshal(raw, (*wire)(req), jsonv2.RejectUnknownMembers(true))
}

type handoffProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type handoffResponse struct {
	Projects        []handoffProject `json:"projects,omitzero"`
	ID              string           `json:"id,omitempty"`
	To              string           `json:"to,omitempty"`
	Project         *handoffProject  `json:"project,omitempty"`
	Preview         bool             `json:"preview,omitempty"`
	Reused          bool             `json:"reused,omitempty"`
	NewSessionID    string           `json:"new_session_id,omitempty"`
	NeedsHostReload *bool            `json:"needs_host_reload,omitempty"`
	Verified        *bool            `json:"verified,omitempty"`
}

type handoffService interface {
	sessionEditor
	ListSessionHandoffProjects() []model.SessionHandoffProjectOption
	HandoffSession(model.SessionHandoffRequest) (*model.SessionHandoffResult, error)
}

func (c *cliContext) cmdSessionHandoff(args []string, usage string) int {
	fs := newQuietFlagSet("session handoff")
	var req handoffRequest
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
	if !req.valid() {
		return c.emitArgError(usage)
	}
	return postAndEmit(c, wire.PathSessionHandoff, req)
}

func handoffUUID(id string) bool {
	return len(id) == 36 && uuid.Validate(id) == nil
}

func (req handoffRequest) valid() bool {
	return handoffUUID(req.ID) &&
		(req.To == model.HostTypeApp || (req.To == model.HostTypeCLI && req.Project == ""))
}

var handoffProjectID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func safeHandoffProjects(options []model.SessionHandoffProjectOption) []handoffProject {
	counts := make(map[string]int, len(options))
	for _, p := range options {
		counts[p.ProjectID]++
	}
	projects := make([]handoffProject, 0, len(options))
	for _, p := range options {
		id, name := p.ProjectID, strings.TrimSpace(p.ProjectName)
		if counts[id] != 1 || !handoffProjectID.MatchString(id) || (!handoffUUID(id) && privateIssueText.MatchString(id)) {
			continue
		}
		if len(name) > 256 || strings.ContainsAny(name, `/\`) || strings.IndexFunc(name, unicode.IsControl) >= 0 || privateIssueText.MatchString(name) {
			name = "[已隐藏]"
		}
		projects = append(projects, handoffProject{ID: id, Name: name})
	}
	return projects
}

func (s *Server) handleSessionProjects(w http.ResponseWriter, r *http.Request) {
	sessionProjects(w, r, s.studioService)
}

func sessionProjects(w http.ResponseWriter, r *http.Request, svc handoffService) {
	if r.URL.RawQuery != "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "项目列表无需参数")
		return
	}
	out := handoffResponse{Projects: safeHandoffProjects(svc.ListSessionHandoffProjects())}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handleSessionHandoff(w http.ResponseWriter, r *http.Request) {
	s.handoffSession(w, r, s.studioService)
}

func sessionPool(source string) string {
	switch source {
	case model.SessionSourceCLI:
		return model.HostTypeCLI
	case model.SessionSourceStandaloneApp, model.SessionSourceIDE, model.SessionSourceVSCode:
		return model.HostTypeApp
	}
	return ""
}

func (s *Server) handoffSession(w http.ResponseWriter, r *http.Request, svc handoffService) {
	var req handoffRequest
	if err := decodeJSONBody(w, r, &req); err != nil || r.URL.RawQuery != "" || !req.valid() {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "需提供完整会话 UUID 和目标 cli 或 app，只有 app 可指定项目")
		return
	}
	sessionSetMu.Lock()
	defer sessionSetMu.Unlock()
	source, issue := exactSession(svc, req.ID)
	if issue != "" {
		writeError(w, http.StatusConflict, "SESSION_UNAVAILABLE", issue)
		return
	}
	if from := sessionPool(source.SourceType); from == "" || from == req.To {
		writeError(w, http.StatusConflict, "INVALID_HANDOFF_TARGET", "仅支持 CLI 和 App、IDE、VS Code 共享库之间的接力")
		return
	}
	out := handoffResponse{ID: req.ID, To: req.To, Preview: !req.Confirm}
	intent := model.SessionHandoffRequest{SessionID: req.ID, Target: model.SessionHandoffTargetCLI}
	if req.To == model.HostTypeApp {
		intent.Target = model.SessionHandoffTargetSharedApp
		options := svc.ListSessionHandoffProjects()
		projects := safeHandoffProjects(options)
		for _, project := range projects {
			if project.ID == req.Project {
				out.Project = &project
				intent.TargetProjectID = project.ID
				break
			}
		}
		if req.Project == "" && out.Preview && len(projects) > 0 {
			out.Projects = projects
		} else if out.Project == nil && (req.Project != "" || len(options) > 0) {
			writeError(w, http.StatusConflict, "HANDOFF_PROJECT_REQUIRED", "请通过 session projects 选择唯一有效的目标项目 ID")
			return
		}
	}
	if out.Preview {
		action := "确认后加 --confirm 执行"
		if len(out.Projects) > 0 {
			action = "请先用 --project 指定目标项目 ID，再预览并确认"
		} else if req.To == model.HostTypeApp && out.Project == nil {
			action = "未列出可选项目，将沿用原会话的工作区。确认后加 --confirm 执行"
		}
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out),
			Warnings:    []string{"仅预览，未写入。接力会将会话和附件复制到目标库，保留原会话。app 指 App、IDE 和 VS Code 共享库。", handoffReuseNotice},
			NextActions: []string{action}})
		return
	}
	if r.Context().Err() != nil {
		writeError(w, http.StatusRequestTimeout, "HANDOFF_CANCELED", "请求已取消，未执行接力")
		return
	}
	receipt, reused, err := s.cloneSession(svc, intent)
	if err != nil {
		writeError(w, http.StatusConflict, "HANDOFF_FAILED", "接力失败，请在 Studio 核对源会话是否支持跨端接力及目标项目是否可用")
		return
	}
	out.Reused, out.NewSessionID = reused, receipt.newID
	out.NeedsHostReload = &receipt.needsReload
	verified := false
	if receipt.matched {
		item, issue := exactSession(svc, receipt.newID)
		verified = issue == "" && sessionPool(item.SourceType) == req.To
	}
	out.Verified = &verified
	if !verified {
		writeEnvelope(w, http.StatusConflict, Envelope{Data: responseData(out), ErrorCode: "HANDOFF_UNVERIFIED",
			Error: "副本可能已写入，未能核对目标库、项目或新会话。请先在 Studio 核对，避免重复接力。"})
		return
	}
	env := Envelope{OK: true, Data: responseData(out), Warnings: []string{"已在本地会话列表核对副本，未验证客户端是否已显示。", handoffReuseNotice}}
	if receipt.needsReload {
		env.NextActions = []string{"创建时未收到客户端刷新回执，若仍未显示，请手动刷新目标客户端"}
	}
	writeEnvelope(w, http.StatusOK, env)
}

// 仅保存本次控制面运行期间最近的接力回执。先记下新 ID 再读回，索引暂不可见也不会重复克隆。
type handoffReceipt struct {
	request     model.SessionHandoffRequest
	newID       string
	matched     bool
	needsReload bool
}

func (s *Server) cloneSession(svc handoffService, req model.SessionHandoffRequest) (handoffReceipt, bool, error) {
	for _, receipt := range s.handoffs {
		if receipt.request == req {
			return receipt, true, nil
		}
	}
	result, err := svc.HandoffSession(req)
	if err != nil && result == nil {
		return handoffReceipt{}, false, err
	}
	receipt := handoffReceipt{request: req}
	if result != nil && handoffUUID(result.NewSessionID) && !strings.EqualFold(result.NewSessionID, req.SessionID) {
		receipt.newID, receipt.needsReload = result.NewSessionID, result.NeedsHostReload
		receipt.matched = err == nil && result.Target == req.Target && (req.TargetProjectID == "" || result.ProjectID == req.TargetProjectID)
	}
	s.handoffs = append(s.handoffs, receipt)
	if len(s.handoffs) > 64 {
		s.handoffs = s.handoffs[1:]
	}
	return receipt, false, nil
}
