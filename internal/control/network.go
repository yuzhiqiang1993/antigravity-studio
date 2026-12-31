package control

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type networkStatusResponse struct {
	GatewayPort    int                                 `json:"gateway_port"`
	GatewayRunning bool                                `json:"gateway_running"`
	Outbound       outboundSummary                     `json:"outbound_proxy"`
	HostLaunchEnv  bool                                `json:"host_launch_proxy_env_enabled"`
	Inspection     model.OutboundProxyInspection       `json:"inspection"`
	UpstreamHealth *sanitizedUpstreamHealth            `json:"upstream_health,omitempty"`
	CurrentNetwork *model.CurrentNetworkStatus         `json:"current_network,omitempty"`
	Diagnosis      *sanitizedNetworkDiagnosis          `json:"diagnosis,omitempty"`
	Assessment     *networkAssessment                  `json:"assessment,omitempty"`
	Regions        *model.AntigravityRegions           `json:"antigravity_regions,omitempty"`
	AccountEgress  map[string]model.EgressRegionResult `json:"account_proxy_egress,omitempty"`
}

type gatewayPortRequest struct {
	Port    int  `json:"port"`
	Confirm bool `json:"confirm"`
}

type gatewayPortResponse struct {
	Port    int  `json:"port"`
	Running bool `json:"running"`
}

type nodeCheckActionRequest struct {
	Action    string   `json:"action"` // start | cancel
	Direct    bool     `json:"direct,omitempty"`
	SourceIDs []string `json:"source_ids,omitempty"`
	KernelID  string   `json:"kernel_id,omitempty"`
	Ports     string   `json:"ports,omitempty"`
	RunID     int64    `json:"run_id,omitempty"`
}

type nodeCheckControlResponse struct {
	Sources  *model.NodeCheckSources `json:"sources,omitempty"`
	Snapshot model.NodeCheckSnapshot `json:"snapshot"`
}

func (s *Server) handleNetworkStatus(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	probe := strings.EqualFold(q.Get("probe"), "true") || q.Get("probe") == "1"
	diagnose := strings.EqualFold(q.Get("diagnose"), "true") || q.Get("diagnose") == "1"
	regions := strings.EqualFold(q.Get("regions"), "true") || q.Get("regions") == "1"
	accountEgress := strings.EqualFold(q.Get("account_egress"), "true") || q.Get("account_egress") == "1"

	cfg := s.studioService.GetConfig()
	info := s.studioService.GetAppInfo()
	upstream := sanitizeUpstreamHealth(s.studioService.GetUpstreamHealth())
	out := networkStatusResponse{
		GatewayPort:    info.ProxyPort,
		GatewayRunning: info.IsProxyRunning,
		Outbound:       redactOutbound(cfg.OutboundProxy),
		HostLaunchEnv:  cfg.IsHostLaunchProxyEnvEnabled(),
		Inspection:     s.studioService.InspectOutboundProxy(cfg.OutboundProxy),
		UpstreamHealth: upstream,
	}
	if probe {
		cur := s.studioService.ProbeCurrentNetwork()
		cur.AntigravityError, cur.GatewayDetail = "", ""
		out.CurrentNetwork = &cur
	}
	if diagnose {
		out.Diagnosis = sanitizeNetworkDiagnosis(s.studioService.DiagnoseNetwork())
	}
	out.Assessment = assessNetworkState(out.GatewayRunning, out.CurrentNetwork, out.UpstreamHealth, out.Diagnosis)
	if regions {
		reg := s.studioService.GetAntigravityRegions(false)
		reg.Error = ""
		out.Regions = &reg
	}
	if accountEgress {
		expected := map[string]model.AccountProxyConfig{}
		for _, acc := range s.studioService.GetAccounts() {
			if acc.ProxyConfig != nil && acc.ProxyConfig.Enabled {
				expected[acc.ID] = *acc.ProxyConfig
			}
		}
		if len(expected) > 0 {
			if res, err := s.studioService.DetectAccountProxyEgressRegions(expected); err == nil {
				clean := make(map[string]model.EgressRegionResult, len(res))
				for k, v := range res {
					v.Error = ""
					clean[k] = v
				}
				out.AccountEgress = clean
			}
		}
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(out)})
}

func (s *Server) handleGatewayPortSet(w http.ResponseWriter, r *http.Request) {
	var req gatewayPortRequest
	if err := decodeJSONBody(w, r, &req); err != nil || !model.ValidGoProxyPort(req.Port) {
		writeError(w, http.StatusBadRequest, "INVALID_PORT", fmt.Sprintf("本地网关端口需在 %d 到 %d 之间", model.MinGatewayPort, model.MaxTCPPort))
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusPreconditionRequired, "CONFIRMATION_REQUIRED",
			fmt.Sprintf("切换本地网关端口到 %d 会重启网关并短时中断在途请求，请确认后传入 confirm=true", req.Port),
			fmt.Sprintf("确认后运行: studioctl network gateway-port %d --confirm --json", req.Port))
		return
	}
	actual, err := s.studioService.RestartProxy(req.Port)
	if err != nil {
		writeError(w, http.StatusBadRequest, "GATEWAY_RESTART_FAILED", err.Error())
		return
	}
	service.EmitExternalControlAction(s.studioService, "gateway_port", fmt.Sprintf("外部 AI 已切换本地网关端口至 %d", actual), "")
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(gatewayPortResponse{Port: actual, Running: s.studioService.GetAppInfo().IsProxyRunning}),
		NextActions: []string{
			"已接入的客户端如需更新端口，请运行 studioctl host status --fresh 核对并按需重新 connect",
		},
	})
}

func sanitizeNodeSources(src model.NodeCheckSources) model.NodeCheckSources {
	out := model.NodeCheckSources{DirectAllowed: src.DirectAllowed, Profiles: src.Profiles}
	out.Kernels = make([]model.NodeCheckKernel, 0, len(src.Kernels))
	for _, k := range src.Kernels {
		// 不向控制面泄露本机二进制绝对路径，调用方仅引用内核 ID。
		out.Kernels = append(out.Kernels, model.NodeCheckKernel{ID: k.ID, Automatic: k.Automatic})
	}
	return out
}

func (s *Server) handleNodeCheckGet(w http.ResponseWriter, _ *http.Request) {
	sources := sanitizeNodeSources(s.studioService.DiscoverNodeSources())
	snap := s.studioService.GetNodeCheckSnapshot()
	writeEnvelope(w, http.StatusOK, Envelope{
		OK:   true,
		Data: responseData(nodeCheckControlResponse{Sources: &sources, Snapshot: snap}),
	})
}

func (s *Server) handleNodeCheckPost(w http.ResponseWriter, r *http.Request) {
	var req nodeCheckActionRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "节点体检参数格式无效")
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "start":
		snap, err := s.studioService.StartNodeCheck(model.NodeCheckRequest{
			Direct: req.Direct, SourceIDs: req.SourceIDs, KernelID: strings.TrimSpace(req.KernelID), Ports: strings.TrimSpace(req.Ports),
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, "NODE_CHECK_START_FAILED", err.Error())
			return
		}
		service.EmitExternalControlAction(s.studioService, "node_check_start", "外部 AI 已启动节点体检", "")
		writeEnvelope(w, http.StatusOK, Envelope{
			OK:          true,
			Data:        responseData(nodeCheckControlResponse{Snapshot: snap}),
			NextActions: []string{"节点体检在后台运行，请稍后运行 studioctl network node-check status --json 查看进度与推荐结果"},
		})
	case "cancel":
		snap := s.studioService.CancelNodeCheck(req.RunID)
		service.EmitExternalControlAction(s.studioService, "node_check_cancel", "外部 AI 已请求取消节点体检", "")
		writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(nodeCheckControlResponse{Snapshot: snap})})
	default:
		writeError(w, http.StatusBadRequest, "INVALID_ACTION", "action 仅支持 start 或 cancel")
	}
}

func (c *cliContext) cmdNetwork(args []string) int {
	const usage = `用法:
  studioctl network status [--probe] [--diagnose] [--regions] [--account-egress]
  studioctl network diagnose
  studioctl network gateway-port <port> --confirm
  studioctl network node-check status
  studioctl network node-check start [--direct | --sources id1,id2 | --ports 7890,7891] [--kernel ID]
  studioctl network node-check cancel [run_id]`
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		fs := newQuietFlagSet("network status")
		probe := fs.Bool("probe", false, "联网探测当前网络可达性与出口地区")
		diagnose := fs.Bool("diagnose", false, "运行 DNS/TLS/代理链路体检并生成结构化研判")
		regions := fs.Bool("regions", false, "返回官方支持地区名单")
		accEgress := fs.Bool("account-egress", false, "探测各账号专属代理出口地区")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		q := url.Values{}
		if *probe {
			q.Set("probe", "true")
		}
		if *diagnose {
			q.Set("diagnose", "true")
		}
		if *regions {
			q.Set("regions", "true")
		}
		if *accEgress {
			q.Set("account_egress", "true")
		}
		path := wire.PathNetworkStatus
		if len(q) > 0 {
			path += "?" + q.Encode()
		}
		return c.callAndEmit(http.MethodGet, path, nil)
	case "diagnose":
		if len(args) > 1 {
			return c.emitArgError(usage)
		}
		return c.callAndEmit(http.MethodGet, wire.PathNetworkStatus+"?probe=true&diagnose=true", nil)
	case "gateway-port":
		pos, flags := splitLeadingPositional(args[1:])
		fs := newQuietFlagSet("network gateway-port")
		confirm := fs.Bool("confirm", false, "确认切换端口并重启本地网关")
		if err := fs.Parse(flags); err != nil {
			return c.emitFlagError(err)
		}
		portStr := singleTarget(pos, fs.Args())
		port, err := strconv.Atoi(portStr)
		if err != nil {
			return c.emitArgError("用法: studioctl network gateway-port <port> --confirm")
		}
		return postAndEmit(c, wire.PathNetworkGatewayPort, gatewayPortRequest{Port: port, Confirm: *confirm})
	case "node-check":
		return c.cmdNodeCheck(args[1:], usage)
	default:
		return c.emitArgError(usage)
	}
}

func (c *cliContext) cmdNodeCheck(args []string, usage string) int {
	if len(args) == 0 || isHelpToken(args[0]) {
		fmt.Fprintln(c.stdout, usage)
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "status":
		return c.callAndEmit(http.MethodGet, wire.PathNetworkNodeCheck, nil)
	case "start":
		fs := newQuietFlagSet("network node-check start")
		direct := fs.Bool("direct", false, "直连检测")
		sources := fs.String("sources", "", "配置来源 ID，逗号分隔")
		kernel := fs.String("kernel", "", "已发现内核 ID")
		ports := fs.String("ports", "", "本机代理端口列表，逗号分隔")
		if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 {
			return c.emitArgError(usage)
		}
		return postAndEmit(c, wire.PathNetworkNodeCheck, nodeCheckActionRequest{
			Action: "start", Direct: *direct, SourceIDs: splitComma(*sources), KernelID: *kernel, Ports: *ports,
		})
	case "cancel":
		var runID int64
		if len(args) > 1 {
			n, err := strconv.ParseInt(strings.TrimSpace(args[1]), 10, 64)
			if err != nil {
				return c.emitArgError("run_id 必须为整数")
			}
			runID = n
		}
		return postAndEmit(c, wire.PathNetworkNodeCheck, nodeCheckActionRequest{Action: "cancel", RunID: runID})
	default:
		return c.emitArgError(usage)
	}
}
