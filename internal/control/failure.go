package control

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

// 只投影允许交给外部 AI 的字段。请求 ID 也可能来自客户端请求头。
type failureResponse struct {
	ID             string `json:"id,omitempty"`
	Timestamp      int64  `json:"timestamp"`
	StatusCode     int    `json:"status_code"`
	ClientSource   string `json:"client_source,omitempty"`
	ModelID        string `json:"model_id,omitempty"`
	Reason         string `json:"reason"`
	NextStep       string `json:"next_step"`
	LaterSuccessAt int64  `json:"later_success_at,omitempty"`
}

var (
	errFailureNotFound = errors.New("未找到符合条件的失败记录")
	errFailureRead     = errors.New("无法读取本机活动日志")
	errFailureFilter   = errors.New("请检查记录 ID、宿主和模型筛选条件，宿主支持 app、ide、cli、vscode")
	// 与前端 failure.ts 一致，只回传 Studio 生成的记录格式，不回显任意请求头。
	failureRecordID = regexp.MustCompile(`^(req_([0-9]{13}_[a-f0-9]{16}|[0-9]{19}_[0-9]{1,20})|(opt|title)_[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12})$`)
	// 自定义名称可包含私密信息。保留常用模型及运行时占位符，其余仍可精确筛选。
	failureModelID = regexp.MustCompile(`(?i)^(MODEL_PLACEHOLDER_M[0-9]{1,4}|(gemini|claude|orchestrator|gpt|deepseek|qwen)` +
		`([._-]([0-9]{1,8}[a-z]?|pro|flash|lite|preview|latest|opus|sonnet|haiku|thinking|neon|carbon|hydrogen|argon|orchestrator|g1|` +
		`low|minimal|medium|mid|high|xhigh|x|max|tiered|disabled|mini|nano|codex|chat|reasoner|fast|v[0-9]|r[0-9])){0,8}(@default)?)$`)
)

func (c *cliContext) cmdFailure(args []string) int {
	fs := newQuietFlagSet("failure")
	query := url.Values{}
	for _, key := range []string{"id", "host", "model"} {
		fs.Func(key, "", func(v string) error { query.Add(key, v); return nil })
	}
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return c.emitArgError("用法：studioctl failure [--id ID] [--host app] [--model ID] --json")
	}
	return c.callAndEmit(http.MethodGet, wire.PathFailure+"?"+query.Encode(), nil)
}

func (s *Server) handleFailure(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	for key, values := range q {
		if (key != "id" && key != "host" && key != "model") || len(values) != 1 || values[0] == "" {
			err = errFailureFilter
		}
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", errFailureFilter.Error())
		return
	}
	result, err := s.lookupFailure(q.Get("id"), q.Get("host"), q.Get("model"))
	switch err {
	case errFailureFilter:
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
	case errFailureNotFound:
		hint := "默认只查最近 24 小时。可在活动日志中找到失败记录，指定完整 ID 再查。"
		if q.Has("id") {
			hint = "请确认 ID 对应的是失败记录，且日志尚未清理、宿主和模型筛选一致。"
		}
		writeError(w, http.StatusNotFound, "FAILURE_NOT_FOUND", err.Error(), hint)
	case nil:
		writeEnvelope(w, http.StatusOK, Envelope{
			OK: true, Data: responseData(result),
			NextActions: []string{"在同一宿主用同一模型重试一条简短消息，再到活动日志确认新请求成功且没有中断。"},
		})
	default:
		writeError(w, http.StatusInternalServerError, "FAILURE_LOOKUP_FAILED", errFailureRead.Error())
	}
}

func (s *Server) lookupFailure(id, host, modelID string) (failureResponse, error) {
	kind := model.HostEmailKey(model.NormalizeCoreHostType(host))
	if (host != "" && kind == "") || len(id) > 128 || strings.TrimSpace(id) != id ||
		len(modelID) > 256 || strings.TrimSpace(modelID) != modelID {
		return failureResponse{}, errFailureFilter
	}
	row, err := service.LookupControlFailure(s.studioService, id, kind, modelID)
	if err != nil {
		return failureResponse{}, errFailureRead
	}
	if row == nil {
		return failureResponse{}, errFailureNotFound
	}
	result := failureResponse{Timestamp: row.Timestamp, StatusCode: row.StatusCode, LaterSuccessAt: row.LaterSuccessAt}
	if failureRecordID.MatchString(row.ID) {
		result.ID = row.ID
	}
	result.ClientSource = model.HostEmailKey(model.NormalizeCoreHostType(row.ClientSource))
	if row.ClientSource == "studio" {
		result.ClientSource = "studio"
	}
	if id := model.NormalizeModelID(row.ModelID); failureModelID.MatchString(id) {
		result.ModelID = id
	}
	result.Reason, result.NextStep = explainFailure(row.StatusCode, row.ErrorSource)
	if row.LaterSuccessAt > 0 {
		result.Reason += " 同一宿主和模型之后有成功记录，但不能确认是这次请求重试成功。"
	}
	return result, nil
}

func explainFailure(code int, source string) (string, string) {
	switch {
	case source == model.ErrorSourceRequestCancelled || code == 499:
		return "请求在完成前被取消了。", "如果你没有主动停止，请保持客户端连接，检查是否还会中断。"
	case source == "ACCOUNT_POOL_PREFLIGHT":
		return "发送前，账号池没有选到能用这个模型的账号。", "在账号页检查模型权限、剩余额度和冷却状态。"
	case code == http.StatusTooManyRequests:
		return "这次请求受限，单凭 429 无法判断额度是否用完。", "先暂停连续请求，稍后再试。若仍受限，再查模型额度和重置时间。"
	case source == model.ErrorSourceUpstreamAuth || code == 401 || code == 403:
		return "身份验证未通过，或当前账号没有访问权限。", "检查登录状态和模型权限。自带密钥的模型请在服务商处核对授权。"
	case source == model.ErrorSourceUpstreamTimeout || source == "TIMEOUT" || code == 408 || code == 504:
		return "等待回复超时了。", "先检查网络和代理是否可用，再用短消息试一次。"
	case source == model.ErrorSourceUpstreamTransport || source == "TRANSPORT":
		return "Studio 与上游服务的连接失败或中断了。", "在网络设置中检查连接和代理。"
	case source == model.ErrorSourceDownstreamTransport:
		return "Studio 向客户端发送回复时连接中断了。", "检查客户端是否仍在运行，并保持连接。"
	case source == model.ErrorSourceUpstreamProtocol || source == "PROTOCOL" || source == model.ErrorSourceStudioAdapter:
		return "Studio 没能按预期格式处理请求或回复。", "核对模型和服务商的接口协议，再试一条纯文本消息。"
	case source == model.ErrorSourceStudioProxy:
		return "本机网关未能转发这次请求。", "检查宿主接入状态和该模型的路由设置。"
	case code >= 500:
		return "服务处理这次请求时出错了。", "稍后再试。若多次失败，检查服务商状态和网络连接。"
	case code >= 400:
		return "服务没有接受这次请求。", "核对模型是否可用，再去掉附件和工具试一次。"
	default:
		return "日志记录了异常，请求未正常完成。", "检查客户端连接，再用一条短消息确认能否收到完整回复。"
	}
}
