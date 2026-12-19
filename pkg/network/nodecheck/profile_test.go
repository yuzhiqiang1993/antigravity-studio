package nodecheck

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const sampleProxy = `name: Japan 01
type: ss
server: edge.example.invalid
port: 443
cipher: aes-128-gcm
password: private-password
`

func writeProfileFixture(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProfileReadsOnlyNodesAndLocalProviderCache(t *testing.T) {
	dir := t.TempDir()
	cache := "proxies:\n  - " + strings.ReplaceAll(sampleProxy, "\n", "\n    ")
	writeProfileFixture(t, dir, "cached.yaml", cache)
	path := writeProfileFixture(t, dir, "profile.yaml", `proxy-providers:
  cached:
    type: http
    url: https://never-request.example.invalid/subscription?token=secret
    path: cached.yaml
    override:
      additional-prefix: "A | "
      additional-suffix: " (JP)"
  absent:
    type: http
    url: https://never-request.example.invalid/absent
    path: absent.yaml
tun:
  enable: true
external-controller: 0.0.0.0:9090
rules:
  - MATCH,DIRECT
`)
	nodes, skipped, _, err := LoadProfile(Source{Path: path, Label: "My Airport"})
	if err != nil || len(nodes) != 1 || skipped != 1 {
		t.Fatalf("nodes=%d skipped=%d err=%v", len(nodes), skipped, err)
	}
	if nodes[0].Provider != "My Airport · cached" || nodes[0].Name != "A | Japan 01 (JP)" || nodes[0].Transport != "tcp" {
		t.Fatalf("unexpected node identity")
	}
	if _, leaked := nodes[0].Proxy["rules"]; leaked {
		t.Fatal("configuration behavior was imported into node")
	}
}

func TestProfileRejectsUnsafeNodeCapabilitiesAndNames(t *testing.T) {
	for _, suffix := range []string{
		"plugin: executable\n", "dialer-proxy: other\n", "certificate: /private/credential.pem\n",
		"ws-opts:\n  path: /\n  execute: command\n", "interface-name: en0\n",
	} {
		_, ok := parseProfileNode(profileMap(t, sampleProxy+suffix), "Airport")
		if ok {
			t.Errorf("accepted unsupported behavior %q", suffix)
		}
	}
	for _, name := range []string{"edge.example.invalid", "private-password", "127.0.0.1", "ss://encoded", "user@example.invalid", "uuid=private"} {
		proxy := profileMap(t, sampleProxy)
		proxy["name"] = newTextField(name)
		if _, ok := parseProfileNode(proxy, "Airport"); ok {
			t.Errorf("accepted sensitive node name %q", name)
		}
	}
}

func boolFieldForTest(value bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlBoolTag, Value: strconv.FormatBool(value)}
}

func profileMap(t *testing.T, body string) profileFields {
	t.Helper()
	path := writeProfileFixture(t, t.TempDir(), "fixture.yaml", "proxies:\n  - "+strings.ReplaceAll(body, "\n", "\n    "))
	root, err := readProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fieldsOf(sequenceOf(root["proxies"])[0])
}

func TestProfileIgnoresUnrelatedAnchorsAndPreservesProviderIdentity(t *testing.T) {
	dir := t.TempDir()
	writeProfileFixture(t, dir, "cache.yaml", "proxies:\n  - "+strings.ReplaceAll(sampleProxy, "\n", "\n    "))
	path := writeProfileFixture(t, dir, "config.yaml", `rule-providers:
  common: &rules
    type: http
    url: https://never-request.example.invalid/rules
  copied: *rules
proxy-providers:
  Airport A:
    path: cache.yaml
  Airport B:
    path: cache.yaml
`)
	nodes, skipped, _, err := LoadProfile(Source{Path: path})
	if err != nil || skipped != 0 || len(nodes) != 2 {
		t.Fatalf("nodes=%d skipped=%d err=%v", len(nodes), skipped, err)
	}
	if nodes[0].Provider != "Airport A" || nodes[1].Provider != "Airport B" {
		t.Fatal("provider identities were lost")
	}
	if cachedProviderLabel("config", "edge.example.invalid") != "config" || cachedProviderLabel("config", "2001:db8::1") != "config" {
		t.Fatal("sensitive provider label escaped filtering")
	}
}

func TestProfileRejectsAliasesMultipleDocumentsAndMalformedInput(t *testing.T) {
	for _, body := range []string{
		"proxies: &nodes []\nother: *nodes\n", "proxies: []\n---\nproxies: []\n",
		"proxies: [{name: one, name: two}]\n", "proxies: [{tls: !!bool invalid}]\n",
		"proxies: !command x\n", "proxies: []\nproxies: []\n", "[broken",
	} {
		path := writeProfileFixture(t, t.TempDir(), "fixture.yaml", body)
		if _, _, _, err := LoadProfile(Source{Path: path}); err == nil {
			t.Errorf("accepted unsafe YAML %q", body)
		} else if strings.Contains(err.Error(), body) {
			t.Fatal("parser exposed original input")
		}
	}
}

func TestProfileCacheCannotEscapeConfigurationDirectory(t *testing.T) {
	dir := t.TempDir()
	outside := writeProfileFixture(t, t.TempDir(), "outside.yaml", "proxies: []\n")
	link := filepath.Join(dir, "escape.yaml")
	if err := os.Symlink(outside, link); err == nil {
		if _, ok := localProviderPath(filepath.Join(dir, "profile.yaml"), "escape.yaml"); ok {
			t.Fatal("followed provider symlink outside configuration directory")
		}
	}
	for _, path := range []string{outside, "../outside.yaml", "https://example.invalid/a", "..\\outside.yaml"} {
		if _, ok := localProviderPath(filepath.Join(dir, "profile.yaml"), path); ok {
			t.Errorf("accepted escaping provider path %q", path)
		}
	}
}

func TestProfileSupportsCommonEncryptedProtocols(t *testing.T) {
	for _, protocol := range []string{"ss", "trojan", "vmess", "vless", "hysteria2", "tuic"} {
		proxy := profileFields{"name": newTextField("Japan 01"), "type": newTextField(protocol), "server": newTextField("edge.example.invalid"), "port": numberField(443)}
		for _, key := range []string{"password", "uuid", "cipher"} {
			if _, needed := protocolNodeFields[protocol][key]; needed {
				proxy[key] = newTextField("test-value")
			}
		}
		node, ok := parseProfileNode(proxy, "Airport")
		if !ok || node.Protocol != protocol || fieldText(node.Proxy["server"]) != "edge.example.invalid" {
			t.Errorf("protocol %s was not preserved", protocol)
		}
	}
}

func TestExportedProfileOptionsAndNotices(t *testing.T) {
	path := writeProfileFixture(t, t.TempDir(), "export.yaml", `proxies:
  - {name: "如果很少节点可用，去官网更新软件", type: vmess}
  - {name: "剩余流量 12 GB", type: ss}
  - {name: "Edge A", type: vless, server: node.invalid, port: 443, uuid: 00112233-4455-6677-8899-aabbccddeeff, tls: true, cipher: auto, alterId: 0, flow: null, network: ws, ws-opts: {path: /, headers: {Host: node.invalid}}, client-fingerprint: ios}
  - {name: "Edge B", type: hysteria2, server: node.invalid, port: 443, ports: "443-446", mport: "443-446", password: fake-password}
  - {name: "Edge C", type: anytls, server: node.invalid, port: 443, sni: node.invalid, password: fake-password, client-fingerprint: chrome}
  - {name: "Malformed", type: hysteria2, server: node.invalid, port: 443, ports: "443-446", mport: "20-55", password: fake-password}
  - {name: "Unsafe", type: anytls, server: node.invalid, port: 443, password: fake-password, dialer-proxy: external}
`)
	nodes, skipped, notices, err := LoadProfile(Source{Path: path, Label: "Fixture"})
	if err != nil || len(nodes) != 3 || notices != 2 || skipped != 2 {
		t.Fatalf("parsed=%d notices=%d skipped=%d err=%v", len(nodes), notices, skipped, err)
	}
	if nodes[0].Protocol != "vless" || nativeDialer(nodes[0]) == nil {
		t.Fatal("compatible WS/TLS route dropped")
	}
	if fieldText(nodes[1].Proxy["ports"]) != "443-446" || nodes[1].Proxy["mport"] != nil || nativeDialer(nodes[1]) != nil {
		t.Fatal("port hopping cannot be tested on a fixed port")
	}
	if nodes[2].Protocol != "anytls" || nativeDialer(nodes[2]) != nil {
		t.Fatal("AnyTLS must use a compatible component")
	}
}
