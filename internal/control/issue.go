package control

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/internal/control/wire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// 公开反馈不复制原始异常。对用户补充的文字，发现可疑片段时整份退回本机修改。
var privateIssueText = regexp.MustCompile(`(?i)(@|://|\\\\|[a-z]:[\\/]|(?:^|[^a-z0-9])/(?:[^/\s]+/)+|~/|` +
	`\b(?:\d{1,3}\.){3}\d{1,3}\b|(?:[0-9a-f]{0,4}:){2,}[0-9a-f:]{0,4}|` +
	`(?:authorization|cookie|passwd|password|secret|api[ _-]?key|` +
	`(?:access|refresh|id)[ _-]?token|token|credential|proxy[ _-]?auth|密码|密钥|口令|验证码)\s*["']?\s*[:=：]|` +
	`\bbearer\s+|\b(?:sk-|gh[pousr]_|github_pat_|AIza|ya29\.|1//|eyJ)[\w./+-]{4,}|` +
	`[a-zA-Z0-9_+/-]{32,}|-----BEGIN |(?m:^\s*(?:user|assistant|system|用户|助手)\s*[:：])|%[0-9a-f]{2})`)

func (s *Server) handleIssueDraft(w http.ResponseWriter, r *http.Request) {
	var req wire.IssueDraftRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "反馈参数格式无效")
		return
	}
	info := s.studioService.GetAppInfo()
	if id := strings.TrimSpace(req.ID); id != "" {
		failure, err := s.lookupFailure(id, "", "")
		if err != nil {
			writeError(w, http.StatusNotFound, "FAILURE_NOT_FOUND", "未找到这条失败记录，请在调用日志中重新选择")
			return
		}
		req = issueFromFailure(req, info, failure)
	}
	draft, err := publicIssueDraft(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ISSUE", err.Error())
		return
	}
	writeEnvelope(w, http.StatusOK, Envelope{OK: true, Data: responseData(draft), NextActions: []string{"这是本机预览，尚未提交。请核对仓库、标题和公开内容，由用户打开链接确认提交。"}})
}

func issueFromFailure(req wire.IssueDraftRequest, info model.AppInfo, f failureResponse) wire.IssueDraftRequest {
	host := "未知客户端"
	if ht := model.NormalizeCoreHostType(f.ClientSource); ht != "" {
		host = model.HostDisplayName(ht)
	}
	status := "未收到 HTTP 状态码"
	if f.StatusCode >= 100 && f.StatusCode <= 599 {
		status = fmt.Sprintf("HTTP %d", f.StatusCode)
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = host + " 请求失败（" + status + "）"
	}
	// 模型名可能是自定义的私有部署名，不自动写入公开内容。
	when := time.UnixMilli(f.Timestamp).UTC().Format("2006-01-02 15:04 UTC")
	details := strings.TrimSpace(req.Body)
	if details == "" {
		details = "复现步骤和已尝试的操作待补充。"
	}
	req.Body = fmt.Sprintf("## 环境\nStudio %s · %s %s · %s\n\n## 现象\n%s 请求失败，%s。\n\n## 复现与排查\n%s", info.Version, info.Platform, info.Architecture, host, when, status, details)
	return req
}

func publicIssueDraft(req wire.IssueDraftRequest) (issueDraftResponse, error) {
	title, body := strings.TrimSpace(req.Title), strings.TrimSpace(req.Body)
	if title == "" || body == "" || strings.ContainsAny(title, "\r\n") {
		return issueDraftResponse{}, fmt.Errorf("请选择一条失败记录，或提供单行标题和公开说明")
	}
	if len(title) > 600 || len(body) > 6000 {
		return issueDraftResponse{}, fmt.Errorf("请缩短标题和正文，保留必要的复现步骤")
	}
	if privateIssueText.MatchString(title + "\n" + body) {
		return issueDraftResponse{}, fmt.Errorf("疑似包含私人信息。请去掉邮箱、网络地址、文件路径、密钥、日志和对话内容后重试")
	}
	issues := model.UpdateIssuesURL
	switch strings.TrimSpace(req.Repo) {
	case "studio", "":
	case "themes":
		issues = model.ThemesRepositoryURL + "/issues"
	default:
		return issueDraftResponse{}, fmt.Errorf("反馈仓库仅支持 studio 或 themes")
	}
	link := issues + "/new?" + url.Values{"title": {title}, "body": {body}}.Encode()
	if len(link) > 8000 {
		return issueDraftResponse{}, fmt.Errorf("反馈链接过长，请精简复现步骤")
	}
	return issueDraftResponse{URL: link, IssuesURL: issues, Title: title, Body: body}, nil
}
