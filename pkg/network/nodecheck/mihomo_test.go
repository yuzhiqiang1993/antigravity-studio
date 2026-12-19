package nodecheck

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
)

func TestKernelConfigIsIsolated(t *testing.T) {
	node := Node{Provider: "airport", Name: "real-name", Proxy: profileFields{"name": newTextField("real-name"), "type": newTextField("ss"), "server": newTextField("secret.example"), "port": numberField(443), "password": newTextField("sensitive")}}
	envelope, secret, err := buildKernelConfig("/kernel", []Node{node})
	if err != nil {
		t.Fatal(err)
	}
	var cfg jsonwire.Object
	if json.Unmarshal(envelope.Config, &cfg) != nil {
		t.Fatal("invalid config")
	}
	for _, key := range []string{"external-controller", "external-controller-tls", "external-controller-unix", "external-controller-pipe", "external-ui"} {
		if v, ok := cfg.String(key); !ok || v != "" {
			t.Fatalf("enabled %s", key)
		}
	}
	if string(cfg["geo-auto-update"]) != "false" || string(cfg["allow-lan"]) != "false" {
		t.Fatal("unsafe global settings")
	}
	if string(cfg.Object("tun")["enable"]) != "false" {
		t.Fatal("TUN enabled")
	}
	listener := cfg.Objects("listeners")[0]
	if listener.FirstString("listen") != "127.0.0.1" || listener.FirstString("port") != "0" || listener.FirstString("proxy") != envelope.Names[0] {
		t.Fatal("listener route not isolated")
	}
	if len(secret) < 32 || !strings.Contains(string(envelope.Config), secret) {
		t.Fatal("missing per-run authentication")
	}
	if strings.Contains(string(envelope.Config), "real-name") || fieldText(node.Proxy["name"]) != "real-name" {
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
