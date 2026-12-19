package network

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/limitio"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ErrMissingCloudCodeProjectID 表示 loadCodeAssist/onboardUser 响应缺少真实 cloudaicompanionProject。
var ErrMissingCloudCodeProjectID = errors.New("loadCodeAssist 响应缺少有效 cloudaicompanionProject，已中止请求（请先在官方 Antigravity 客户端登录该账号完成初始化）")

// ErrCloudCodeProjectTransport 仅标记查询期间的网络 I/O 故障，不包括构建请求、解析或写回错误。
var ErrCloudCodeProjectTransport = errors.New("loadCodeAssist 传输失败")

// ErrInvalidCloudCodeProjectResponse 标记可换号重试但不应计作网络故障的无效成功响应。
var ErrInvalidCloudCodeProjectResponse = errors.New("loadCodeAssist 响应无效")

// CloudCodeProjectHTTPError 表示 loadCodeAssist 返回了非 2xx HTTP 状态码。
type CloudCodeProjectHTTPError struct {
	StatusCode        int
	Body              string // 有界展示摘要，不用于识别 scope。
	RawBody           string // 有界原始响应体，供 403 验证链接等结构化分析使用。
	InsufficientScope bool
}

func (e *CloudCodeProjectHTTPError) Error() string {
	return fmt.Sprintf("loadCodeAssist 返回 HTTP %d: %s", e.StatusCode, e.Body)
}

const (
	maxProjectResponseBytes     = 1 << 20
	maxProjectRawErrorBodyBytes = 16 << 10
)

func boundRawErrorBody(raw string, limit int) string {
	trimmed := strings.TrimSpace(raw)
	if limit <= 0 || len(trimmed) <= limit {
		return trimmed
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(trimmed[cut]) {
		cut--
	}
	return trimmed[:cut]
}

// ParseCloudCodeProjectID 从 loadCodeAssist 响应中提取 cloudaicompanionProject。
// 兼容顶层与 {"response": ...} 包装，支持字符串与 {"id": "..."} 对象格式。
func ParseCloudCodeProjectID(body []byte) string {
	var root struct {
		Project  json.RawMessage `json:"cloudaicompanionProject"`
		Response json.RawMessage `json:"response"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		return ""
	}
	if len(root.Response) > 0 {
		var nested struct {
			Project json.RawMessage `json:"cloudaicompanionProject"`
		}
		if json.Unmarshal(root.Response, &nested) == nil {
			if id := parseCloudCodeProjectField(nested.Project); id != "" {
				return id
			}
		}
	}
	return parseCloudCodeProjectField(root.Project)
}

func parseCloudCodeProjectField(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var project string
	if json.Unmarshal(raw, &project) == nil {
		return strings.TrimSpace(project)
	}
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return strings.TrimSpace(obj.ID)
	}
	return ""
}

type projectQueryKey struct {
	base, account, email string
	credential           [sha256.Size]byte
	client               *http.Client
}

type projectQuery struct {
	done    chan struct{}
	cancel  context.CancelFunc
	waiters int
	project string
	err     error
}

type CloudCodeProjects struct {
	mu          sync.Mutex
	inFlight    map[projectQueryKey]*projectQuery
	onboardGate chan struct{}
	lastFinish  time.Time // 仅在持有开通名额期间读写。
}

func newCloudCodeProjects() *CloudCodeProjects {
	return &CloudCodeProjects{inFlight: make(map[projectQueryKey]*projectQuery), onboardGate: make(chan struct{}, 1)}
}

// ProjectIDWriter 将确认的真实项目 ID 写回原账号。
type ProjectIDWriter func(model.AccountInfo, string) error

// ResolveCloudCodeProjectID 解析指定账号的真实 cloudaicompanionProject（带 singleflight 并发合并）。
//
// 优先使用账号快照中的项目；否则仅共享同一凭据和客户端的在途查询。
// 每个仍在等待的调用方独立处理结果（含补写），不在后台查询协程中执行其回调。
// 若无法获取真实项目 ID 则返回明确错误，绝不回退硬编码假项目标识。
func (p *CloudCodeProjects) ResolveCloudCodeProjectID(
	ctx context.Context,
	client *http.Client,
	baseURL string,
	account model.AccountInfo,
	token string,
	uaProvider func() string,
	onResolved ProjectIDWriter,
) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	resolved := func(project string) (string, error) {
		if onResolved != nil {
			if err := onResolved(account, project); err != nil {
				return "", err
			}
		}
		return project, nil
	}
	if project := strings.TrimSpace(account.CloudCodeProjectID); project != "" {
		return resolved(project)
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultCloudCodeBaseURL
	}
	id, email := strings.TrimSpace(account.ID), strings.ToLower(strings.TrimSpace(account.Profile.Email))
	if id == "" && email == "" {
		return "", fmt.Errorf("解析真实 cloudaicompanionProject 失败: 缺少账号标识")
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", fmt.Errorf("解析真实 cloudaicompanionProject 失败: 缺少 Access Token")
	}

	ua, err := ResolveCloudCodeUserAgentStrict(uaProvider)
	if err != nil {
		return "", err
	}
	if p == nil {
		p = newCloudCodeProjects()
	}
	key := projectQueryKey{base, id, email, sha256.Sum256([]byte(token)), client}
	p.mu.Lock()
	q := p.inFlight[key]
	if q == nil {
		reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
		q = &projectQuery{done: make(chan struct{}), cancel: cancel}
		p.inFlight[key] = q
		go func() {
			defer cancel()
			q.project, q.err = p.fetchCloudCodeProject(reqCtx, client, base, token, ua)
			p.mu.Lock()
			if p.inFlight[key] == q {
				delete(p.inFlight, key)
			}
			close(q.done)
			p.mu.Unlock()
		}()
	}
	q.waiters++
	p.mu.Unlock()

	select {
	case <-ctx.Done():
		p.mu.Lock()
		q.waiters--
		if q.waiters == 0 && p.inFlight[key] == q {
			delete(p.inFlight, key)
			q.cancel()
		}
		p.mu.Unlock()
		return "", ctx.Err()
	case <-q.done:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if q.err != nil {
			return "", q.err
		}
		return resolved(q.project)
	}
}

func (p *CloudCodeProjects) fetchCloudCodeProject(ctx context.Context, client *http.Client, base, token, ua string) (string, error) {
	if client == nil {
		return "", errors.New("未配置项目查询客户端")
	}
	trimmed, err := postCloudCodeJSON(
		ctx, client, base+CloudCodeLoadCodeAssistPath, token, ua,
		[]byte(`{"metadata":{"ideType":"ANTIGRAVITY"}}`),
		"loadCodeAssist", maxProjectResponseBytes, "不是有效 JSON 对象",
	)
	if err != nil {
		return "", err
	}

	projectID := ParseCloudCodeProjectID(trimmed)
	if projectID == "" {
		return p.TryAutoOnboardFromLoadCodeAssist(ctx, client, base, token, ua, trimmed)
	}

	return projectID, nil
}

// SetCloudCodeHeaders 用于由 Studio 主动构造的官方请求。代理转发保留原客户端的请求头。
func SetCloudCodeHeaders(req *http.Request, token, userAgent string) {
	req.Header.Set(model.HeaderAuthorization, model.BearerPrefix+token)
	req.Header.Set(model.HeaderUserAgent, userAgent)
	req.Header.Set(model.HeaderContentType, model.ContentTypeJSON)
}

// PostLimitedBearerJSON 发送 Bearer JSON POST，并原样返回状态码与响应体。
// 传输失败时状态码为 0；读体失败时仍带回已收到的状态码。超过 maxBytes 时使用 tooLargeFormat。
func PostLimitedBearerJSON(ctx context.Context, client CloudCodeHTTPDoer, endpoint, token, ua, body string, maxBytes int, tooLargeFormat string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(body))
	if err != nil {
		return "", 0, err
	}
	SetCloudCodeHeaders(req, token, ua)

	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, exceeded, err := limitio.Read(resp.Body, int64(maxBytes))
	if err != nil {
		return "", resp.StatusCode, err
	}
	if exceeded {
		return "", resp.StatusCode, fmt.Errorf(tooLargeFormat, maxBytes)
	}
	return string(data), resp.StatusCode, nil
}

// postCloudCodeJSON 发送 Cloud Code JSON POST，并按传输、HTTP、读体和 JSON 形态分类错误。
// action 只进入错误文案；invalidJSON 是无效成功响应的具体说明。
func postCloudCodeJSON(
	ctx context.Context,
	client CloudCodeHTTPDoer,
	endpoint, token, ua string,
	reqBody []byte,
	action string,
	maxBytes int,
	invalidJSON string,
) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	SetCloudCodeHeaders(req, strings.TrimSpace(token), ua)

	resp, err := client.Do(req)
	if err != nil {
		if resp == nil && isProjectNetworkError(err) {
			return nil, fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, err)
		}
		return nil, fmt.Errorf("%s 请求失败: %w", action, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, exceeded, readErr := limitio.Read(resp.Body, int64(maxBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw := string(body)
		httpErr := &CloudCodeProjectHTTPError{
			StatusCode:        resp.StatusCode,
			Body:              SummarizeCloudCodeErrorBody(raw, 200),
			RawBody:           boundRawErrorBody(raw, maxProjectRawErrorBodyBytes),
			InsufficientScope: resp.StatusCode == http.StatusForbidden && IsCloudCodeInsufficientScope(raw),
		}
		if readErr != nil {
			return nil, fmt.Errorf("%w（读取错误响应失败）: %w", httpErr, readErr)
		}
		return nil, httpErr
	}
	if readErr != nil {
		if isProjectNetworkError(readErr) {
			return nil, fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, readErr)
		}
		return nil, fmt.Errorf("读取 %s 响应失败: %w", action, readErr)
	}
	if exceeded {
		return nil, fmt.Errorf("%w: 超过 %d 字节限制", ErrInvalidCloudCodeProjectResponse, maxBytes)
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidCloudCodeProjectResponse, invalidJSON)
	}
	return trimmed, nil
}

func isProjectNetworkError(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	// http.Client.Do 也用 url.Error 包装本地策略/参数错误；外层本身就实现了 net.Error。
	if e, ok := err.(*url.Error); ok {
		err = e.Err
	}
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	return errors.As(err, &netErr) || errors.As(err, &certErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
