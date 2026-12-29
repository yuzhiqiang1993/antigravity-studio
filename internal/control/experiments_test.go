package control

import (
	"encoding/json"
	"maps"
	"testing"
)

func TestExperimentEnableAllNeedsConfirmationAndPauseKeepsSelection(t *testing.T) {
	h := fixtureControls(t)
	if env := h.cliResult(t, "experiments", "set", "--enable", "--flag", "legacy-flag=false"); !env.OK {
		t.Fatal(env.Error)
	}
	before := h.svc.GetConfig()
	for _, env := range []Envelope{
		h.cliResult(t, "experiments", "set", "--enable-all"),
		h.mcpResult(t, "studio_experiments_set", `{"enable_all":true}`),
	} {
		if env.OK || env.ErrorCode != "CONFIRMATION_REQUIRED" {
			t.Errorf("enable all without confirmation: ok=%t code=%s", env.OK, env.ErrorCode)
		}
	}
	if got := h.svc.GetConfig(); got.ConfigRevision != before.ConfigRevision || !maps.Equal(got.HostExperiments.Overrides, before.HostExperiments.Overrides) {
		t.Fatal("missing confirmation changed the saved selection")
	}
	if env := h.cliResult(t, "experiments", "set", "--enable-all", "--confirm"); !env.OK {
		t.Fatal(env.Error)
	}
	saved := h.svc.GetConfig().HostExperiments.Overrides
	if len(saved) < 2 || !saved["enable-native-memory"] {
		t.Fatal("confirmed request did not apply catalog entries")
	}
	check := func(env Envelope, active bool) {
		t.Helper()
		var response experimentsResponse
		if !env.OK || json.Unmarshal(env.Data, &response) != nil {
			t.Fatalf("invalid experiments response: %s", env.Error)
		}
		want := 0
		if active {
			want = len(saved)
		}
		status := response.Status
		if !maps.Equal(saved, response.Config.Overrides) || !maps.Equal(saved, status.SavedOverrides) || status.ActiveOverrideCount != want || status.Enabled != active {
			t.Fatalf("saved and active overrides disagree: %+v", status)
		}
	}
	check(h.cliResult(t, "experiments", "set", "--disable"), false)
	check(h.mcpResult(t, "studio_experiments_get", "{}"), false)
	if env := h.cliResult(t, "experiments", "set", "--item", "native_memory=false"); !env.OK {
		t.Fatal(env.Error)
	}
	check(h.cliResult(t, "experiments", "set", "--item", "native_memory=true"), false)
	check(h.mcpResult(t, "studio_experiments_set", `{"enabled":true}`), true)
	check(h.mcpResult(t, "studio_experiments_set", `{"enable_all":true,"confirm":true}`), true)
}

func TestExperimentsAdvertisesImpactAndConfirmation(t *testing.T) {
	h := fixtureControls(t)
	env := h.mcpResult(t, "studio_experiments_get", "{}")
	var response experimentsResponse
	if !env.OK || json.Unmarshal(env.Data, &response) != nil {
		t.Fatal("failed to read experiments catalog")
	}
	impact := map[string]bool{}
	for _, item := range response.Catalog {
		if item.HighImpact {
			impact[item.ID] = true
		}
	}
	for _, id := range []string{"native_memory", "cua", "remote_browser_stream", "external_agent_migration"} {
		if !impact[id] {
			t.Errorf("missing high-impact flag for %s", id)
		}
	}
	for _, tool := range dispatchMCPRequest(t.Context(), nil, jsonRPCRequest{Method: "tools/list"}).Result.Tools {
		if tool.Name == "studio_experiments_set" && tool.InputSchema.Properties["confirm"].Type == "boolean" {
			return
		}
	}
	t.Fatal("MCP does not advertise the required confirmation")
}
