package requestctx

import (
	"strings"
	"testing"
)

func TestRequestMarkerBoundaries(t *testing.T) {
	padding := strings.Repeat("x", 2*maxCompressionScanChars+1)
	for _, tc := range []struct {
		name, body string
		state      ContextCompressionState
		step       int
	}{
		{"loose field", "{'ReQuEsTiD'\t:\n'AGENT/session/42','requestType':'search'}", CompressionStateNone, 42},
		{"escaped separators", `{"requestId":"agent\/abc\/0"}`, CompressionStateNone, 0},
		{"similar field", `{"myRequestId":"agent/s/123","requestType":"image_generation"}`, CompressionStateNone, -1},
		{"quoted history", `{"text":"\"requestType\":\"image_gen\""}`, CompressionStateNone, -1},
		{"monitoring before agent", `{"requestId":"agent/a/7","requestType":"AGENT_MONITORING"}`, CompressionStateAgentMonitoring, -1},
		{"tail before middle", `{"pad":"` + padding + `","requestId":"agent/s/2","more":"` + padding + `","requestId":"agent/s/3"}`, CompressionStateNone, 3},
		{"middle field", `{"pad":"` + padding + `","requestType": "image_gen","more":"` + padding + `"}`, CompressionStateImageGeneration, -1},
		{"truncated", `{"requestId":"checkpoint`, CompressionStateNone, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := DetectRequestPurpose([]byte(tc.body), "", "")
			step := -1
			if info.StepNumber != nil {
				step = *info.StepNumber
			}
			if info.CompressionState != tc.state || step != tc.step {
				t.Fatalf("state=%s step=%d, want %s / %d", info.CompressionState, step, tc.state, tc.step)
			}
		})
	}
}
