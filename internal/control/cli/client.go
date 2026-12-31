package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store/paths"
)

// Client 负责连接运行中的 Studio 本机控制面；未运行时可自动后台拉起 Studio。
type Client struct {
	statePath   string
	autoStart   bool
	httpClient  *http.Client
	startStudio func(stateHint *wire.StateFile) error
}

// ClientOption 配置本地控制面客户端行为。
type ClientOption func(*Client)

// WithStatePath 指定自定义 control.json 路径（主要用于测试隔离）。
func WithStatePath(path string) ClientOption {
	return func(c *Client) { c.statePath = path }
}

// WithAutoStart 控制当 Studio 未运行时是否尝试自动后台拉起。
func WithAutoStart(enabled bool) ClientOption {
	return func(c *Client) { c.autoStart = enabled }
}

// WithTransport 允许测试在内存中转发环回请求，未指定时沿用直连配置。
func WithTransport(transport http.RoundTripper) ClientOption {
	return func(c *Client) {
		if transport != nil {
			c.httpClient.Transport = transport
		}
	}
}

// NewClient 创建本机控制面 HTTP 客户端（显式禁用外部代理，强制直连环回地址）。
func NewClient(opts ...ClientOption) *Client {
	c := &Client{
		statePath: paths.NewAppDataPaths().ControlStateFile(),
		autoStart: true,
		httpClient: &http.Client{
			Timeout: 210 * time.Second,
			Transport: &http.Transport{
				Proxy:             nil,
				DisableKeepAlives: false,
			},
		},
		startStudio: launchStudioBackground,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

// Do 向本机控制面发起一次带 Bearer Token 鉴权的请求，返回统一 Envelope。
func (c *Client) Do(ctx context.Context, method, path string, payload json.RawMessage) (wire.Envelope, int, error) {
	state, err := c.ensureConnected(ctx)
	if err != nil {
		return wire.Envelope{
			OK:        false,
			Error:     err.Error(),
			ErrorCode: "STUDIO_UNREACHABLE",
			NextActions: []string{
				"请打开 Antigravity Studio，在侧栏「AI 助手与指南」检查本机控制是否开启",
			},
		}, 0, err
	}
	env, statusCode, err := c.doWithState(ctx, state, method, path, payload)
	if err == nil && statusCode == http.StatusUnauthorized {
		// 令牌可能刚刚在设置页被轮换，重新读一次 control.json 后重试一次。
		if refreshed, rErr := wire.ReadStateFile(c.statePath); rErr == nil && refreshed.Token != state.Token && c.ping(ctx, refreshed) {
			env, statusCode, err = c.doWithState(ctx, refreshed, method, path, payload)
		}
	}
	if err != nil {
		env = wire.Envelope{ErrorCode: "CONTROL_INTERRUPTED", Error: "与 Studio 的连接中断，操作结果未知。请先读取当前状态，避免重复执行"}
	}
	return env, statusCode, err
}

func (c *Client) ensureConnected(ctx context.Context) (*wire.StateFile, error) {
	state, readErr := wire.ReadStateFile(c.statePath)
	if readErr == nil && c.ping(ctx, state) {
		return state, nil
	}
	if !c.autoStart || c.startStudio == nil {
		if readErr != nil {
			return nil, fmt.Errorf("未检测到运行中的 Antigravity Studio（%s 不存在或未启用本地控制）", c.statePath)
		}
		return nil, fmt.Errorf("无法连接到 Antigravity Studio 本机控制面（端口 %d 无响应）", state.Port)
	}
	if err := c.startStudio(state); err != nil {
		return nil, fmt.Errorf("Antigravity Studio 未运行，尝试自动拉起失败: %w", err)
	}
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return nil, errors.New("已尝试拉起 Antigravity Studio，但 12 秒内本地控制面尚未就绪；请确认应用已打开且未关闭本地控制开关")
		case <-ticker.C:
			if next, err := wire.ReadStateFile(c.statePath); err == nil && c.ping(ctx, next) {
				return next, nil
			}
		}
	}
}

func (c *Client) ping(ctx context.Context, state *wire.StateFile) bool {
	if state == nil || state.Port <= 0 || strings.TrimSpace(state.Token) == "" {
		return false
	}
	pingCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	env, code, err := c.doWithState(pingCtx, state, http.MethodGet, wire.PathPing, nil)
	if err != nil || code != http.StatusOK || !env.OK {
		return false
	}
	var info wire.PingResponse
	if json.Unmarshal(env.Data, &info) == nil {
		state.NegotiatedProtocol = info.Protocol
	}
	return true
}

func (c *Client) doWithState(
	ctx context.Context,
	state *wire.StateFile,
	method, path string,
	payload json.RawMessage,
) (wire.Envelope, int, error) {
	if method == http.MethodPost && state.NegotiatedProtocol < wire.Version {
		return incompatibleControl(), http.StatusUpgradeRequired, nil
	}
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewReader(payload)
	}
	endpoint := model.LoopbackHTTPURL(state.Port) + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return wire.Envelope{}, 0, err
	}
	req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+state.Token)
	if payload != nil {
		req.Header.Set(model.HeaderContentType, model.ContentTypeJSON)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return wire.Envelope{}, 0, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return wire.Envelope{}, resp.StatusCode, err
	}
	var env wire.Envelope
	if err := json.Unmarshal(respBytes, &env); err != nil {
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
			return incompatibleControl(), resp.StatusCode, nil
		}
		return wire.Envelope{
			OK:        false,
			Error:     "本机控制返回了无法解析的响应，请检查运行中的 Studio",
			ErrorCode: "INVALID_RESPONSE",
		}, resp.StatusCode, nil
	}
	// CLI 与 MCP 原先把 data 解码为普通 JSON 值再输出，保留其键顺序与数字格式。
	if string(env.Data) == "null" {
		env.Data = nil
	}
	if len(env.Data) > 0 {
		if normalized, err := jsontext.AppendFormat(nil, env.Data, jsontext.ReorderRawObjects(true), jsontext.EscapeForJS(true), jsontext.CanonicalizeRawInts(true), jsontext.CanonicalizeRawFloats(true)); err == nil {
			env.Data = normalized
		}
	}
	return env, resp.StatusCode, nil
}

func incompatibleControl() wire.Envelope {
	return wire.Envelope{ErrorCode: "CONTROL_VERSION_MISMATCH", Error: "运行中的 Studio 不支持此操作。请更新并重新打开 Studio，在「AI 助手与指南」检查命令行工具后重连助手"}
}
