package providers

import (
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestToolProbeTimeoutBudget(t *testing.T) {
	cases := []struct {
		timeoutMs int64
		want      time.Duration
	}{
		{0, 45 * time.Second},
		{5000, 45 * time.Second},
		{15000, 45 * time.Second},
		{20000, 45 * time.Second},
		{25000, 55 * time.Second},
		{30000, 65 * time.Second},
		{120000, 65 * time.Second},
	}
	for _, tc := range cases {
		if got := toolProbeTimeout(model.Provider{RequestTimeoutMs: tc.timeoutMs}); got != tc.want {
			t.Errorf("toolProbeTimeout(%dms) = %v, want %v", tc.timeoutMs, got, tc.want)
		}
	}
}
