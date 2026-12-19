package nodecheck

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/websocket"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func supportedWebSocket(p map[string]any) bool {
	opts, _ := p["ws-opts"].(map[string]any)
	for key := range opts {
		if key != "path" && key != "headers" {
			return false
		}
	}
	path, _ := opts["path"].(string)
	if path != "" && (!strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\r\n\x00")) {
		return false
	}
	headers, _ := opts["headers"].(map[string]any)
	for key, value := range headers {
		if !strings.EqualFold(key, "Host") && !strings.EqualFold(key, model.HeaderUserAgent) {
			return false
		}
		s, ok := value.(string)
		if !ok || strings.ContainsAny(s, "\r\n\x00") {
			return false
		}
	}
	return true
}

func openTLSWebSocket(conn *tls.Conn, node Node, address string) (net.Conn, error) {
	opts, _ := node.Proxy["ws-opts"].(map[string]any)
	path, _ := opts["path"].(string)
	if path == "" {
		path = "/"
	}
	host := address
	headers := http.Header{}
	rawHeaders, _ := opts["headers"].(map[string]any)
	for key, value := range rawHeaders {
		if strings.EqualFold(key, "Host") {
			host = value.(string)
		} else {
			headers.Set(key, value.(string))
		}
	}
	if host == "" || strings.ContainsAny(host, "/\\@?#") {
		return nil, errNativeTLS
	}
	location, err := url.ParseRequestURI("wss://" + host + path)
	if err != nil {
		return nil, errNativeTLS
	}
	origin := &url.URL{Scheme: "https", Host: host}
	config := &websocket.Config{Location: location, Origin: origin, Version: websocket.ProtocolVersionHybi13, Header: headers}
	ws, err := websocket.NewClient(config, conn)
	if err != nil {
		return nil, errNativeTLS
	}
	ws.PayloadType = websocket.BinaryFrame
	ws.MaxPayloadBytes = 4 << 20
	return ws, nil
}
