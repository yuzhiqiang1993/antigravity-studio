package network

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// 判定规则是体检的核心：探测结果组合到结论的映射必须可回归。
func TestNetworkDiagnosisRules(t *testing.T) {
	ok := checkOutcome{status: model.NetworkCheckOK, latency: 12 * time.Millisecond}
	fail := checkOutcome{status: model.NetworkCheckFail}
	skip := checkOutcome{status: model.NetworkCheckSkip}

	tests := []struct {
		name      string
		probes    probeSet
		proxies   bool
		wantIssue string
		wantState string
	}{
		{
			name:      "all layers healthy",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: ok, gateway: ok},
			wantState: model.NetworkCheckOK,
		},
		{
			name:      "system resolver intercepted while direct DNS works",
			probes:    probeSet{systemDNS: fail, directDNS: ok, directTLS: ok, gateway: ok},
			wantIssue: IssueSystemDNSIntercepted,
			wantState: model.NetworkCheckFail,
		},
		{
			name:      "both DNS paths broken but TLS reachable",
			probes:    probeSet{systemDNS: fail, directDNS: fail, directTLS: ok, gateway: ok},
			wantIssue: IssueDNSMisconfigured,
			wantState: model.NetworkCheckFail,
		},
		{
			// resolv.conf 不可读时直连 DNS 只能跳过，此时仍应把 DNS 判为异常。
			name:      "system resolver broken with DNS probe skipped",
			probes:    probeSet{systemDNS: fail, directDNS: skip, directTLS: ok, gateway: ok},
			wantIssue: IssueDNSMisconfigured,
			wantState: model.NetworkCheckFail,
		},
		{
			name:      "direct blocked but proxy configured",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, gateway: ok},
			proxies:   true,
			wantIssue: IssueNeedsProxy,
			wantState: model.NetworkCheckWarn,
		},
		{
			name:      "direct blocked without proxy",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, gateway: ok},
			wantIssue: IssueNoOutbound,
			wantState: model.NetworkCheckFail,
		},
		{
			// 全链路失败时，出网问题比 DNS 问题更根本。
			name:      "everything down reports outbound before DNS",
			probes:    probeSet{systemDNS: fail, directDNS: fail, directTLS: fail, gateway: fail},
			wantIssue: IssueNoOutbound,
			wantState: model.NetworkCheckFail,
		},
		{
			name:      "gateway down while internet works",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: ok, gateway: fail},
			wantIssue: IssueGatewayDown,
			wantState: model.NetworkCheckFail,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := conclude(tc.probes, tc.proxies, 1000)
			if got.Issue != tc.wantIssue || got.Status != tc.wantState {
				t.Fatalf("issue=%q status=%q, want %q %q", got.Issue, got.Status, tc.wantIssue, tc.wantState)
			}
			if len(got.Checks) != 4 {
				t.Fatalf("checks=%d, want 4", len(got.Checks))
			}
			// 证据必须保留耗时，前端要靠它展示「直连 12ms 正常」这类对照。
			if got.Checks[0].ID != "system_dns" || got.Checks[3].ID != "gateway" {
				t.Fatalf("unstable check order: %+v", got.Checks)
			}
			if tc.probes.systemDNS == ok && got.Checks[0].LatencyMs != 12 {
				t.Fatalf("latency lost: %+v", got.Checks[0])
			}
		})
	}
}

func TestNetworkDiagnosisProxyOutboundRules(t *testing.T) {
	ok := checkOutcome{status: model.NetworkCheckOK, latency: 42 * time.Millisecond}
	warn := checkOutcome{status: model.NetworkCheckWarn, latency: 50 * time.Millisecond, detail: "HTTP 429"}
	fail := checkOutcome{status: model.NetworkCheckFail, detail: "timeout"}

	cases := []struct {
		name      string
		probes    probeSet
		wantIssue string
		wantState string
	}{
		{
			name:      "direct blocked but proxy reaches Antigravity is ok",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, proxyOutbound: ok, gateway: ok},
			wantIssue: IssueProxyReady,
			wantState: model.NetworkCheckOK,
		},
		{
			name:      "direct blocked and proxy unreachable fails",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, proxyOutbound: fail, gateway: ok},
			wantIssue: IssueProxyUnreachable,
			wantState: model.NetworkCheckFail,
		},
		{
			name:      "direct blocked and proxy rate limited warns",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, proxyOutbound: warn, gateway: ok},
			wantIssue: IssueProxyRateLimited,
			wantState: model.NetworkCheckWarn,
		},
		{
			name:      "proxy ok but local gateway down reports gateway failure",
			probes:    probeSet{systemDNS: ok, directDNS: ok, directTLS: fail, proxyOutbound: ok, gateway: fail},
			wantIssue: IssueGatewayDown,
			wantState: model.NetworkCheckFail,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := conclude(tc.probes, true, 1000)
			if got.Issue != tc.wantIssue || got.Status != tc.wantState {
				t.Fatalf("issue=%q status=%q, want %q %q", got.Issue, got.Status, tc.wantIssue, tc.wantState)
			}
			if len(got.Checks) != 5 || got.Checks[3].ID != "proxy_outbound" || got.Checks[4].ID != "gateway" {
				t.Fatalf("unexpected checks layout: %+v", got.Checks)
			}
		})
	}
}

func TestNetworkDiagnosisGatewayPortMissingIsFailure(t *testing.T) {
	if outcome := probeGateway(t.Context(), 0); outcome.status != model.NetworkCheckFail {
		t.Fatalf("missing gateway port should fail, got %+v", outcome)
	}
}

func TestCleanAdviceStripsWrappingAndLimitsLength(t *testing.T) {
	if got := cleanAdvice("  \"关闭 DNS 代理后再试。\"\n"); got != "关闭 DNS 代理后再试。" {
		t.Fatalf("advice=%q", got)
	}
	long := ""
	for i := 0; i < aiAdviceLimit+50; i++ {
		long += "字"
	}
	if got := cleanAdvice(long); len([]rune(got)) != aiAdviceLimit {
		t.Fatalf("runes=%d, want %d", len([]rune(got)), aiAdviceLimit)
	}
}
