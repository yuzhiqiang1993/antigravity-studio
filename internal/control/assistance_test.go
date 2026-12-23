package control

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestIssuePublicPreviewOnly(t *testing.T) {
	h := fixtureControls(t)
	for _, private := range []string{"abc@example.invalid", "10.0.0.1", "2001:db8::4", "/Users/me/secret", "C:\\Users\\Me", "Authorization: Bearer test-value", "password=secret", "用户：私聊", "sk-test_123456", "https://example.invalid?token=x"} {
		env := h.cliResult(t, "issue", "--title", "问题反馈", "--body", private)
		if env.OK || env.Data != nil || strings.Contains(env.Error, private) {
			t.Fatalf("sensitive draft accepted or echoed: %v", env.ErrorCode)
		}
	}
	env := h.mcpResult(t, "studio_issue_draft", `{"repo":"themes","title":"主题预览","body":"切到深色后无法预览"}`)
	var draft issueDraftResponse
	if !env.OK || json.Unmarshal(env.Data, &draft) != nil {
		t.Fatalf("failed draft: %v", env.Error)
	}
	u, err := url.Parse(draft.URL)
	if err != nil || u.Host != "github.com" || !strings.HasSuffix(u.Path, "/antigravity-themes/issues/new") || u.Query().Get("body") != draft.Body || draft.Title != "主题预览" {
		t.Fatal("wrong issue draft")
	}
}

func TestVerifyAfterSetupAndDraft(t *testing.T) {
	h, db := newActivityControlHarness(t)
	now := time.Now().Add(-time.Minute).UnixMilli()
	const id = "req_1764000000000_abcdef0123456789"
	_, err := db.DB().Exec(`INSERT INTO activity_logs
        (id,timestamp,method,path,client_source,model_id,status_code,duration_ms,error_message,is_subagent,is_official_passthrough,is_relayed,host_account_email,routed_account_email)
        VALUES (?1,?2,'POST','/v1/messages','app','gemini-3-pro',429,20,'someone@example.invalid',0,1,0,NULL,NULL),
        ('success',?2+200,'POST','/v1/messages','app','gemini-3-pro',200,45,NULL,0,1,1,'first@example.invalid','other@example.invalid'),
        ('stream',?2+300,'POST','/v1/messages','app','gemini-3-pro',200,70,'cut',0,1,0,NULL,NULL),
        ('child',?2+400,'POST','/v1/messages','app','gemini-3-pro',200,75,NULL,1,1,0,NULL,NULL),
        ('cli',?2+500,'POST','/v1/messages','cli','gemini-3-pro',200,70,NULL,0,1,0,NULL,NULL)`, id, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range []Envelope{h.cliResult(t, "issue", "--id", id), h.mcpResult(t, "studio_issue_draft", `{"id":"`+id+`"}`)} {
		var draft issueDraftResponse
		if !env.OK || json.Unmarshal(env.Data, &draft) != nil || strings.Contains(string(env.Data), id) || strings.Contains(string(env.Data), "example.invalid") || !strings.Contains(draft.Body, "429") || !strings.Contains(draft.Body, "Antigravity App") {
			t.Fatalf("invalid public projection: %s", env.Error)
		}
	}
	for _, since := range []int64{now, now + 201} {
		args := fmt.Sprintf(`{"host":"app","model":"gemini-3-pro","since":%d}`, since)
		for _, env := range []Envelope{h.mcpResult(t, "studio_verify", args), h.cliResult(t, "verify", "--host", "app", "--model", "gemini-3-pro", "--since", fmt.Sprint(since))} {
			var out verifyResponse
			if !env.OK || json.Unmarshal(env.Data, &out) != nil || out.Verified != (since == now) {
				t.Fatalf("bad verification %s: %+v", env.Error, out)
			}
			if out.Verified && (out.RequestAt != now+200 || out.ServedBy != "o***@example.invalid" || out.SignedIn != "f***@example.invalid" || !out.Relayed) {
				t.Fatal("wrong attribution")
			}
		}
	}
}

func TestSettingsReadbackAndSingleRule(t *testing.T) {
	h := fixtureControls(t)
	if err := h.configStore.Update(func(c *model.AppConfig) error {
		c.SubagentModelPolicy.RoleRules = []model.SubagentRoleRule{{ID: "existing", Match: "role:coder", Mode: "inherit", Enabled: true}}
		c.OutboundProxy.Auth = &model.ProxyAuth{Username: "private-username", Password: "private-password"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	env := h.cliResult(t, "settings", "--role", "research", "--subagent-model", "mock-model")
	if !env.OK {
		t.Fatal(env.Error)
	}
	env = h.mcpResult(t, "studio_settings_get", `{}`)
	var out settingsSummary
	if !env.OK || json.Unmarshal(env.Data, &out) != nil || strings.Contains(string(env.Data), "private-") {
		t.Fatal("invalid settings projection")
	}
	rules := out.Subagent.RoleRules
	if len(rules) != 2 || rules[0].ID != "existing" || rules[1].Match != "role:research" || model.StringOrEmpty(rules[1].ModelID) != "mock-model" {
		t.Fatalf("rules: %+v", rules)
	}
	if h.cliResult(t, "settings", "--role", "research", "--subagent-mode", "bad").OK {
		t.Fatal("invalid role mode accepted")
	}
	env = h.mcpResult(t, "studio_settings", `{"subagent":{"role":"research","remove":true}}`)
	if rules := h.configStore.Get().SubagentModelPolicy.RoleRules; !env.OK || len(rules) != 1 || rules[0].ID != "existing" {
		t.Fatal("should only remove specified rule")
	}
}
