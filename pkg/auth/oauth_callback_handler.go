package auth

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ExtractAuthCode 从完整回调 URL、查询串或纯授权码中提取 code。
func ExtractAuthCode(rawInput string) (string, error) {
	trimmed := strings.TrimSpace(rawInput)
	if trimmed == "" {
		return "", fmt.Errorf("授权代码或回调 URL 不能为空")
	}

	if u, err := url.Parse(trimmed); err == nil {
		if code := u.Query().Get("code"); code != "" {
			return code, nil
		}
	}

	// 退化为文本截取，兼容只粘贴了 ?code=... 或带额外空白的输入
	if idx := strings.Index(trimmed, "code="); idx >= 0 {
		code := trimmed[idx+len("code="):]
		if end := strings.IndexAny(code, "&#\n\r\t "); end >= 0 {
			code = code[:end]
		}
		if unescaped, err := url.QueryUnescape(code); err == nil {
			code = unescaped
		}
		if code != "" {
			return code, nil
		}
		return "", fmt.Errorf("无法从输入中提取有效的授权码 code")
	}

	// 纯授权码本身不含空白与查询分隔符
	if !strings.ContainsAny(trimmed, " \n\r\t&") {
		return trimmed, nil
	}

	return "", fmt.Errorf("无法从输入中提取有效的授权码 code")
}

func (m *OAuthFlowManager) callbackHandler(flow *activeOAuthFlow) http.Handler {
	lang := flow.language
	mux := http.NewServeMux()
	mux.HandleFunc("/app-icon.png", handleAppIcon)
	mux.HandleFunc(oauthCallbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		callbackState := q.Get("state")
		code := q.Get("code")
		authErr := q.Get("error")

		if authErr != "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false, lang,
				msgAuthFailed.Text(lang), fmt.Sprintf(msgGoogleAuthError.Text(lang), authErr), msgAuthRetry.Text(lang))
			flow.reportError(fmt.Errorf("google auth error: %s", authErr))
			return
		}

		if callbackState != flow.state || code == "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false, lang,
				msgAuthInvalid.Text(lang), msgAuthStale.Text(lang), msgAuthRetry.Text(lang))
			flow.reportError(fmt.Errorf("state mismatch or missing code"))
			return
		}

		// 监听器可能已被下一轮授权取代，换票必须沿用校验 state 的同一流程。
		acc, err := m.exchangeTokenAndFetchProfile(flow, code)
		if err != nil {
			writeOAuthCallbackPage(w, http.StatusBadGateway, false, lang,
				msgAuthIncomplete.Text(lang), fmt.Sprintf(msgExchangeFailed.Text(lang), err), msgCheckProxy.Text(lang))
			flow.reportError(err)
			return
		}

		writeOAuthCallbackPage(w, http.StatusOK, true, lang,
			msgAuthOK.Text(lang), msgAuthLinked.Text(lang), msgAuthClose.Text(lang))

		select {
		case flow.accountChan <- acc:
		default:
		}
		// 异步关闭监听，避免在当前回调请求内同步等待 server.Shutdown 超时，
		// 且保证已写入的 flow.accountChan 先被等待方消费。
		go m.finishFlow(flow)
	})
	return mux
}

const oauthCallbackPath = "/auth/callback"

// 回调可能重入，不让过期错误阻塞 HTTP 响应。
func (flow *activeOAuthFlow) reportError(err error) {
	select {
	case flow.errChan <- err:
	default:
	}
}
