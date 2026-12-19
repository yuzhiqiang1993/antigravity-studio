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

func supportedWebSocket(p profileFields) bool {
	opts := fieldsOf(p["ws-opts"])
	for key := range opts {
		if key != "path" && key != "headers" {
			return false
		}
	}
	path := fieldText(opts["path"])
	if path != "" && (!strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\r\n\x00")) {
		return false
	}
	headers := fieldsOf(opts["headers"])
	for key, value := range headers {
		if !strings.EqualFold(key, "Host") && !strings.EqualFold(key, model.HeaderUserAgent) {
			return false
		}
		if value == nil || value.Tag != yamlStringTag || strings.ContainsAny(value.Value, "\r\n\x00") {
			return false
		}
	}
	return true
}

func openTLSWebSocket(conn *tls.Conn, node Node, address string) (net.Conn, error) {
	opts := fieldsOf(node.Proxy["ws-opts"])
	path := fieldText(opts["path"])
	if path == "" {
		path = "/"
	}
	host := address
	headers := http.Header{}
	rawHeaders := fieldsOf(opts["headers"])
	for key, value := range rawHeaders {
		if strings.EqualFold(key, "Host") {
			host = fieldText(value)
		} else {
			headers.Set(key, fieldText(value))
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
