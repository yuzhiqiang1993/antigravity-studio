package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 回调页必须内联应用图标 Data URI（避免回调后临时监听立即关闭导致二次请求 /app-icon.png 破图），
// 同时保留 /app-icon.png 路由。
func TestOAuthCallbackPageServesAppIcon(t *testing.T) {
	rec := httptest.NewRecorder()
	writeOAuthCallbackPage(rec, http.StatusOK, true, "授权成功", "消息", "提示")
	dataURI := getAppIconDataURI()
	if !strings.HasPrefix(dataURI, "data:image/png;base64,") || len(dataURI) <= len("data:image/png;base64,") {
		t.Fatal("应用图标 Data URI 为空")
	}
	if !strings.Contains(rec.Body.String(), `src="`+dataURI+`"`) {
		t.Fatal("回调页未内联应用图标 Data URI")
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
