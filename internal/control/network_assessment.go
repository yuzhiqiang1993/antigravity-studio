package control

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

type sanitizedUpstreamHealth struct {
	Status              string                   `json:"status"`
	Kind                model.UpstreamHealthKind `json:"kind,omitempty"`
	OutboundEndpoint    string                   `json:"outbound_endpoint,omitempty"`
	CachedModelCount    int                      `json:"cached_model_count"`
	ExpectedModelCount  int                      `json:"expected_model_count,omitempty"`
	ObservedModelCount  int                      `json:"observed_model_count,omitempty"`
	FromDiskCache       bool                     `json:"from_disk_cache,omitempty"`
	ConsecutiveFailures int                      `json:"consecutive_failures,omitempty"`
	CatalogHost         string                   `json:"catalog_host,omitempty"`
	CatalogAccountEmail string                   `json:"catalog_account_email,omitempty"`
	LastCheckedAt       int64                    `json:"last_checked_at,omitempty"`
	LastHealthyAt       int64                    `json:"last_healthy_at,omitempty"`
}

type sanitizedNetworkCheck struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms,omitempty"`
}

type sanitizedNetworkDiagnosis struct {
	Status    string                  `json:"status"`
	Issue     string                  `json:"issue,omitempty"`
	Checks    []sanitizedNetworkCheck `json:"checks,omitempty"`
	CheckedAt int64                   `json:"checked_at,omitempty"`
}

// networkAssessment 为 AI 与排障提供完全通用的结构化研判，帮助区分“可放心忽略的分流提示”与“需实际处理的链路故障”。
type networkAssessment struct {
	Severity         string   `json:"severity"` // ok | info | warning | error
	CanIgnore        bool     `json:"can_ignore"`
	ReasonCode       string   `json:"reason_code"`
	Summary          string   `json:"summary"`
	LikelyCauses     []string `json:"likely_causes,omitempty"`
	SafeWhen         []string `json:"safe_when,omitempty"`
	ActionNeededWhen []string `json:"action_needed_when,omitempty"`
	SuggestedChecks  []string `json:"suggested_checks,omitempty"`
}

func sanitizeUpstreamHealth(h model.UpstreamHealthStatus) *sanitizedUpstreamHealth {
	if h.Status == "" && h.Kind == "" && h.CachedModelCount == 0 && h.LastCheckedAt == 0 {
		return nil
	}
	h = service.SanitizeUpstreamHealth(h)
	return &sanitizedUpstreamHealth{
		Status:              h.Status,
		Kind:                h.Kind,
		OutboundEndpoint:    h.OutboundEndpoint,
		CachedModelCount:    h.CachedModelCount,
		ExpectedModelCount:  h.ExpectedModelCount,
		ObservedModelCount:  h.ObservedModelCount,
		FromDiskCache:       h.FromDiskCache,
		ConsecutiveFailures: h.ConsecutiveFailures,
		CatalogHost:         h.CatalogHost,
		CatalogAccountEmail: h.CatalogAccountEmail,
		LastCheckedAt:       h.LastCheckedAt,
		LastHealthyAt:       h.LastHealthyAt,
	}
}

func sanitizeNetworkDiagnosis(d model.NetworkDiagnosis) *sanitizedNetworkDiagnosis {
	checks := make([]sanitizedNetworkCheck, 0, len(d.Checks))
	for _, c := range d.Checks {
		checks = append(checks, sanitizedNetworkCheck{
			ID:        c.ID,
			Status:    c.Status,
			LatencyMs: c.LatencyMs,
		})
	}
	return &sanitizedNetworkDiagnosis{
		Status:    d.Status,
		Issue:     d.Issue,
		Checks:    checks,
		CheckedAt: d.CheckedAt,
	}
}

func assessNetworkState(
	gatewayRunning bool,
	cur *model.CurrentNetworkStatus,
	upstream *sanitizedUpstreamHealth,
	diag *sanitizedNetworkDiagnosis,
) *networkAssessment {
	if !gatewayRunning || (cur != nil && !cur.GatewayOK) {
		return &networkAssessment{
			Severity:   "error",
			CanIgnore:  false,
			ReasonCode: "gateway_down",
			Summary:    "本地代理网关未运行或无法响应，客户端将无法通过 Studio 转发请求。",
			LikelyCauses: []string{
				"本地网关端口被其他进程占用，或网关尚未启动完成。",
			},
			ActionNeededWhen: []string{"需要立即处理：确认端口占用或在用户同意后调整本地网关端口。"},
			SuggestedChecks:  []string{"运行 studioctl status --json 核对网关状态，必要时经用户确认后调整网关端口"},
		}
	}
	if upstream != nil && upstream.Kind == model.UpstreamHealthLocationUnsupported {
		return &networkAssessment{
			Severity:   "error",
			CanIgnore:  false,
			ReasonCode: "location_unsupported",
			Summary:    "上游已返回地区不支持信号，当前实际出口地区可能无法正常使用 Antigravity 服务。",
			LikelyCauses: []string{
				"当前全局代理出口或代理客户端分流规则把 Antigravity 上游请求送到了未支持的地区。",
			},
			ActionNeededWhen: []string{"真实对话或模型同步已受地区限制影响，需要切换至支持地区的节点或为受影响账号单独设置代理。"},
			SuggestedChecks: []string{
				"运行 studioctl network node-check status --json 检查可用节点来源",
				"核查代理客户端分流规则，确保 Google / Antigravity 上游流量走支持地区出口",
			},
		}
	}
	if cur != nil {
		return assessCurrentNetworkProbe(cur, upstream)
	}
	return assessWithoutLiveProbe(upstream, diag)
}

func assessCurrentNetworkProbe(cur *model.CurrentNetworkStatus, upstream *sanitizedUpstreamHealth) *networkAssessment {
	if issue := assessAntigravityReachability(cur.AntigravityStatus); issue != nil {
		return issue
	}
	switch cur.Status {
	case model.CurrentNetworkRegionMismatch:
		return assessRegionMismatch(upstream)
	case model.CurrentNetworkRestricted:
		return &networkAssessment{
			Severity:   "warning",
			CanIgnore:  false,
			ReasonCode: "region_unlisted_needs_verification",
			Summary:    "Google 匿名条款页识别的地区未在官方支持名单内，但 Antigravity 服务端点本身可达，请先核实真实对话是否受影响。",
			LikelyCauses: []string{
				"当前出口节点位于未支持地区，或代理按域名分流将 Google 条款页送到了非支持地区出口。",
				"浏览器登录态与 Studio 匿名探测（不带 Cookie）看到的国家/地区版本可能不一致。",
			},
			SafeWhen: []string{
				"真实对话持续成功、模型列表完整，且近期失败记录中没有地区不支持（location is not supported）或 403 拦截。",
			},
			ActionNeededWhen: []string{
				"实际对话出现地区不支持报错、403 拒绝或模型列表拉取残缺时，应切至支持地区节点或为对应账号设置专属代理。",
			},
			SuggestedChecks: []string{
				"运行 studioctl verify --host <client> --json 核对最近真实主对话",
				"运行 studioctl failure --json 确认是否有真实地区受限报错",
			},
		}
	default:
		if upstream != nil && (upstream.Status == model.UpstreamStatusUnhealthy || upstream.Status == model.UpstreamStatusDegraded) {
			return &networkAssessment{
				Severity:   "warning",
				CanIgnore:  false,
				ReasonCode: "upstream_health_degraded",
				Summary:    "匿名网络探测正常，但上游模型目录健康状态存在异常（如目录残缺或近期同步失败），建议进一步核查。",
				SuggestedChecks: []string{
					"运行 studioctl models sync --retry --json 复核官方模型目录同步",
					"运行 studioctl failure --json 查看近期真实请求失败原因",
				},
			}
		}
		return &networkAssessment{
			Severity:   "ok",
			CanIgnore:  true,
			ReasonCode: "healthy",
			Summary:    "本地网关、Antigravity 服务可达性与出口地区状态均正常，无需额外调整。",
		}
	}
}

func assessAntigravityReachability(status string) *networkAssessment {
	switch status {
	case model.AntigravityBlocked:
		return &networkAssessment{
			Severity:   "error",
			CanIgnore:  false,
			ReasonCode: "strict_proxy_blocked",
			Summary:    "已禁止代理失败回退直连，且当前没有可用的出站代理，所有上游请求会被拦截。",
			LikelyCauses: []string{
				"代理客户端尚未启动，或当前代理模式（auto/system/manual）未指向有效监听端口。",
			},
			ActionNeededWhen: []string{"需要检查本地代理软件是否运行，或调整全局出站代理模式并测试通过后保存。"},
			SuggestedChecks:  []string{"运行 studioctl proxy test 核对目标代理地址与端口"},
		}
	case model.AntigravityCertificate:
		return &networkAssessment{
			Severity:   "error",
			CanIgnore:  false,
			ReasonCode: "tls_certificate_error",
			Summary:    "访问官方服务端点时 TLS 证书校验失败，链路可能被中间设备或抓包代理拦截。",
			LikelyCauses: []string{
				"本地抓包工具、企业安全网关或代理启用了 TLS 解密，或系统时间偏差过大。",
			},
			ActionNeededWhen: []string{"需要排查抓包/MITM 代理或检查系统时钟，否则请求会持续失败。"},
			SuggestedChecks:  []string{"运行 studioctl network diagnose --json 排查具体失败项"},
		}
	case model.AntigravityUnreachable:
		return &networkAssessment{
			Severity:   "error",
			CanIgnore:  false,
			ReasonCode: "antigravity_unreachable",
			Summary:    "当前无法连接 Antigravity 官方服务端点，对话与刷新额度将受影响。",
			LikelyCauses: []string{
				"所选代理节点离线、代理端口未监听、DNS 异常，或当前网络环境无法直连上游。",
			},
			ActionNeededWhen: []string{"需要更换可用代理节点、检查代理模式，或运行节点体检筛选可达出口。"},
			SuggestedChecks: []string{
				"运行 studioctl network diagnose --json 定位 DNS、TLS 或代理链路问题",
				"运行 studioctl network node-check status --json 查看可筛选的节点来源",
			},
		}
	case model.AntigravityRateLimited:
		return &networkAssessment{
			Severity:   "warning",
			CanIgnore:  false,
			ReasonCode: "rate_limited",
			Summary:    "匿名探测触发了上游限流（HTTP 429），当前出口 IP 可能因共享度过高而被临时限制。",
			LikelyCauses: []string{
				"公共或高并发共享代理出口 IP 触发了 Google 的匿名速率限制。",
			},
			SafeWhen:         []string{"如果实际登录账号的主对话和额度刷新未受影响，可先观察。"},
			ActionNeededWhen: []string{"若对话频繁出现 429 或超时，建议切换到更干净、低负载的节点。"},
			SuggestedChecks: []string{
				"运行 studioctl verify --host <client> --json 与 studioctl failure --json 核实实际对话是否受影响",
				"必要时运行节点体检挑选更稳定的出口节点",
			},
		}
	default:
		return nil
	}
}

func assessRegionMismatch(upstream *sanitizedUpstreamHealth) *networkAssessment {
	upstreamBad := upstream != nil && (upstream.Status == model.UpstreamStatusUnhealthy || upstream.Status == model.UpstreamStatusDegraded)
	if upstreamBad {
		return &networkAssessment{
			Severity:   "warning",
			CanIgnore:  false,
			ReasonCode: "region_mismatch_with_upstream_issue",
			Summary:    "检测到两站地区不一致，同时上游目录存在降级或同步异常，建议结合失败记录排查实际分流规则。",
			LikelyCauses: []string{
				"代理按域名分流导致部分 Google 上游域名未走支持地区节点。",
			},
			ActionNeededWhen: []string{"上游同步或实际对话已出现异常，建议检查代理分流规则或更换稳定支持地区节点。"},
			SuggestedChecks: []string{
				"运行 studioctl failure --json 核查真实报错原因",
				"运行 studioctl models sync --retry --json 验证上游同步能否恢复",
			},
		}
	}
	return &networkAssessment{
		Severity:   "info",
		CanIgnore:  true,
		ReasonCode: "region_mismatch_split_routing",
		Summary:    "本地网关运行正常且 Antigravity 服务可达；黄灯提示多为代理按域名分流或匿名探测差异所致，只要真实对话正常，通常可以不用关注，也不代表账号异常或封号风险。",
		LikelyCauses: []string{
			"代理客户端的分流规则（Rule 模式）常将 Antigravity 与 Cloudflare 流量分往代理节点，却把 Google 服务条款页（policies.google.com）放走直连或另一出口。",
			"Studio 检测采用匿名无 Cookie 请求；浏览器若已登录 Google 账号或保存了地区 Cookie，显示的国家/地区版本往往与匿名 IP 探测不同。",
			"Cloudflare 与 Google 各自的 IP 地理库偶尔对同一出口 IP 的归属判定存在偏差。",
		},
		SafeWhen: []string{
			"上方 Antigravity 服务显示可达（reachable）且本地网关运行正常。",
			"通过 studioctl verify 确认近期真实主对话正常完成，且 studioctl failure 中无地区不支持或 403 拦截报错。",
		},
		ActionNeededWhen: []string{
			"实际发消息出现地区不支持（location is not supported）、403 拒绝或模型列表残缺。",
			"希望所有 Google 相关域名严格统一走同一出口时，可在代理软件中调整分流规则、使用节点体检选稳健节点，或仅给特定账号配置专属代理。",
		},
		SuggestedChecks: []string{
			"运行 studioctl verify --host <client> --json 确认最近真实主对话是否成功",
			"如用户反馈真实报错，再运行 studioctl failure --json 定位根因，不要仅凭地区不一致黄灯盲目修改全局代理",
		},
	}
}

func assessWithoutLiveProbe(upstream *sanitizedUpstreamHealth, diag *sanitizedNetworkDiagnosis) *networkAssessment {
	if diag != nil && diag.Status != model.NetworkCheckOK {
		return &networkAssessment{
			Severity:   "warning",
			CanIgnore:  false,
			ReasonCode: "diagnosis_" + diag.Issue,
			Summary:    "网络体检检测到链路异常（" + diag.Issue + "），建议结合联网探测与分项结果排查。",
			SuggestedChecks: []string{
				"运行 studioctl network diagnose --json 同时获取连通性、地区状态与体检明细",
			},
		}
	}
	if upstream != nil && (upstream.Status == model.UpstreamStatusUnhealthy || upstream.Status == model.UpstreamStatusDegraded) {
		return &networkAssessment{
			Severity:   "warning",
			CanIgnore:  false,
			ReasonCode: "upstream_health_degraded",
			Summary:    "本地网关正在运行，但上游健康状态存在告警；如用户反馈连接或地区问题，可在征得同意后执行联网诊断。",
			SuggestedChecks: []string{
				"征得同意后运行 studioctl network diagnose --json 做完整网络与地区研判",
				"运行 studioctl failure --json 核查近期真实失败记录",
			},
		}
	}
	return nil
}
