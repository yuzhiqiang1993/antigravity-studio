//go:build darwin

package browser

import "testing"

func TestParseDarwinDefaultBrowserBundleID(t *testing.T) {
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>LSHandlers</key><array>
	<dict>
		<key>LSHandlerRoleAll</key>
		<string>org.mozilla.firefox</string>
		<key>LSHandlerURLScheme</key>
		<string>http</string>
	</dict>
	<dict>
		<key>LSHandlerRoleAll</key>
		<string>com.google.chrome</string>
		<key>LSHandlerURLScheme</key>
		<string>https</string>
	</dict>
</array></dict></plist>`
	if got := parseDarwinDefaultBrowserBundleID(xml); got != "com.google.chrome" {
		t.Fatalf("expected https handler com.google.chrome, got %q", got)
	}

	httpOnly := `<dict><key>LSHandlerRoleAll</key><string>company.thebrowser.browser</string><key>LSHandlerURLScheme</key><string>http</string></dict>`
	if got := parseDarwinDefaultBrowserBundleID(httpOnly); got != "company.thebrowser.browser" {
		t.Fatalf("expected http fallback company.thebrowser.browser, got %q", got)
	}
}
