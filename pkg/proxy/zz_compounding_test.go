package proxy

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestAnthropicDoubleDerivationMatrix(t *testing.T) {
	cases := []struct {
		budget, limit, want int64
	}{
		{8192, 16384, 12288},
		{1024, 0, 5120},
		{2048, 0, 6144},
		{1024, 4096, 4096},
		{200, 0, 4096},
		{16384, 0, 20480},
	}
	for _, c := range cases {
		var outLimit *int64
		if c.limit > 0 {
			l := c.limit
			outLimit = &l
		}
		cfg := model.AppConfig{
			Providers: []model.Provider{{ID: "p", Protocol: model.ProtocolAnthropicMessages, Enabled: true}},
			ProviderModelBindings: []model.ProviderModelBinding{{
				BindingID: "b", ProviderConfigID: "p", ProviderModelID: "c", Enabled: true,
				TokenLimits:  model.ModelTokenLimits{OutputTokenLimit: outLimit},
				Capabilities: model.ModelCapabilities{Reasoning: model.ReasoningCapability{Supported: bp(true)}},
			}},
			ModelRouteVariants: []model.ModelRouteVariant{{
				VariantID: "v", BindingID: sptr("b"), Enabled: true,
				ReasoningProfile: &model.ReasoningProfile{
					BudgetTokens: intp(int(c.budget)),
				},
			}},
		}
		exec, err := ResolveExecution(cfg, &cfg.ModelRouteVariants[0], RequestParameterOverrides{})
		if err != nil {
			t.Fatalf("budget=%d: %v", c.budget, err)
		}
		final := anthropicMaxTokens(exec, exec.EffectiveBudget)
		if int64(final) != c.want {
			t.Errorf("budget=%d limit=%d: final=%d, want %d", c.budget, c.limit, final, c.want)
		}
	}
}

func intp(v int) *int { return &v }
