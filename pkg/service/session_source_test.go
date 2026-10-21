package service

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestSessionSourceTypeFromDBMatchesCMPAliases(t *testing.T) {
	tests := []struct {
		source string
		want   model.SessionSourceType
	}{
		{source: " Xcode App ", want: model.SessionSourceXcode},
		{source: "zed-editor", want: model.SessionSourceZed},
		{source: "IntelliJ IDEA", want: model.SessionSourceIntelliJ},
		{source: "Android Studio", want: model.SessionSourceAndroidStudio},
		{source: "PyCharm", want: model.SessionSourceJetBrains},
		{source: "VS Code", want: model.SessionSourceVSCode},
		{source: "Antigravity CLI", want: model.SessionSourceCLI},
	}

	for _, tt := range tests {
		t.Run(tt.source, func(t *testing.T) {
			if got := sessionSourceTypeFromDB(tt.source); got != tt.want {
				t.Fatalf("sessionSourceTypeFromDB(%q) = %q, want %q", tt.source, got, tt.want)
			}
		})
	}
}
