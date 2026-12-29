package kit

import (
	"bytes"
	"encoding/base64"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/service"
)

func TestAnimatedWallpaperSwitch(t *testing.T) {
	data, err := os.ReadFile("../testdata/moving-wall.svg")
	if err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		bus := service.NewEventBus()
		cfg := model.AppConfig{ThemeMode: "light", ThemeProfile: model.ThemeProfileConfig{Source: model.ThemeSourcePack, PackID: "day"}}
		load := func(mode string) model.ActiveThemePayload {
			raw := string(data)
			if mode == "dark" {
				raw = strings.Replace(raw, "2s linear infinite", "2s steps(3) infinite", 1)
			}
			wall := &model.ActiveThemeWallpaper{MimeType: "image/svg+xml", DataURL: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(raw))}
			return model.ActiveThemePayload{Found: true, Variant: model.ThemeVariant{Mode: mode, WallpaperOpacity: 1}, Wallpaper: wall}
		}
		tt := ui.NewTester(func() {
			windowTheme(NewPage(&service.StudioService{}, bus, "zh-CN", false, nil), func() model.AppConfig { return cfg }, load)
		}, 160, 90)
		defer tt.Close()
		settle := func() { tt.Frame(); synctest.Wait(); tt.Frame(); tt.Advance(150 * time.Millisecond) }
		settle()
		before := tt.Image()
		tt.Advance(900 * time.Millisecond)
		if bytes.Equal(before.Pix, tt.Image().Pix) {
			t.Fatal("主窗口未开始播放")
		}
		cfg.ThemeMode = "dark"
		bus.EmitConfigChanged(cfg)
		settle()
		before = tt.Image()
		start := tt.Stats().Frames
		tt.Advance(time.Second)
		if before.RGBAAt(18, 18).G < 230 || !bytes.Equal(before.Pix, tt.Image().Pix) || tt.Stats().Frames != start {
			t.Fatal("切至不支持的主题后，静态回退或旧动画清理失败")
		}
	})
}
