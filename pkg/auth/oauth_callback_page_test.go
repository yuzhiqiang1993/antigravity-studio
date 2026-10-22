package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 回调页必须带上应用图标，且图标能由同一个回调服务器返回。
func TestOAuthCallbackPageServesAppIcon(t *testing.T) {
	rec := httptest.NewRecorder()
	writeOAuthCallbackPage(rec, http.StatusOK, true, "授权成功", "消息", "提示")
	if !strings.Contains(rec.Body.String(), `src="/app-icon.png"`) {
		t.Fatal("回调页未引用应用图标")
	}

	iconRec := httptest.NewRecorder()
	handleAppIcon(iconRec, httptest.NewRequest(http.MethodGet, "/app-icon.png", nil))
	if iconRec.Code != http.StatusOK {
		t.Fatalf("图标路由状态码 = %d", iconRec.Code)
	}
	if ct := iconRec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("图标 Content-Type = %q", ct)
	}
	if len(iconRec.Body.Bytes()) == 0 {
		t.Fatal("图标内容为空")
	}
}

// 回调页会把回调参数写进页面，必须转义；失败态需切换配色。
func TestOAuthCallbackPageEscapesAndSwitchesTone(t *testing.T) {
	rec := httptest.NewRecorder()
	writeOAuthCallbackPage(rec, http.StatusBadRequest, false, "授权失败", `<script>alert(1)</script>`, "请重试")
	body := rec.Body.String()

	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("回调参数未转义，存在 XSS 风险")
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("回调参数未按 HTML 实体输出")
	}
	if !strings.Contains(body, `class="fail"`) {
		t.Fatal("失败态未切换到 fail 配色")
	}

	okRec := httptest.NewRecorder()
	writeOAuthCallbackPage(okRec, http.StatusOK, true, "授权成功", "消息", "提示")
	if !strings.Contains(okRec.Body.String(), `class="ok"`) {
		t.Fatal("成功态未使用 ok 配色")
	}
}
