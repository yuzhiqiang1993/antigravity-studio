package nodecheck

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestKernelConfigIsIsolated(t *testing.T) {
	node := Node{Provider: "airport", Name: "real-name", Proxy: map[string]any{"name": "real-name", "type": "ss", "server": "secret.example", "port": 443, "password": "sensitive"}}
	envelope, secret, err := buildKernelConfig("/kernel", []Node{node})
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if json.Unmarshal(envelope.Config, &cfg) != nil {
		t.Fatal("invalid config")
	}
	for _, key := range []string{"external-controller", "external-controller-tls", "external-controller-unix", "external-controller-pipe", "external-ui"} {
		if cfg[key] != "" {
			t.Fatalf("enabled %s", key)
		}
	}
	if cfg["geo-auto-update"] != false || cfg["allow-lan"] != false {
		t.Fatal("unsafe global settings")
	}
	if cfg["tun"].(map[string]any)["enable"] != false {
		t.Fatal("TUN enabled")
	}
	listener := cfg["listeners"].([]any)[0].(map[string]any)
	if listener["listen"] != "127.0.0.1" || listener["port"] != "0" || listener["proxy"] != envelope.Names[0] {
		t.Fatal("listener route not isolated")
	}
	if len(secret) < 32 || !strings.Contains(string(envelope.Config), secret) {
		t.Fatal("missing per-run authentication")
	}
	if strings.Contains(string(envelope.Config), "real-name") || node.Proxy["name"] != "real-name" {
		t.Fatal("mutated source or exposed original name")
	}
}

func TestKernelOutputNeverForwardsSensitiveLines(t *testing.T) {
	var out bytes.Buffer
	writer := &kernelReadyWriter{names: []string{"check-abc-0", "check-abc-1"}, out: &out}
	lines := []string{
		"parse error password=sensitive server=secret.example\n",
		"HTTP[unrelated] proxy listening at: 127.0.0.1:4567\n",
		"HTTP[check-abc-0] proxy listening at: 0.0.0.0:4567\n",
		"time=now level=info msg=\"HTTP[check-abc-0] proxy listening at: 127.0.0.1:4567\"\n",
		strings.Repeat("x", 5000) + "HTTP[check-abc-1] proxy listening at: 127.0.0.1:4568\n",
		"HTTP[check-abc-1] proxy listening at: 127.0.0.1:4568\n",
	}
	for _, line := range lines {
		_, _ = writer.Write([]byte(line[:len(line)/2]))
		_, _ = writer.Write([]byte(line[len(line)/2:]))
	}
	if out.String() != "READY 0 4567\nREADY 1 4568\n" {
		t.Fatalf("unexpected sanitized output %q", out.String())
	}
	ports := readReadyPorts(&out, 2)
	if ports[0] != 4567 || ports[1] != 4568 {
		t.Fatal("invalid ready mapping")
	}
}

func TestKernelEnvironmentDropsInheritedHooksAndCredentials(t *testing.T) {
	for _, key := range []string{"CLASH_CONFIG_STRING", "CLASH_POST_UP", "CLASH_POST_DOWN", "HTTP_PROXY", "HTTPS_PROXY", "GOOGLE_APPLICATION_CREDENTIALS", "MYGO_GENERATE"} {
		t.Setenv(key, "sensitive")
	}
	env := strings.Join(kernelEnvironment("/private/run"), "\n")
	if strings.Contains(env, "sensitive") || !strings.Contains(env, "HOME=/private/run") {
		t.Fatal("unsafe kernel environment")
	}
	if os.Getenv(supervisorFlag) == "1" {
		t.Fatal("unexpected supervisor invocation")
	}
}
