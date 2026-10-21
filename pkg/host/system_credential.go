package host

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

const (
	CredentialService = "gemini"
	CredentialAccount = "antigravity"
	CredentialTarget  = "gemini:antigravity"
)

// SystemCredentialSnapshot 记录切号前系统级凭据的物理状态，用于原子事务回滚
type SystemCredentialSnapshot struct {
	Backend       string
	Existed       bool
	OriginalBytes []byte
}

// SystemCredentialStore 系统凭据存储契约（1:1 对齐 CMP SystemCredentialInjector）
type SystemCredentialStore interface {
	Capture(ctx context.Context) (*SystemCredentialSnapshot, error)
	Inject(ctx context.Context, account model.AccountInfo) error
	Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error
}

// BuildCredentialPayload 构造语言服务所需的规范系统凭据载荷
// macOS 平台采用 "go-keyring-base64:" + Base64(tokenJson)
// Windows 平台直接采用 tokenJson 明文字节
func BuildCredentialPayload(account model.AccountInfo, isDarwin bool) string {
	expirySec := account.Tokens.ExpiryTimestamp
	if expirySec >= 10_000_000_000 {
		expirySec /= 1000
	}
	expiryIso := time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000Z")

	tokenType := strings.TrimSpace(account.Tokens.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}

	tokenObj := map[string]any{
		"access_token":  account.Tokens.AccessToken,
		"token_type":    tokenType,
		"refresh_token": account.Tokens.RefreshToken,
		"expiry":        expiryIso,
	}

	root := map[string]any{
		"token":       tokenObj,
		"auth_method": "consumer",
	}

	if account.Tokens.IDToken != nil && strings.TrimSpace(*account.Tokens.IDToken) != "" {
		root["id_token"] = strings.TrimSpace(*account.Tokens.IDToken)
	}

	data, _ := json.Marshal(root)

	if isDarwin {
		b64 := base64.StdEncoding.EncodeToString(data)
		return "go-keyring-base64:" + b64
	}

	return string(data)
}
