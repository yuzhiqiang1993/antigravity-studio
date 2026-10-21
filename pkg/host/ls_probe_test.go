package host

import "testing"

func TestParseLanguageServerUserStatus(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "camelCase userStatus",
			body: `{"userStatus":{"email":"a.b@example.com","name":"A"}}`,
			want: "a.b@example.com",
		},
		{
			name: "snake_case user_status",
			body: `{"user_status":{"email":"c@example.co.uk"}}`,
			want: "c@example.co.uk",
		},
		{
			name: "missing userStatus",
			body: `{"somethingElse":{}}`,
			want: "",
		},
		{
			name: "invalid email",
			body: `{"userStatus":{"email":"not-an-email"}}`,
			want: "",
		},
		{
			name: "empty email",
			body: `{"userStatus":{"email":"  "}}`,
			want: "",
		},
		{
			name: "malformed json",
			body: `{`,
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseLanguageServerUserStatus([]byte(tc.body)); got != tc.want {
				t.Errorf("parseLanguageServerUserStatus(%s) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestExtractCommandFlag(t *testing.T) {
	cmd := `/Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone ` +
		`--https_server_port 0 --csrf_token abc-123 --app_data_dir antigravity --subclient_type hub`

	if got := extractCommandFlag(cmd, "--csrf_token"); got != "abc-123" {
		t.Errorf("csrf_token = %q", got)
	}
	if got := extractCommandFlag(cmd, "--app_data_dir"); got != "antigravity" {
		t.Errorf("app_data_dir = %q", got)
	}
	if got := extractCommandFlag(cmd, "--subclient_type"); got != "hub" {
		t.Errorf("subclient_type = %q", got)
	}
	if got := extractCommandFlag(cmd, "--https_server_port"); got != "0" {
		t.Errorf("https_server_port = %q", got)
	}
	if got := extractCommandFlag(cmd, "--missing_flag"); got != "" {
		t.Errorf("missing_flag = %q", got)
	}
}

func TestMatchesHostProcess(t *testing.T) {
	appCmd := `/Applications/Antigravity.app/Contents/Resources/bin/language_server --app_data_dir antigravity --subclient_type hub`
	ideCmd := `/Applications/Antigravity IDE.app/Contents/Resources/app/extensions/antigravity/bin/language_server_macos_arm --app_data_dir antigravity-ide --subclient_type ide`
	studioCmd := `/Applications/Antigravity Studio.app/Contents/MacOS/antigravity-studio`

	if !matchesHostProcess("app", appCmd) {
		t.Error("App language_server should match app host")
	}
	if matchesHostProcess("ide", appCmd) {
		t.Error("App language_server must not match ide host")
	}
	if !matchesHostProcess("ide", ideCmd) {
		t.Error("IDE language_server should match ide host")
	}
	if matchesHostProcess("app", ideCmd) {
		t.Error("IDE language_server must not match app host")
	}
	if matchesHostProcess("app", studioCmd) {
		t.Error("Studio process must never be treated as a host")
	}
}
