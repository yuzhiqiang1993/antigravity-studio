package control

import (
	"fmt"
	"net/http"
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

type gatewayPortResponse struct {
	Port    int  `json:"port"`
	Running bool `json:"running"`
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
	var req wire.GatewayPortRequest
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
	var req wire.NodeCheckActionRequest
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
