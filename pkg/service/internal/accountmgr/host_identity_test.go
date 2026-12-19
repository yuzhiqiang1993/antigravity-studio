package accountmgr

import "testing"

func TestProxyHostActiveEmailNeverUsesDisplayAggregate(t *testing.T) {
	emails := map[string]string{"app_cli": "display@example.invalid", "app": "app@example.invalid", "ide": "ide@example.invalid"}
	for source, want := range map[string]string{"Antigravity App": emails["app"], "Antigravity IDE": emails["ide"], "Antigravity CLI": "", "VS Code": "", "app_cli": ""} {
		if got := proxyHostActiveEmail(emails, source); got != want {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
	delete(emails, "app")
	emails["cli"], emails["vscode"] = "cli@example.invalid", "vscode@example.invalid"
	if proxyHostActiveEmail(emails, "Antigravity App") != "" || proxyHostActiveEmail(emails, "Antigravity CLI") != emails["cli"] || proxyHostActiveEmail(emails, "VS Code") != emails["vscode"] {
		t.Fatal("missing app identity or distinct CLI/VS Code identities conflated")
	}
}
