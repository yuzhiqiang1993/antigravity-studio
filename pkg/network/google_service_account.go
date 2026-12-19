package network

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// Google 服务账号鉴权：Provider 的 API Key 填入服务账号 JSON 时，
// 本地按 JWT Bearer 流程签名换取 OAuth access token，并把 Vertex AI 地址补全为项目级路径。

const (
	googleDefaultTokenURI = GoogleOAuthTokenURL
	googleCloudScope      = GoogleCloudPlatformScope
	// 提前续期，避免请求途中令牌过期
	googleTokenRefreshSkew = 5 * time.Minute
)

// GoogleServiceAccount 服务账号 JSON 中鉴权所需的字段。
type GoogleServiceAccount struct {
	Type         string `json:"type"`
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`
}

// ParseGoogleServiceAccount 识别服务账号 JSON；普通 API Key 返回 false。
func ParseGoogleServiceAccount(raw string) (*GoogleServiceAccount, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "{") {
		return nil, false
	}
	var account GoogleServiceAccount
	if err := json.Unmarshal([]byte(trimmed), &account); err != nil {
		return nil, false
	}
	if account.Type != "service_account" || account.ClientEmail == "" || account.PrivateKey == "" {
		return nil, false
	}
	return &account, true
}

type googleCachedToken struct {
	token     string
	expiresAt time.Time
}

// googleTokenCall 是同一服务账号的在途换取任务，done 关闭后 token/err 只读。
type googleTokenCall struct {
	done  chan struct{}
	token string
	err   error
}

// googleTokenCache 仅在读写 map 时短暂持锁，网络换取在锁外执行，并按账号合并并发请求。
type googleTokenCache struct {
	sync.Mutex
	entries  map[string]googleCachedToken
	inFlight map[string]*googleTokenCall
}

// accessToken 返回服务账号的 access token，未过期时复用缓存；同一账号的并发请求只换取一次。
func (cache *googleTokenCache) accessToken(ctx context.Context, client *http.Client, account *GoogleServiceAccount) (string, error) {
	cacheKey := account.ClientEmail + "|" + account.PrivateKeyID
	for {
		cache.Lock()
		if cached, ok := cache.entries[cacheKey]; ok && time.Now().Add(googleTokenRefreshSkew).Before(cached.expiresAt) {
			cache.Unlock()
			return cached.token, nil
		}
		if cache.inFlight == nil {
			cache.inFlight = make(map[string]*googleTokenCall)
			cache.entries = make(map[string]googleCachedToken)
		}
		call := cache.inFlight[cacheKey]
		if call == nil {
			call = &googleTokenCall{done: make(chan struct{})}
			cache.inFlight[cacheKey] = call
			cache.Unlock()
			return cache.runGoogleTokenCall(ctx, client, account, cacheKey, call)
		}
		cache.Unlock()

		select {
		case <-call.done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		// 发起方请求被取消不代表本请求失败：自身上下文仍有效时重新竞选发起方。
		if call.err != nil && ctx.Err() == nil &&
			(errors.Is(call.err, context.Canceled) || errors.Is(call.err, context.DeadlineExceeded)) {
			continue
		}
		return call.token, call.err
	}
}

func (cache *googleTokenCache) runGoogleTokenCall(ctx context.Context, client *http.Client, account *GoogleServiceAccount, cacheKey string, call *googleTokenCall) (string, error) {
	token, expiresAt, err := exchangeGoogleToken(ctx, client, account)
	cache.Lock()
	delete(cache.inFlight, cacheKey)
	if err == nil {
		cache.entries[cacheKey] = googleCachedToken{token: token, expiresAt: expiresAt}
	}
	cache.Unlock()
	call.token, call.err = token, err
	close(call.done)
	return token, err
}

// exchangeGoogleToken 按 JWT Bearer 流程向 token_uri 换取 access token（不持有缓存锁）。
func exchangeGoogleToken(ctx context.Context, client *http.Client, account *GoogleServiceAccount) (string, time.Time, error) {
	assertion, err := signGoogleJWT(account, time.Now())
	if err != nil {
		return "", time.Time{}, err
	}
	tokenURI := account.TokenURI
	if tokenURI == "" {
		tokenURI = googleDefaultTokenURI
	}
	form := url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set(model.HeaderContentType, model.ContentTypeForm)
	resp, err := client.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("服务账号换取令牌失败: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return "", time.Time{}, fmt.Errorf("服务账号换取令牌失败: HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.AccessToken == "" {
		return "", time.Time{}, errors.New("服务账号换取令牌失败: 响应缺少 access_token")
	}
	if payload.ExpiresIn <= 0 {
		payload.ExpiresIn = 3600
	}
	return payload.AccessToken, time.Now().Add(time.Duration(payload.ExpiresIn) * time.Second), nil
}

func signGoogleJWT(account *GoogleServiceAccount, now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(account.PrivateKey))
	if block == nil {
		return "", errors.New("服务账号 private_key 不是有效的 PEM")
	}
	var key *rsa.PrivateKey
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := parsed.(*rsa.PrivateKey)
		if !ok {
			return "", errors.New("服务账号 private_key 不是 RSA 私钥")
		}
		key = rsaKey
	} else if rsaKey, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = rsaKey
	} else {
		return "", fmt.Errorf("解析服务账号 private_key 失败: %w", err)
	}

	tokenURI := account.TokenURI
	if tokenURI == "" {
		tokenURI = googleDefaultTokenURI
	}
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": account.PrivateKeyID})
	claims, _ := json.Marshal(struct {
		Audience   string `json:"aud"`
		Expiration int64  `json:"exp"`
		IssuedAt   int64  `json:"iat"`
		Issuer     string `json:"iss"`
		Scope      string `json:"scope"`
	}{
		Audience: tokenURI, Expiration: now.Add(time.Hour).Unix(), IssuedAt: now.Unix(),
		Issuer: account.ClientEmail, Scope: googleCloudScope,
	})
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("服务账号 JWT 签名失败: %w", err)
	}
	return signingInput + "." + enc.EncodeToString(signature), nil
}

// VertexProjectURL 把 Vertex AI 的 publisher 路径补全为项目级路径：
// /v1/publishers/google/... → /v1/projects/{project}/locations/{location}/publishers/google/...
// location 为空时取自 `{region}-aiplatform.googleapis.com`，全局域名使用 global；
// 显式指定区域（非 global / us / eu 多区域）时同步切换到区域域名。非 Vertex 地址或已含 projects 时原样返回。
func VertexProjectURL(rawURL, projectID, location string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || projectID == "" || !strings.HasSuffix(parsed.Host, "aiplatform.googleapis.com") ||
		strings.Contains(parsed.Path, "/projects/") {
		return rawURL
	}
	index := strings.Index(parsed.Path, "/publishers/")
	if index < 0 {
		return rawURL
	}
	location = strings.TrimSpace(location)
	switch location {
	case "":
		location = "global"
		if region, ok := strings.CutSuffix(parsed.Host, "-aiplatform.googleapis.com"); ok && region != "" {
			location = region
		}
	case "global", "us", "eu":
		parsed.Host = "aiplatform.googleapis.com"
	default:
		parsed.Host = location + "-aiplatform.googleapis.com"
	}
	parsed.Path = parsed.Path[:index] + "/projects/" + projectID + "/locations/" + location + parsed.Path[index:]
	parsed.RawPath = ""
	return parsed.String()
}

// LoadGoogleCredentialsFile 读取并校验服务账号凭据文件。
func LoadGoogleCredentialsFile(path string) (*GoogleServiceAccount, error) {
	raw, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return nil, fmt.Errorf("读取凭据文件失败: %w", err)
	}
	account, ok := ParseGoogleServiceAccount(string(raw))
	if !ok {
		return nil, errors.New("凭据文件不是有效的 Google 服务账号 JSON（需包含 type=service_account、client_email 与 private_key）")
	}
	return account, nil
}

// providerGoogleServiceAccount 按优先级取 Provider 的服务账号：凭据文件 > API Key 中的 JSON。
func providerGoogleServiceAccount(provider model.Provider) (*GoogleServiceAccount, error) {
	if provider.CredentialsFile != nil && strings.TrimSpace(*provider.CredentialsFile) != "" {
		return LoadGoogleCredentialsFile(*provider.CredentialsFile)
	}
	if provider.APIKey != nil {
		if account, ok := ParseGoogleServiceAccount(*provider.APIKey); ok {
			return account, nil
		}
	}
	return nil, nil
}

// ResolveGoogleServiceAccountAuth 在 Provider 使用服务账号（凭据文件或粘贴的 JSON）时返回补全后的地址与 Bearer 令牌；
// 普通 API Key 返回原地址与空令牌。
func (r *Registry) ResolveGoogleServiceAccountAuth(ctx context.Context, client *http.Client, provider model.Provider, rawURL string) (string, string, error) {
	account, err := providerGoogleServiceAccount(provider)
	if err != nil || account == nil {
		return rawURL, "", err
	}
	if r == nil || client == nil {
		return rawURL, "", errors.New("服务账号换票未配置出站客户端")
	}
	token, err := r.google.accessToken(ctx, client, account)
	if err != nil {
		return rawURL, "", err
	}
	projectID := account.ProjectID
	if provider.GCPProjectID != nil && strings.TrimSpace(*provider.GCPProjectID) != "" {
		projectID = strings.TrimSpace(*provider.GCPProjectID)
	}
	location := ""
	if provider.GCPLocation != nil {
		location = *provider.GCPLocation
	}
	return VertexProjectURL(rawURL, projectID, location), token, nil
}

// ApplyGoogleBearer 用 access token 替换协议默认的 API Key 头；用户显式覆盖 Authorization 时不处理。
func ApplyGoogleBearer(header http.Header, provider model.Provider, token string) {
	if token == "" {
		return
	}
	header.Del(model.HeaderGoogleAPIKey)
	header.Del(model.HeaderXAPIKey)
	for _, custom := range []map[string]string{provider.Headers, provider.HeaderOverrides} {
		for key := range custom {
			if strings.EqualFold(key, model.HeaderAuthorization) {
				return
			}
		}
	}
	header.Set(model.HeaderAuthorization, model.BearerPrefix+token)
}

// VertexPublisherModelsEndpoint 把 Vertex 模型列表地址改写为 v1beta1 publisher 列表：
// v1 与项目级路径均不提供 publisher 模型列表（实测 404）。
func VertexPublisherModelsEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil || !strings.HasSuffix(parsed.Host, "aiplatform.googleapis.com") ||
		!strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/publishers/google/models") {
		return endpoint
	}
	return "https://aiplatform.googleapis.com/v1beta1/publishers/google/models?pageSize=200"
}
