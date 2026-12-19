package nodecheck

import (
	"net"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var commonNodeFields = map[string]string{
	"name": "string", "type": "string", "server": "string", "port": "port", "udp": "bool",
	"ip-version": "string", "tfo": "bool", "mptcp": "bool",
}

var protocolNodeFields = map[string]map[string]string{
	"ss":        {"cipher": "string", "password": "string", "udp-over-tcp": "bool", "udp-over-tcp-version": "number"},
	"trojan":    {"password": "string", "sni": "string", "skip-cert-verify": "bool", "alpn": "strings", "client-fingerprint": "string", "network": "string", "ws-opts": "ws", "grpc-opts": "grpc"},
	"vmess":     {"uuid": "string", "alterId": "number", "cipher": "string", "tls": "bool", "servername": "string", "skip-cert-verify": "bool", "alpn": "strings", "client-fingerprint": "string", "network": "string", "ws-opts": "ws", "grpc-opts": "grpc", "packet-encoding": "string"},
	"vless":     {"uuid": "string", "flow": "string", "tls": "bool", "servername": "string", "skip-cert-verify": "bool", "alpn": "strings", "client-fingerprint": "string", "network": "string", "ws-opts": "ws", "grpc-opts": "grpc", "reality-opts": "reality", "packet-encoding": "string"},
	"anytls":    {"password": "string", "sni": "string", "skip-cert-verify": "bool", "alpn": "strings", "client-fingerprint": "string", "fingerprint": "string"},
	"hysteria2": {"ports": "ports", "hop-interval": "number", "password": "string", "sni": "string", "skip-cert-verify": "bool", "alpn": "strings", "fingerprint": "string", "obfs": "string", "obfs-password": "string", "up": "speed", "down": "speed"},
	"tuic":      {"uuid": "string", "password": "string", "sni": "string", "skip-cert-verify": "bool", "alpn": "strings", "congestion-controller": "string", "udp-relay-mode": "string", "disable-sni": "bool", "reduce-rtt": "bool", "heartbeat-interval": "number", "request-timeout": "number", "max-udp-relay-packet-size": "number", "max-open-streams": "number"},
}

var nestedNodeFields = map[string]map[string]string{
	"ws":      {"path": "string", "headers": "headers", "max-early-data": "number", "early-data-header-name": "string", "v2ray-http-upgrade": "bool", "v2ray-http-upgrade-fast-open": "bool"},
	"grpc":    {"grpc-service-name": "string"},
	"reality": {"public-key": "string", "short-id": "string"},
	"headers": {"Host": "string", "host": "string", model.HeaderUserAgent: "string"},
}

func parseProfileNode(proxy profileFields, provider string) (Node, bool) {
	protocol := fieldText(proxy["type"])
	// 部分订阅生成器给 VLESS 带上 VMess 默认值，空 flow 在 YAML 中是 null。
	// 只识别明确的无效占位值，不能忽略真实的传输选项。
	if protocol == "vless" {
		if !present(proxy["flow"]) {
			delete(proxy, "flow")
		}
		if id, ok := fieldNumber(proxy["alterId"]); ok && id == 0 {
			delete(proxy, "alterId")
		}
		if fieldText(proxy["cipher"]) == "auto" {
			delete(proxy, "cipher")
		}
	}
	if protocol == "hysteria2" {
		// mport 为部分客户端使用的 ports 别名。冲突时不自行选择跳跃范围。
		if m := proxy["mport"]; m != nil && m.Tag == yamlStringTag && (!present(proxy["ports"]) || proxy["ports"].Tag == yamlStringTag && proxy["ports"].Value == m.Value) {
			proxy["ports"] = m
			delete(proxy, "mport")
		}
	}
	fields, supported := protocolNodeFields[protocol]
	if !supported || !validNodeFields(proxy, fields, true) {
		return Node{}, false
	}
	name := fieldText(proxy["name"])
	name = SafeLabel(name)
	server := fieldText(proxy["server"])
	if name == "" || !validNodeServer(server) || !validField(proxy["port"], "port") {
		return Node{}, false
	}
	for _, key := range []string{"server", "password", "uuid", "obfs-password"} {
		secret := fieldText(proxy[key])
		if len(secret) >= 4 && (strings.Contains(strings.ToLower(name), strings.ToLower(secret)) || strings.Contains(strings.ToLower(provider), strings.ToLower(secret))) {
			return Node{}, false
		}
	}
	if !requiredNodeFields(proxy, protocol) {
		return Node{}, false
	}
	network := fieldText(proxy["network"])
	if network != "" && network != "tcp" && network != "ws" && network != "grpc" {
		return Node{}, false
	}
	transport := "tcp"
	if protocol == "hysteria2" || protocol == "tuic" {
		transport = "udp"
	}
	return Node{Provider: provider, Name: name, Protocol: protocol, Transport: transport, Proxy: proxy}, true
}

func validNodeFields(object profileFields, fields map[string]string, common bool) bool {
	for key, value := range object {
		kind, ok := fields[key]
		if !ok && common {
			kind, ok = commonNodeFields[key]
		}
		if !ok || !validField(value, kind) {
			return false
		}
	}
	return true
}

func validField(value *yaml.Node, kind string) bool {
	if !present(value) {
		return false
	}
	switch kind {
	case "string":
		return value.Tag == yamlStringTag && len(value.Value) <= 8192 && !strings.ContainsRune(value.Value, 0)
	case "bool":
		return value.Tag == yamlBoolTag
	case "number", "port":
		n, ok := fieldNumber(value)
		if !ok && kind == "port" && value.Tag == yamlStringTag {
			var err error
			n, err = strconv.Atoi(value.Value)
			ok = err == nil
		}
		return ok && n >= 0 && (kind != "port" || model.ValidTCPPort(n))
	case "ports":
		ports := fieldText(value)
		if ports == "" || len(ports) > 1024 {
			return false
		}
		for _, part := range strings.Split(ports, ",") {
			lo, hi, span := strings.Cut(part, "-")
			first, err := strconv.ParseUint(lo, 10, 16)
			if err != nil || first == 0 {
				return false
			}
			if span {
				last, err := strconv.ParseUint(hi, 10, 16)
				if err != nil || last < first {
					return false
				}
			}
		}
		return true
	case "speed":
		if value.Tag == yamlIntTag {
			return validField(value, "number")
		}
		return validField(value, "string")
	case "strings":
		list := sequenceOf(value)
		if value.Kind != yaml.SequenceNode || len(list) > 16 {
			return false
		}
		for _, item := range list {
			if !validField(item, "string") {
				return false
			}
		}
		return true
	default:
		nested := fieldsOf(value)
		fields, known := nestedNodeFields[kind]
		return nested != nil && known && validNodeFields(nested, fields, false)
	}
}

func requiredNodeFields(proxy profileFields, protocol string) bool {
	keys := []string{"password"}
	switch protocol {
	case "ss":
		keys = []string{"cipher", "password"}
	case "vmess":
		keys = []string{"uuid", "cipher"}
	case "vless":
		keys = []string{"uuid"}
	case "tuic":
		keys = []string{"uuid", "password"}
	}
	for _, key := range keys {
		value := fieldText(proxy[key])
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

func validNodeServer(server string) bool {
	if server == "" || len(server) > 253 || strings.ContainsAny(server, " /\\\t\r\n\x00@?#") {
		return false
	}
	return !strings.Contains(server, ":") || net.ParseIP(server) != nil
}
