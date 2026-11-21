package host

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const languageServerServicePathPrefix = "/exa.language_server_pb.LanguageServerService/"

// sharedLoopbackLSClient 供本地环回 Language Server ConnectRPC 探活复用的共享客户端，
// 避免每次探测都新建 http.Transport 连接池。
var sharedLoopbackLSClient = &http.Client{
	Timeout: lsProbeTimeout,
	Transport: &http.Transport{
		Proxy:               nil,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, // 仅本地环回 127.0.0.1
		DialContext:         (&net.Dialer{Timeout: lsProbeTimeout}).DialContext,
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	},
}

var errConnectRPCResponseTooLarge = errors.New("connect rpc response exceeds limit")

// doLanguageServerConnectRPC 向本地 127.0.0.1 Language Server 发送统一的 Connect-Protocol JSON 请求。
// maxResponseBytes <= 0 时不读取响应体（仍排空关闭以复用连接）；> 0 时有界读取。
func doLanguageServerConnectRPC(
	ctx context.Context,
	client *http.Client,
	scheme string,
	port int,
	method string,
	csrfToken string,
	body []byte,
	maxResponseBytes int64,
) (int, []byte, error) {
	if client == nil {
		client = sharedLoopbackLSClient
	}
	if scheme == "" {
		scheme = "http"
	}
	targetURL := fmt.Sprintf("%s://127.0.0.1:%d%s%s", scheme, port, languageServerServicePathPrefix, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if csrfToken != "" {
		req.Header.Set("X-Codeium-Csrf-Token", csrfToken)
		req.Header.Set("X-CSRF-Token", csrfToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()

	if maxResponseBytes <= 0 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, nil, nil
	}
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if readErr != nil {
		return resp.StatusCode, nil, readErr
	}
	if int64(len(data)) > maxResponseBytes {
		return resp.StatusCode, nil, errConnectRPCResponseTooLarge
	}
	return resp.StatusCode, data, nil
}
