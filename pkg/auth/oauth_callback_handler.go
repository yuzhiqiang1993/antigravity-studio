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

// SubmitManualCode 支持手动粘贴完整回调 URL 或 code。
func (m *OAuthFlowManager) SubmitManualCode(rawInput string) (string, error) {
	code, err := ExtractAuthCode(rawInput)
	if err != nil {
		return "", err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeFlow != nil {
		if m.activeFlow.codeChan != nil {
			trySend(m.activeFlow.codeChan, code)
		}
		if m.activeFlow.manualCodeChan != nil {
			trySend(m.activeFlow.manualCodeChan, code)
		}
	}

	return code, nil
}

func (m *OAuthFlowManager) callbackHandler(flow *activeOAuthFlow) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/app-icon.png", handleAppIcon)
	mux.HandleFunc("/oauth2callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		callbackState := q.Get("state")
		code := q.Get("code")
		authErr := q.Get("error")

		if authErr != "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false,
				"授权失败",
				"Google 返回错误："+authErr,
				"关掉这个标签页，回到客户端重新发起授权。")
			trySend(flow.errChan, fmt.Errorf("google auth error: %s", authErr))
			return
		}

		if callbackState != flow.state || code == "" {
			writeOAuthCallbackPage(w, http.StatusBadRequest, false,
				"授权校验未通过",
				"回调状态校验失败，授权链接可能已失效或来自其他窗口。",
				"关掉这个标签页，回到客户端重新发起授权。")
			trySend(flow.errChan, fmt.Errorf("state mismatch or missing code"))
			return
		}

		trySend(flow.codeChan, code)

		acc, err := m.ExchangeTokenAndFetchProfile(code)
		if err != nil {
			writeOAuthCallbackPage(w, http.StatusBadGateway, false,
				"授权未完成",
				"向 Google 换取凭据失败："+err.Error(),
				"请检查系统代理或 Studio「设置 → 网络代理」配置后，回到客户端重新发起授权，或复制浏览器地址栏链接粘贴至客户端重试。")
			trySend(flow.errChan, err)
			return
		}

		writeOAuthCallbackPage(w, http.StatusOK, true,
			"授权成功",
			"Google 账号已成功关联，额度数据正在同步。",
			"可以关掉这个标签页了，回到客户端即可继续使用。")

		trySend(flow.accountChan, acc)
		// 异步关闭监听，避免在当前回调请求内同步等待 server.Shutdown 超时，
		// 且保证已写入的 flow.accountChan 先被等待方消费。
		go m.finishFlow(flow)
	})
	return mux
}
