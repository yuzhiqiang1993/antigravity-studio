package store_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/store"
)

func TestConfigStoreMigratesLegacyDefaultGoProxyPort(t *testing.T) {
	for _, tc := range []struct {
		name string
		port int
		want int
	}{
		{name: "previous default", port: 8345, want: model.DefaultGoProxyPort},
		{name: "custom port", port: 9000, want: 9000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			cfg := store.DefaultAppConfig()
			cfg.GoProxyPort = tc.port
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatalf("encode config: %v", err)
			}
			if err := os.WriteFile(paths.ConfigFile(), data, 0600); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cs, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatalf("load config: %v", err)
			}
			if got := cs.Get().GoProxyPort; got != tc.want {
				t.Fatalf("GoProxyPort = %d, want %d", got, tc.want)
			}

			data, err = os.ReadFile(paths.ConfigFile())
			if err != nil {
				t.Fatalf("read migrated config: %v", err)
			}
			var persisted model.AppConfig
			if err := json.Unmarshal(data, &persisted); err != nil {
				t.Fatalf("decode migrated config: %v", err)
			}
			if persisted.GoProxyPort != tc.want {
				t.Errorf("persisted GoProxyPort = %d, want %d", persisted.GoProxyPort, tc.want)
			}
		})
	}
}

func TestConfigStore_NewConfigUsesOfficialDefaultSubagentPolicy(t *testing.T) {
	if got := store.DefaultAppConfig().SubagentModelPolicy.Mode; got != model.SubagentModelModeOfficialDefault {
		t.Errorf("default subagent mode = %q, want %q", got, model.SubagentModelModeOfficialDefault)
	}

	paths := store.NewAppDataPaths(t.TempDir())
	cs, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("NewConfigStore: %v", err)
	}
	if got := cs.Get().SubagentModelPolicy.Mode; got != model.SubagentModelModeOfficialDefault {
		t.Errorf("new config subagent mode = %q, want %q", got, model.SubagentModelModeOfficialDefault)
	}

	data, err := os.ReadFile(paths.ConfigFile())
	if err != nil {
		t.Fatalf("read generated config: %v", err)
	}
	var persisted model.AppConfig
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("decode generated config: %v", err)
	}
	if got := persisted.SubagentModelPolicy.Mode; got != model.SubagentModelModeOfficialDefault {
		t.Errorf("persisted subagent mode = %q, want %q", got, model.SubagentModelModeOfficialDefault)
	}

	reloaded, err := store.NewConfigStore(paths)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if got := reloaded.Get().SubagentModelPolicy.Mode; got != model.SubagentModelModeOfficialDefault {
		t.Errorf("reloaded subagent mode = %q, want %q", got, model.SubagentModelModeOfficialDefault)
	}
}

func TestConfigStore_LoadPreservesExistingSubagentPolicy(t *testing.T) {
	for _, mode := range []model.SubagentModelMode{
		model.SubagentModelModeOfficialDefault,
		model.SubagentModelModeInherit,
		model.SubagentModelModeCustom,
	} {
		t.Run(mode, func(t *testing.T) {
			paths := store.NewAppDataPaths(t.TempDir())
			cfg := store.DefaultAppConfig()
			modelID := "user-selected-model"
			cfg.SubagentModelPolicy = model.SubagentModelPolicy{Mode: mode, ModelID: &modelID}
			original, err := json.MarshalIndent(cfg, "", "  ")
			if err != nil {
				t.Fatalf("encode existing config: %v", err)
			}
			if err := os.WriteFile(paths.ConfigFile(), original, 0600); err != nil {
				t.Fatalf("write existing config: %v", err)
			}

			cs, err := store.NewConfigStore(paths)
			if err != nil {
				t.Fatalf("load existing config: %v", err)
			}
			policy := cs.Get().SubagentModelPolicy
			if policy.Mode != mode {
				t.Errorf("loaded subagent mode = %q, want %q", policy.Mode, mode)
			}
			if policy.ModelID == nil || *policy.ModelID != modelID {
				t.Errorf("loaded subagent model ID = %v, want %q", policy.ModelID, modelID)
			}
			unchanged, err := os.ReadFile(paths.ConfigFile())
			if err != nil {
				t.Fatalf("read existing config after load: %v", err)
			}
			if !bytes.Equal(unchanged, original) {
				t.Error("loading existing config rewrote the file")
			}
		})
	}
}
