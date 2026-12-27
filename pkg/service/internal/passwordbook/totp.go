package passwordbook

import (
	"encoding/base32"
	"net/url"
	"strings"
)

// 仅离线解析 Google 验证器的 SHA1 / 6 位 / 30 秒格式。URI 解析错误可能包含原文，不向外传递。
func parseSeed(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	// Account Dock 旧格式只在本机截取密钥，不打开链接。
	raw = strings.TrimPrefix(raw, "https://2fa.live/tok/")
	if strings.Contains(raw, ":") {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "otpauth" || !strings.EqualFold(u.Host, "totp") || u.User != nil || u.Fragment != "" {
			return nil, ErrSeed
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || len(q["secret"]) != 1 || q.Has("counter") {
			return nil, ErrSeed
		}
		for key, want := range map[string]string{"algorithm": "SHA1", "digits": "6", "period": "30"} {
			if q.Has(key) && (len(q[key]) != 1 || !strings.EqualFold(q.Get(key), want)) {
				return nil, ErrSeed
			}
		}
		raw = q.Get("secret")
	}
	value := strings.ToUpper(strings.Join(strings.Fields(raw), ""))
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	if strings.HasSuffix(value, "=") {
		enc = base32.StdEncoding
	}
	decoded, err := enc.DecodeString(value)
	defer clear(decoded)
	if err != nil || len(decoded) < 10 || enc.EncodeToString(decoded) != value {
		return nil, ErrSeed
	}
	return []byte(strings.TrimRight(value, "=")), nil
}
