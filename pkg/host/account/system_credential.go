package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

const (
	CredentialService        = "gemini"
	CredentialAccount        = "antigravity"
	CredentialTarget         = CredentialService + ":" + CredentialAccount
	unifiedCredentialAccount = "antigravity-unified"
)

// SystemCredentialSnapshot 记录切号前系统级凭据的物理状态，用于原子事务回滚
type SystemCredentialSnapshot struct {
	Backend       string
	slot          credentialSlot
	Existed       bool
	OriginalBytes []byte
	Windows       *windowsCredentialMetadata
}

func (s *SystemCredentialSnapshot) Clear() {
	if s == nil {
		return
	}
	clear(s.OriginalBytes)
	s.OriginalBytes = nil
	if s.Windows != nil {
		for i := range s.Windows.Attributes {
			clear(s.Windows.Attributes[i].Value)
		}
		s.Windows = nil
	}
}

// String 避免错误日志或调试输出意外包含凭据。
func (s *SystemCredentialSnapshot) String() string {
	if s == nil {
		return "SystemCredentialSnapshot(nil)"
	}
	return "SystemCredentialSnapshot(backend=" + s.Backend + ", secret=<redacted>)"
}

var ErrSystemCredentialUnsupported = errors.New("system credential backend unsupported on this platform")

// NoOpCredentialStore 保留名称兼容，但不能把未实现的系统后端报告为成功。
type NoOpCredentialStore struct{}

func (*NoOpCredentialStore) Capture(context.Context) (*SystemCredentialSnapshot, error) {
	return nil, ErrSystemCredentialUnsupported
}

func (*NoOpCredentialStore) Inject(context.Context, model.AccountInfo) error {
	return ErrSystemCredentialUnsupported
}

func (*NoOpCredentialStore) Restore(context.Context, *SystemCredentialSnapshot) error {
	return ErrSystemCredentialUnsupported
}

// SystemCredentialStore 系统凭据存储契约
type SystemCredentialStore interface {
	Capture(ctx context.Context) (*SystemCredentialSnapshot, error)
	Inject(ctx context.Context, account model.AccountInfo) error
	Restore(ctx context.Context, snapshot *SystemCredentialSnapshot) error
}

// BuildCredentialPayload 构造语言服务所需的规范系统凭据载荷
// macOS 平台采用 "go-keyring-base64:" + Base64(tokenJson)
// Windows 平台直接采用 tokenJson 明文字节
func BuildCredentialPayload(account model.AccountInfo, isDarwin bool) string {
	return switchCredentialSlot(account).payload(account, isDarwin)
}

func (slot credentialSlot) payload(account model.AccountInfo, isDarwin bool) string {
	expirySec := account.Tokens.NormalizedExpiryUnix()
	expiryIso := time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000Z")

	tokenType := strings.TrimSpace(account.Tokens.TokenType)
	if tokenType == "" {
		tokenType = "Bearer"
	}

	tokenObj := map[string]string{
		"access_token":  account.Tokens.AccessToken,
		"token_type":    tokenType,
		"refresh_token": account.Tokens.RefreshToken,
		"expiry":        expiryIso,
	}

	root := struct {
		Unified    bool              `json:"unified,omitempty"`
		AuthMethod string            `json:"auth_method"`
		IDToken    string            `json:"id_token,omitempty"`
		Email      string            `json:"id_token_email,omitempty"`
		Token      map[string]string `json:"token"`
	}{Unified: slot == unifiedSlot, AuthMethod: "consumer", Email: strings.TrimSpace(account.Profile.Email), Token: tokenObj}
	if account.Tokens.IDToken != nil {
		root.IDToken = strings.TrimSpace(*account.Tokens.IDToken)
	}
	data, _ := json.Marshal(root)

	if isDarwin {
		b64 := base64.StdEncoding.EncodeToString(data)
		return "go-keyring-base64:" + b64
	}

	return string(data)
}

func decodeSystemCredential(raw []byte) jsonwire.Object {
	data := bytes.TrimSpace(raw)
	if len(data) == 0 {
		return nil
	}
	if bytes.HasPrefix(data, []byte("0x")) || bytes.HasPrefix(data, []byte("0X")) {
		if decoded, err := hex.DecodeString(string(data[2:])); err == nil {
			data = bytes.TrimSpace(decoded)
		}
	} else if !bytes.HasPrefix(data, []byte("{")) && !bytes.HasPrefix(data, []byte("go-keyring-base64:")) && len(data)%2 == 0 {
		if decoded, err := hex.DecodeString(string(data)); err == nil {
			data = bytes.TrimSpace(decoded)
		}
	}
	const keyringPrefix = "go-keyring-base64:"
	if bytes.HasPrefix(data, []byte(keyringPrefix)) {
		b64 := strings.TrimSpace(string(data[len(keyringPrefix):]))
		decoded, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(b64, "="))
		}
		if err != nil {
			return nil
		}
		data = bytes.TrimSpace(decoded)
	}
	var root jsonwire.Object
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		return nil
	}
	return root
}

// ParseSystemCredentialPayload 解析系统凭据载荷（支持 Hex、go-keyring-base64: 前缀及原始 JSON）。
func ParseSystemCredentialPayload(raw []byte) (email, accessToken, refreshToken string, ok bool) {
	return systemCredentialFields(decodeSystemCredential(raw))
}

func systemCredentialFields(root jsonwire.Object) (email, accessToken, refreshToken string, ok bool) {
	tokenObj := root.Object("token")
	email = root.FirstString("id_token_email", "email", "user_email", "antigravity_cockpit_active_email")
	if email == "" && tokenObj != nil {
		email = tokenObj.FirstString("id_token_email", "email", "user_email")
	}
	accessToken = nestedStringField(root, tokenObj, "access_token")
	refreshToken = nestedStringField(root, tokenObj, "refresh_token")
	if !model.IsValidAccountEmail(email) {
		if profile := profileFromCredentialToken(accessToken); profile != nil {
			email = profile.Email
		} else if profile := profileFromCredentialToken(nestedStringField(root, tokenObj, "id_token")); profile != nil {
			email = profile.Email
		}
	}
	return email, accessToken, refreshToken, email != "" || accessToken != "" || refreshToken != ""
}
