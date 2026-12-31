package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
)

func invalidMCPInput(message string) wire.Envelope {
	return wire.Envelope{ErrorCode: "INVALID_ARGUMENTS", Error: message}
}

func stringList(desc string) mcpProperty {
	return mcpProperty{Type: "array", Items: &mcpProperty{Type: "string"}, Description: desc}
}

func proxyProperties(account bool) map[string]mcpProperty {
	props := map[string]mcpProperty{
		"test_before_save": propBool("For set, verify the session on this route first and preserve old settings if verification fails"),
		"protocol":         propString("http or socks5"), "host": propString("Proxy hostname or IP without credentials"),
		"port": propInt("1 to 65535"), "username": propString("Proxy username"),
		"password_env": propString("Dedicated proxy password variable in the MCP process, starting with STUDIO_PROXY_"),
	}
	if account {
		props["target"] = propString("Account ID or email")
		props["enabled"] = propBool("true sets, false explicitly clears. Omit for tests.")
	} else {
		props["mode"] = propString("auto | direct | system | manual")
		props["clear_auth"] = propBool("Clear saved authentication")
		props["fallback_to_direct"] = propBool("Allow a separate direct diagnostic if the proxy fails")
	}
	return props
}

// 仅使用调用方为代理准备的变量，桌面服务不代读环境。
func resolveMCPProxyPassword(args map[string]json.RawMessage) error {
	for key := range args {
		if strings.EqualFold(key, "password") {
			return fmt.Errorf("请在 Studio 中填写代理密码或指定 password_env，勿将密码传给 AI")
		}
	}
	raw, ok := args["password_env"]
	if !ok {
		return nil
	}
	var name string
	if json.Unmarshal(raw, &name) != nil || !strings.HasPrefix(name, "STUDIO_PROXY_") {
		return fmt.Errorf("请使用 STUDIO_PROXY_ 开头的专用代理密码变量")
	}
	pass, err := proxyPassword(name, false, nil)
	if err != nil {
		return err
	}
	delete(args, "password_env")
	args["password"], _ = json.Marshal(pass)
	return nil
}
