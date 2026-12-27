package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func main() {
	t := reflect.TypeOf(&service.StudioService{})
	if name := t.Elem().Name(); name != "StudioService" {
		fmt.Fprintf(os.Stderr, "unexpected service name: %q\n", name)
		os.Exit(1)
	}
	for _, name := range []string{
		"CheckForUpdate",
		"InstallUpdate",
		"GetSummary",
		"GetAppConfig",
		"GetAccounts",
		"SetAccountDisabled",
		"SwitchAccount",
		"StartGoogleOAuth",
		"GetActivityLogs",
		"GetUsageStats",
		"GetHosts",
	} {
		if _, ok := t.MethodByName(name); !ok {
			fmt.Fprintf(os.Stderr, "missing RPC method: %s\n", name)
			os.Exit(1)
		}
	}

	assertJSONKeys("UpdateCheckResult", model.UpdateCheckResult{HasUpdate: true, CurrentVersion: "1.0.0"}, "has_update", "current_version")
	assertJSONKeys("OverviewData", model.OverviewData{GatewayPort: model.DefaultGoProxyPort, IsGatewayRunning: true}, "gateway_port", "is_gateway_running")
	assertJSONKeys("UsageStats", model.UsageStats{TotalTokens: 1, TotalCalls: 2}, "total_tokens", "total_calls")
	assertJSONKeys("AccountInfo", model.AccountInfo{Disabled: true}, "disabled", "status")
	assertJSONKeys("AppConfig", model.AppConfig{ProxyPort: model.DefaultGoProxyPort}, "proxy_port")

	fmt.Println("StudioService RPC+JSON OK")
}

func assertJSONKeys[T model.UpdateCheckResult | model.OverviewData | model.UsageStats | model.AppConfig | model.AccountInfo](label string, v T, requiredKeys ...string) {
	raw, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal %s failed: %v\n", label, err)
		os.Exit(1)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		fmt.Fprintf(os.Stderr, "unmarshal %s failed: %v\n", label, err)
		os.Exit(1)
	}
	for _, key := range requiredKeys {
		if _, ok := m[key]; !ok {
			fmt.Fprintf(os.Stderr, "%s missing JSON key %q in %s\n", label, key, string(raw))
			os.Exit(1)
		}
	}
}
