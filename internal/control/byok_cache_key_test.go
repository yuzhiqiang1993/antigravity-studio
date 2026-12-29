package control

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

func seedPromptCacheProvider(t *testing.T, protocol string) *testControlHarness {
	t.Helper()
	h := newTestControlHarness(t)
	if err := h.configStore.Update(func(c *model.AppConfig) error {
		c.Providers = []model.Provider{{ID: "p", Name: "Provider", Protocol: protocol, BaseURL: "https://example.invalid/v1", Enabled: true}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestBYOKPromptCacheKeyConfiguration(t *testing.T) {
	for _, protocol := range []string{model.ProtocolOpenAIChatCompletions, model.ProtocolOpenAIResponses} {
		t.Run(protocol, func(t *testing.T) {
			h := seedPromptCacheProvider(t, protocol)
			check := func(env Envelope, want bool) {
				t.Helper()
				if !env.OK {
					t.Fatal(env.Error)
				}
				var result struct {
					Provider struct {
						SendPromptCacheKey *bool `json:"send_prompt_cache_key"`
					} `json:"provider"`
				}
				if err := json.Unmarshal(env.Data, &result); err != nil {
					t.Fatal(err)
				}
				flag := result.Provider.SendPromptCacheKey
				if flag == nil || *flag != want {
					t.Fatalf("summary flag=%v, want %t", flag, want)
				}
				cfg, err := store.NewConfigStore(h.paths)
				if err != nil {
					t.Fatal(err)
				}
				if got := cfg.Get().Providers[0].SendPromptCacheKey; got != want {
					t.Fatalf("persisted flag=%t, want %t", got, want)
				}
			}
			check(h.cliResult(t, "byok", "upsert", "--id", "p", "--send-prompt-cache-key=true"), true)
			check(h.cliResult(t, "byok", "upsert", "--id", "p", "--name", "CLI rename"), true)
			check(h.mcpResult(t, "studio_byok_upsert", `{"provider_id":"p","name":"Renamed"}`), true)
			check(h.mcpResult(t, "studio_byok_upsert", `{"provider_id":"p","send_prompt_cache_key":false}`), false)
			check(h.cliResult(t, "byok", "upsert", "--id", "p", "--name", "Renamed again"), false)
			check(h.mcpResult(t, "studio_byok_upsert", `{"provider_id":"p","send_prompt_cache_key":true}`), true)
			check(h.cliResult(t, "byok", "upsert", "--id", "p", "--send-prompt-cache-key=false"), false)
		})
	}
}

func TestBYOKPromptCacheKeyRejectsOtherProtocols(t *testing.T) {
	for _, protocol := range []string{model.ProtocolAnthropicMessages, model.ProtocolGeminiGenerateContent} {
		t.Run(protocol, func(t *testing.T) {
			h := seedPromptCacheProvider(t, model.ProtocolOpenAIChatCompletions)
			if err := h.configStore.Update(func(c *model.AppConfig) error { c.Providers[0].SendPromptCacheKey = true; return nil }); err != nil {
				t.Fatal(err)
			}
			request := fmt.Sprintf(`{"provider_id":"p","protocol":%q,"send_prompt_cache_key":true}`, protocol)
			if env := h.mcpResult(t, "studio_byok_upsert", request); env.OK {
				t.Fatal("enabled cache key on unsupported protocol")
			}
			if got := h.configStore.Get().Providers[0]; got.Protocol != model.ProtocolOpenAIChatCompletions || !got.SendPromptCacheKey {
				t.Fatal("rejected update changed configuration")
			}
			request = fmt.Sprintf(`{"provider_id":"p","protocol":%q}`, protocol)
			if env := h.mcpResult(t, "studio_byok_upsert", request); !env.OK {
				t.Fatal(env.Error)
			}
			if got := h.configStore.Get().Providers[0]; got.Protocol != protocol || got.SendPromptCacheKey {
				t.Fatal("protocol switch retained incompatible cache key flag")
			}
		})
	}
}

func TestMCPAdvertisesPromptCacheKeyOption(t *testing.T) {
	for _, tool := range mcpToolDefinitions() {
		if tool.Name == "studio_byok_upsert" {
			if tool.InputSchema.Properties["send_prompt_cache_key"].Type != "boolean" {
				t.Fatal("missing boolean cache key option")
			}
			return
		}
	}
	t.Fatal("missing BYOK tool")
}
