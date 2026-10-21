package host_test

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/host"
)

func TestClassifyProcessCommand_VSCode(t *testing.T) {
	cases := []struct {
		cmdLine  string
		expected string
	}{
		{
			cmdLine:  "/Users/test/google.google-antigravity-1.142.0/bin/language_server_macos_arm --hub-port 8345",
			expected: "VS Code",
		},
		{
			cmdLine:  "/Applications/Visual Studio Code.app/Contents/Frameworks/Code Helper.app/Contents/MacOS/Code Helper",
			expected: "VS Code",
		},
		{
			cmdLine:  "C:\\Users\\test\\AppData\\Local\\Programs\\Microsoft VS Code\\Code.exe",
			expected: "VS Code",
		},
		{
			cmdLine:  "/Applications/Antigravity IDE.app/Contents/MacOS/Antigravity IDE --subclient_type ide",
			expected: "Antigravity IDE",
		},
		{
			cmdLine:  "/Applications/Antigravity.app/Contents/MacOS/Antigravity",
			expected: "Antigravity 2.0",
		},
		{
			cmdLine:  "/usr/local/bin/agy --flag",
			expected: "Antigravity CLI",
		},
		{
			cmdLine:  "/opt/idea/bin/idea",
			expected: "JetBrains",
		},
	}

	for _, c := range cases {
		actual := host.ClassifyProcessCommand(c.cmdLine)
		if actual != c.expected {
			t.Errorf("ClassifyProcessCommand(%q) = %q, expected %q", c.cmdLine, actual, c.expected)
		}
	}
}
