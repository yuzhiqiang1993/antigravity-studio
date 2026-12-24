package themes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func TestReadHostContrastStrong(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	if ReadHostContrastStrong(cfgPath) {
		t.Fatal("missing config.json should default to non-strong contrast")
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"contrast":"CONTRAST_LEVEL_DEFAULT"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ReadHostContrastStrong(cfgPath) {
		t.Fatal("CONTRAST_LEVEL_DEFAULT should not be strong")
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"contrast":"CONTRAST_LEVEL_STRONG"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !ReadHostContrastStrong(cfgPath) {
		t.Fatal("CONTRAST_LEVEL_STRONG should report strong=true")
	}
	if err := os.WriteFile(cfgPath, []byte(`{"userSettings":{"contrast":"CONTRAST_LEVEL_DEFAULT","conversationWidth":"CONVERSATION_WIDTH_WIDE"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st := ReadHostActiveThemeState(cfgPath)
	if st.ContrastStrong || !st.ConversationWide {
		t.Fatalf("expected ContrastStrong=false ConversationWide=true, got %+v", st)
	}
}

func TestSyncInstalledHostDisplayAdaptColumnHalf(t *testing.T) {
	root := t.TempDir()
	packDir := filepath.Join(root, "fluid-pack")
	writeContrastFixturePack(t, packDir, `{
  "id": "fluid-light",
  "label": "Fluid",
  "mode": "light",
  "seeds": {"background":"#ffffff","foreground":"#1a1d24","primary":"#2e6be6","primaryForeground":"#ffffff","codeForeground":"#0033b3"},
  "wallpapers": {"chat": {"src":"assets/chat.svg","opacity":0.7,"opacityDefault":0.7,"opacityStrong":1}}
}`)
	svgPath := filepath.Join(packDir, "assets", "chat.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg xmlns="http://www.w3.org/2000/svg"><style>:root{--ag-col-half:384px}</style></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	plainSVG := filepath.Join(packDir, "assets", "a.svg")
	plainBefore, _ := os.ReadFile(plainSVG)

	n, err := SyncInstalledHostDisplayAdapt(root, true, true)
	if err != nil || n != 1 {
		t.Fatalf("expected 1 pack updated, got n=%d err=%v", n, err)
	}
	gotWide, _ := os.ReadFile(svgPath)
	if string(gotWide) != `<svg xmlns="http://www.w3.org/2000/svg"><style>:root{--ag-col-half:512px}</style></svg>` {
		t.Fatalf("expected --ag-col-half:512px, got %s", string(gotWide))
	}
	plainAfter, _ := os.ReadFile(plainSVG)
	if string(plainBefore) != string(plainAfter) {
		t.Fatal("svg without --ag-col-half should stay untouched")
	}

	// 幂等校验
	n, err = SyncInstalledHostDisplayAdapt(root, true, true)
	if err != nil || n != 0 {
		t.Fatalf("expected idempotent 0 updates, got n=%d err=%v", n, err)
	}

	// 切回常规宽度 + 默认对比度
	n, err = SyncInstalledHostDisplayAdapt(root, false, false)
	if err != nil || n != 1 {
		t.Fatalf("expected 1 pack reverted, got n=%d err=%v", n, err)
	}
	gotDefault, _ := os.ReadFile(svgPath)
	if string(gotDefault) != `<svg xmlns="http://www.w3.org/2000/svg"><style>:root{--ag-col-half:384px}</style></svg>` {
		t.Fatalf("expected --ag-col-half:384px, got %s", string(gotDefault))
	}
}

func TestSyncInstalledHostContrastOpacity(t *testing.T) {
	root := t.TempDir()

	// 1. 声明了 opacityDefault / opacityStrong 的主题
	adaptDir := filepath.Join(root, "dev-evolution")
	writeContrastFixturePack(t, adaptDir, `{
  "id": "dev-light",
  "label": "Dev",
  "mode": "light",
  "seeds": {"background":"#ffffff","foreground":"#1a1d24","primary":"#2e6be6","primaryForeground":"#ffffff","codeForeground":"#0033b3"},
  "wallpapers": {
    "home": {"src":"assets/a.svg","opacity":1},
    "chat": {"src":"assets/a.svg","rendering":"auto","opacity":0.8,"opacityDefault":0.8,"opacityStrong":1}
  }
}`)

	// 2. 仅声明 opacityStrong（省略 opacityDefault）的主题，应自动记住初始 opacity=0.75
	autoDefaultDir := filepath.Join(root, "auto-default")
	writeContrastFixturePack(t, autoDefaultDir, `{
  "id": "auto-light",
  "label": "Auto",
  "mode": "light",
  "seeds": {"background":"#ffffff","foreground":"#1a1d24","primary":"#2e6be6","primaryForeground":"#ffffff","codeForeground":"#0033b3"},
  "wallpapers": {
    "chat": {"src":"assets/a.svg","opacity":0.75,"opacityStrong":0.95}
  }
}`)

	// 3. 普通未声明 opacityStrong 的主题，应完全保持不动
	plainDir := filepath.Join(root, "plain-theme")
	writeContrastFixturePack(t, plainDir, `{
  "id": "plain-light",
  "label": "Plain",
  "mode": "light",
  "seeds": {"background":"#ffffff","foreground":"#1a1d24","primary":"#2e6be6","primaryForeground":"#ffffff","codeForeground":"#0033b3"},
  "wallpapers": {
    "chat": {"src":"assets/a.svg","opacity":0.6}
  }
}`)
	plainThemePath := filepath.Join(plainDir, "themes", "light.json")
	plainBefore, err := os.ReadFile(plainThemePath)
	if err != nil {
		t.Fatal(err)
	}

	// 切到「增强」对比度：dev-evolution -> 1.0，auto-default -> 0.95（并回填 opacityDefault=0.75），plain 不变
	n, err := SyncInstalledHostContrastOpacity(root, true)
	if err != nil {
		t.Fatalf("SyncInstalledHostContrastOpacity(strong=true) failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 packs updated, got %d", n)
	}
	assertChatOpacity(t, filepath.Join(adaptDir, "themes", "light.json"), 1.0, 0.8, 1.0)
	assertChatOpacity(t, filepath.Join(autoDefaultDir, "themes", "light.json"), 0.95, 0.75, 0.95)
	plainAfter, err := os.ReadFile(plainThemePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(plainBefore) != string(plainAfter) {
		t.Fatal("plain theme without opacityStrong should not be modified")
	}

	// 幂等性：再次同步 strong=true 不应写盘
	adaptPath := filepath.Join(adaptDir, "themes", "light.json")
	info1, err := os.Stat(adaptPath)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	n, err = SyncInstalledHostContrastOpacity(root, true)
	if err != nil || n != 0 {
		t.Fatalf("expected idempotent 0 updates, got n=%d err=%v", n, err)
	}
	info2, err := os.Stat(adaptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !info1.ModTime().Equal(info2.ModTime()) {
		t.Fatal("idempotent sync should not rewrite theme file")
	}

	// 切回「默认」对比度：dev-evolution -> 0.8，auto-default -> 0.75
	n, err = SyncInstalledHostContrastOpacity(root, false)
	if err != nil {
		t.Fatalf("SyncInstalledHostContrastOpacity(strong=false) failed: %v", err)
	}
	if n != 2 {
		t.Fatalf("expected 2 packs updated back to default, got %d", n)
	}
	assertChatOpacity(t, adaptPath, 0.8, 0.8, 1.0)
	assertChatOpacity(t, filepath.Join(autoDefaultDir, "themes", "light.json"), 0.75, 0.75, 0.95)

	// 验证 LoadEditableDirectory 无损保留 OpacityDefault / OpacityStrong
	editable, err := LoadEditableDirectory(adaptDir, model.ThemeSourceAntigravityPlugin, "dev-evolution")
	if err != nil {
		t.Fatalf("LoadEditableDirectory failed: %v", err)
	}
	if len(editable.Variants) != 1 || editable.Variants[0].Wallpapers.Chat == nil {
		t.Fatalf("unexpected editable variants: %+v", editable.Variants)
	}
	chat := editable.Variants[0].Wallpapers.Chat
	if chat.Opacity != 0.8 || chat.OpacityDefault != 0.8 || chat.OpacityStrong != 1.0 {
		t.Fatalf("editable chat wallpaper lost contrast opacity fields: %+v", chat)
	}
}

func writeContrastFixturePack(t *testing.T, packDir, themeJSON string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(packDir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(packDir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "plugin.json"), []byte(`{"name":"pack","displayName":"Pack","version":"1.0.0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "assets", "a.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "themes", "light.json"), []byte(themeJSON), 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertChatOpacity(t *testing.T, themePath string, wantOp, wantDefault, wantStrong float64) {
	t.Helper()
	raw, err := os.ReadFile(themePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Wallpapers struct {
			Chat struct {
				Opacity        float64 `json:"opacity"`
				OpacityDefault float64 `json:"opacityDefault"`
				OpacityStrong  float64 `json:"opacityStrong"`
			} `json:"chat"`
		} `json:"wallpapers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	got := doc.Wallpapers.Chat
	if got.Opacity != wantOp || got.OpacityDefault != wantDefault || got.OpacityStrong != wantStrong {
		t.Fatalf("%s chat opacity mismatch: got (op=%v def=%v strong=%v), want (op=%v def=%v strong=%v)",
			themePath, got.Opacity, got.OpacityDefault, got.OpacityStrong, wantOp, wantDefault, wantStrong)
	}
}
