package nodecheck

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"

	"golang.getoutline.org/sdk/transport"
	"golang.getoutline.org/sdk/transport/shadowsocks"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var errNodeCertificate = errors.New("node_certificate")

type dialFunc func(ctx context.Context, network, target string) (net.Conn, error)

func (n Node) server() (string, int) {
	host := fieldText(n.Proxy["server"])
	port, ok := fieldNumber(n.Proxy["port"])
	if !ok {
		port, _ = strconv.Atoi(fieldText(n.Proxy["port"]))
	}
	return host, port
}

// 只为体检的 HTTPS 白名单创建出站连接。无法还原传输参数时保留给兼容组件，
// 真正的握手失败则由体检报告，不能静默绕过节点。
func nativeDialer(node Node) dialFunc {
	host, port := node.server()
	if !validNodeServer(host) || !model.ValidTCPPort(port) {
		return nil
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	switch node.Protocol {
	case "ss":
		return ssNodeDialer(node, addr)
	case "vless", "trojan":
		return tlsNodeDialer(node, addr)
	case "hysteria2":
		return hy2NodeDialer(node, addr)
	}
	return nil
}

// 约束的是到代理服务器的地址族，目标主机名仍由远端代理解析。
func serverNetwork(p profileFields, network string) string {
	if enabled(p["tfo"]) || enabled(p["mptcp"]) {
		return ""
	}
	if v := p["ip-version"]; present(v) && v.Tag != yamlStringTag {
		return ""
	}
	switch fieldText(p["ip-version"]) {
	case "", "dual":
		return network
	case "ipv4":
		return network + "4"
	case "ipv6":
		return network + "6"
	default:
		return ""
	}
}

func ssNodeDialer(node Node, address string) dialFunc {
	p := node.Proxy
	network := serverNetwork(p, "tcp")
	if present(p["plugin"]) || network == "" {
		return nil
	}
	cipher := fieldText(p["cipher"])
	password := fieldText(p["password"])
	if strings.TrimSpace(password) == "" {
		return nil
	}
	key, err := shadowsocks.NewEncryptionKey(cipher, password)
	if err != nil {
		return nil
	}
	endpoint := transport.FuncStreamEndpoint(func(ctx context.Context) (transport.StreamConn, error) {
		conn, err := (&net.Dialer{Timeout: probeDialTimeout, KeepAlive: probeTCPKeepAlive}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return conn.(*net.TCPConn), nil
	})
	d, err := shadowsocks.NewStreamDialer(endpoint, key)
	if err != nil {
		return nil
	}
	return func(ctx context.Context, _ string, target string) (net.Conn, error) {
		return d.DialStream(ctx, target)
	}
}
