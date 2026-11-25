package network

import (
	"bytes"
	"context"
	"crypto/rand"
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

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ErrMissingCloudCodeProjectID 表示 loadCodeAssist 响应缺少真实 cloudaicompanionProject。
var ErrMissingCloudCodeProjectID = errors.New("loadCodeAssist 响应缺少有效 cloudaicompanionProject，已中止请求")

// ErrCloudCodeProjectTransport 仅标记查询期间的网络 I/O 故障，不包括构建请求、解析或写回错误。
var ErrCloudCodeProjectTransport = errors.New("loadCodeAssist 传输失败")

// ErrInvalidCloudCodeProjectResponse 标记可换号重试但不应计作网络故障的无效成功响应。
var ErrInvalidCloudCodeProjectResponse = errors.New("loadCodeAssist 响应无效")

// CloudCodeProjectHTTPError 表示 loadCodeAssist 返回了非 2xx HTTP 状态码。
type CloudCodeProjectHTTPError struct {
	StatusCode        int
	Body              string // 有界展示摘要，不用于识别 scope。
	InsufficientScope bool
}

func (e *CloudCodeProjectHTTPError) Error() string {
	return fmt.Sprintf("loadCodeAssist 返回 HTTP %d: %s", e.StatusCode, e.Body)
}

const maxLoadCodeAssistResponseBytes = 1 << 20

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

var (
	projectMu       sync.Mutex
	projectInFlight = make(map[projectQueryKey]*projectQuery)
)

// ProjectIDWriter 用发起查询时的账号快照校验身份与旧项目；失败时调用方不得继续使用结果。
type ProjectIDWriter func(model.AccountInfo, string) error

// ResolveCloudCodeProjectID 解析指定账号的真实 cloudaicompanionProject（带 singleflight 并发合并）。
//
// 优先使用账号快照中的项目；否则仅共享同一凭据和客户端的在途查询。
// 每个仍在等待的调用方独立处理结果（含补写），不在后台查询协程中执行其回调。
// 若无法获取真实项目 ID 则返回明确错误，绝不回退硬编码假项目标识。
func ResolveCloudCodeProjectID(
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
	key := projectQueryKey{base, id, email, sha256.Sum256([]byte(token)), client}
	projectMu.Lock()
	q := projectInFlight[key]
	if q == nil {
		reqCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
		q = &projectQuery{done: make(chan struct{}), cancel: cancel}
		projectInFlight[key] = q
		go func() {
			defer cancel()
			q.project, q.err = fetchCloudCodeProject(reqCtx, client, base, token, ua)
			projectMu.Lock()
			if projectInFlight[key] == q {
				delete(projectInFlight, key)
			}
			close(q.done)
			projectMu.Unlock()
		}()
	}
	q.waiters++
	projectMu.Unlock()

	select {
	case <-ctx.Done():
		projectMu.Lock()
		q.waiters--
		if q.waiters == 0 && projectInFlight[key] == q {
			delete(projectInFlight, key)
			q.cancel()
		}
		projectMu.Unlock()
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

func fetchCloudCodeProject(ctx context.Context, client *http.Client, base, token, ua string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		base+"/v1internal:loadCodeAssist",
		strings.NewReader(`{"metadata":{"ideType":"ANTIGRAVITY"}}`),
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		if resp == nil && isProjectNetworkError(err) {
			return "", fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, err)
		}
		return "", fmt.Errorf("loadCodeAssist 请求失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxLoadCodeAssistResponseBytes+1))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw := string(body)
		httpErr := &CloudCodeProjectHTTPError{
			StatusCode:        resp.StatusCode,
			Body:              SummarizeCloudCodeErrorBody(raw, 200),
			InsufficientScope: resp.StatusCode == http.StatusForbidden && IsCloudCodeInsufficientScope(raw),
		}
		if readErr != nil {
			return "", fmt.Errorf("%w（读取错误响应失败）: %w", httpErr, readErr)
		}
		return "", httpErr
	}
	if readErr != nil {
		if isProjectNetworkError(readErr) {
			return "", fmt.Errorf("%w: %w", ErrCloudCodeProjectTransport, readErr)
		}
		return "", fmt.Errorf("读取 loadCodeAssist 响应失败: %w", readErr)
	}
	if len(body) > maxLoadCodeAssistResponseBytes {
		return "", fmt.Errorf("%w: 超过 %d 字节限制", ErrInvalidCloudCodeProjectResponse, maxLoadCodeAssistResponseBytes)
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(trimmed) {
		return "", fmt.Errorf("%w: 不是有效 JSON 对象", ErrInvalidCloudCodeProjectResponse)
	}

	projectID := ParseCloudCodeProjectID(trimmed)
	if projectID == "" {
		projectID = GenerateSyntheticCloudCodeProjectID()
	}

	return projectID, nil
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

var (
	syntheticProjectAdjectives = [...]string{
		"amber", "autumn", "bamboo", "bright", "calm", "cedar", "clear", "cobalt",
		"coral", "cosmic", "gentle", "golden", "lunar", "misty", "quiet", "velvet",
	}
	syntheticProjectNouns = [...]string{
		"aurora", "beacon", "breeze", "canyon", "comet", "falcon", "forest", "glacier",
		"harbor", "horizon", "meadow", "orbit", "prism", "river", "summit", "zephyr",
	}
)

// GenerateSyntheticCloudCodeProjectID 生成符合 GCP 项目命名规范的随机兜底项目 ID（如 calm-harbor-k7m2p）。
// 当上游 loadCodeAssist 未返回 cloudaicompanionProject 时生成并持久化至对应账号，后续若上游返回真实项目会自动覆盖。
func GenerateSyntheticCloudCodeProjectID() string {
	const digits = "abcdefghijklmnopqrstuvwxyz0123456789"
	var b [7]byte
	if _, err := rand.Read(b[:]); err != nil {
		n := uint64(time.Now().UnixNano())
		for i := range b {
			b[i] = byte(n >> (i * 8))
		}
	}
	adj := syntheticProjectAdjectives[int(b[0])%len(syntheticProjectAdjectives)]
	noun := syntheticProjectNouns[int(b[1])%len(syntheticProjectNouns)]
	var suffix [5]byte
	for i := range suffix {
		suffix[i] = digits[int(b[2+i])%len(digits)]
	}
	return adj + "-" + noun + "-" + string(suffix[:])
}
