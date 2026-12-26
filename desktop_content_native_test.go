//go:build mygo_nowebview

package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestNativeBuildExcludesWebView(t *testing.T) {
	if mygo.WebViewAvailable() {
		t.Fatal("原生构建仍启用了 WebView")
	}
}
