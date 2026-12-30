package themes

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

func makeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeUncompressedTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatalf("encode uncompressed png: %v", err)
	}
	return buf.Bytes()
}

func makeTestWebPVP8L(w, h int) []byte {
	buf := make([]byte, 32)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(buf)-8))
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8L")
	binary.LittleEndian.PutUint32(buf[16:20], 12)
	buf[20] = 0x2F
	bits := uint32(w-1) | (uint32(h-1) << 14)
	binary.LittleEndian.PutUint32(buf[21:25], bits)
	return buf
}

func makeTestWebPVP8X(w, h int) []byte {
	buf := make([]byte, 32)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(buf)-8))
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8X")
	binary.LittleEndian.PutUint32(buf[16:20], 10)
	mw, mh := w-1, h-1
	buf[24], buf[25], buf[26] = byte(mw), byte(mw>>8), byte(mw>>16)
	buf[27], buf[28], buf[29] = byte(mh), byte(mh>>8), byte(mh>>16)
	return buf
}

func writeMinimalThemePack(t *testing.T, dir, manifestJSON string, themes map[string]string, assets map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, content := range themes {
		if err := os.WriteFile(filepath.Join(dir, "themes", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range assets {
		if err := os.WriteFile(filepath.Join(dir, "assets", name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestValidateComposerPetFormatsAndRejectsInvalid(t *testing.T) {
	dir := t.TempDir()
	writeMinimalThemePack(t, dir, `{"name":"pet-demo","displayName":"Pet Demo","version":"1.0.0"}`, map[string]string{
		"light.json": `{"id":"light","mode":"light","label":"Pet Demo","seeds":{"primary":"#0ea5e9","background":"#ffffff","foreground":"#0f172a"}}`,
	}, map[string][]byte{
		"single-4x8.png":   makeTestPNG(t, 128, 64),
		"single-5x8.png":   makeTestPNG(t, 128, 80),
		"dual-8x8.png":     makeTestPNG(t, 128, 128),
		"dual-8x8-hd.png":  makeUncompressedTestPNG(t, 256, 256),
		"dual-10x8.png":    makeTestPNG(t, 128, 160),
		"single-vp8l.webp": makeTestWebPVP8L(128, 64),
		"dual-vp8x.webp":   makeTestWebPVP8X(256, 256),
		"bad-grid.png":     makeTestPNG(t, 130, 64),
		"bad-ratio.png":    makeTestPNG(t, 128, 96),
		"oversize.png":     bytes.Repeat([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, (MaxComposerPetSpriteBytes/8)+4),
	})

	// 1. 合法 4x8 PNG + 自动推断 + 自定义色板与双语台词 + stationaryPoses 去重规范化
	parsed, errs, warns := loadValidatedComposerPet(dir, &model.ThemeComposerPet{
		Version:         1,
		Name:            "Pixel Shiba",
		Sprite:          "assets/single-4x8.png",
		Rendering:       "pixelated",
		Facing:          "right",
		DisplaySize:     46,
		StationaryPoses: []string{"think", "walk", "reply", "WALK", "tool", "subagent"},
		Palette: map[string]model.ThemeComposerPetPalette{
			"light": {Water: "#c89d6c", Glint: "#d97706", Paper: "#fffbeb", Ink: "#92400e"},
		},
		Captions: map[string]map[string]string{
			"zh-CN": {"typing": "汪，想干点啥？", "idea": "汪！想到了，开干", "greet": "新会话汪！", "tap": "摸摸头"},
			"en":    {"typing": "Woof! What's next?", "idea": "Woof! On it!", "greet": "Fresh chat!", "tap": "Good pup!"},
		},
		TapCaptions: map[string][]string{
			"zh-CN": {"汪！别戳了", "在岗待命！"},
			"en":    {"Woof! Ready!", "Pet me again!"},
		},
	})
	if len(errs) != 0 || len(warns) != 0 || parsed == nil || parsed.light == nil || parsed.light.DualSheet || parsed.sharedURL == "" {
		t.Fatalf("expected valid 4x8 pet, got parsed=%+v errs=%v warns=%v", parsed, errs, warns)
	}
	if len(parsed.light.TapCaptions["zh-CN"]) != 2 || parsed.light.Captions["zh-CN"]["greet"] != "新会话汪！" {
		t.Fatalf("unexpected tap/greet captions: captions=%+v tap=%+v", parsed.light.Captions, parsed.light.TapCaptions)
	}
	if strings.Join(parsed.light.StationaryPoses, ",") != "think,walk,reply,tool,subagent" || strings.Join(parsed.dark.StationaryPoses, ",") != "think,walk,reply,tool,subagent" {
		t.Fatalf("unexpected stationary poses: light=%v dark=%v", parsed.light.StationaryPoses, parsed.dark.StationaryPoses)
	}
	if _, eBad, wBad := loadValidatedComposerPet(dir, &model.ThemeComposerPet{
		Version:         1,
		Sprite:          "assets/single-4x8.png",
		StationaryPoses: []string{"walk", "fly"},
	}); len(eBad) != 0 || len(wBad) != 1 || !strings.Contains(wBad[0], "stationaryPoses") {
		t.Fatalf("expected warning for unknown stationary pose, got errs=%v warns=%v", eBad, wBad)
	}

	// 2. 合法 5x8 / 8x8 / 10x8 PNG & VP8L / VP8X WebP
	for _, tc := range []struct {
		file string
		dual bool
		rows int
	}{
		{"assets/single-5x8.png", false, 5},
		{"assets/dual-8x8.png", true, 4},
		{"assets/dual-8x8-hd.png", true, 4},
		{"assets/dual-10x8.png", true, 5},
		{"assets/single-vp8l.webp", false, 4},
		{"assets/dual-vp8x.webp", true, 4},
	} {
		p, e, _ := loadValidatedComposerPet(dir, &model.ThemeComposerPet{Version: 1, Sprite: tc.file})
		if len(e) != 0 || p == nil || p.light == nil || p.light.DualSheet != tc.dual || p.light.RowsPerMode != tc.rows {
			t.Fatalf("%s: unexpected result p=%+v errs=%v wantDual=%v wantRows=%d", tc.file, p, e, tc.dual, tc.rows)
		}
	}

	// 3. 各类非法输入必须全部拦截
	cases := []struct {
		name string
		pet  *model.ThemeComposerPet
		want string
	}{
		{"missing sprite", &model.ThemeComposerPet{Version: 1}, "必须至少提供"},
		{"outside assets", &model.ThemeComposerPet{Version: 1, Sprite: "plugin.json"}, "assets/"},
		{"path traversal", &model.ThemeComposerPet{Version: 1, Sprite: "assets/../../etc/passwd"}, "越界"},
		{"non-divisible width", &model.ThemeComposerPet{Version: 1, Sprite: "assets/bad-grid.png"}, "整除"},
		{"bad aspect ratio", &model.ThemeComposerPet{Version: 1, Sprite: "assets/bad-ratio.png"}, "标准网格"},
		{"layout mismatch", &model.ThemeComposerPet{Version: 1, Sprite: "assets/dual-8x8.png", SheetLayout: "single-4x8"}, "single-4x8"},
		{"oversize sprite", &model.ThemeComposerPet{Version: 1, Sprite: "assets/oversize.png"}, "体积"},
		{"translucent palette", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			Palette: map[string]model.ThemeComposerPetPalette{"light": {Water: "#12345680"}},
		}, "不透明 Hex"},
		{"unsupported caption locale", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			Captions: map[string]map[string]string{"tlh": {"thinking": "qIb"}},
		}, "不支持语言"},
		{"caption too long", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			Captions: map[string]map[string]string{"zh-CN": {"thinking": strings.Repeat("想", MaxComposerPetCaptionRunes+1)}},
		}, "超过"},
		{"tapCaptions too many", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			TapCaptions: map[string][]string{"zh-CN": {"1", "2", "3", "4", "5", "6", "7", "8", "9"}},
		}, "超过 8 条"},
		{"tapCaptions line too long", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			TapCaptions: map[string][]string{"en": {strings.Repeat("a", MaxComposerPetCaptionRunes+1)}},
		}, "超过"},
		{"tapCaptions unsupported locale", &model.ThemeComposerPet{
			Version: 1, Sprite: "assets/single-4x8.png",
			TapCaptions: map[string][]string{"tlh": {"Qapla'"}},
		}, "不支持语言"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := ValidateComposerPet(dir, tc.pet)
			if len(e) == 0 || !strings.Contains(strings.Join(e, "; "), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, e)
			}
		})
	}
}

func TestCommunityDraftPreservesPetAndProtectsOriginal(t *testing.T) {
	root := t.TempDir()
	original := filepath.Join(root, "octo")
	sprite := makeTestPNG(t, 128, 64)
	writeMinimalThemePack(t, original, `{
		"name":"octo", "studioUid":"alice/octo",
		"composerPet":{"version":1,"spriteLight":"assets/day.png","spriteDark":"assets/night.png",
		"captions":{"zh-CN":{"sleep":"摸鱼中…"}}}
	}`, map[string]string{
		"light.json": `{"id":"day","mode":"light","label":"Octo","seeds":{"background":"#fff","foreground":"#111","primary":"#026"}}`,
	}, map[string][]byte{"day.png": sprite, "night.png": sprite})
	for _, source := range []string{model.ThemeSourceCommunity, model.ThemeSourceAntigravityPlugin} {
		t.Run(source, func(t *testing.T) {
			p, err := LoadEditableDirectory(original, source, "octo")
			if err != nil || !p.ReadOnly {
				t.Fatalf("社区原包应以只读方式打开: %v", err)
			}
			sourceDir := original
			if source == model.ThemeSourceCommunity {
				sourceDir = "" // 广场预览结束时解压目录已清理
			}
			req := model.SaveThemePackDraftRequest{
				PackID: p.PackID, Target: model.ThemeSourceAntigravityPlugin,
				SourceType: source, SourcePackID: p.PackID, Manifest: p.Manifest,
				Variants: p.Variants, InlineWallpapers: p.PetSpriteURLs,
			}
			if _, err := SaveDraftPack(root, sourceDir, req); err == nil {
				t.Fatal("不能覆盖社区原包")
			}
			req.PackID = "my-" + source
			res, err := SaveDraftPack(root, sourceDir, req)
			if err != nil {
				t.Fatal(err)
			}
			copyPack, err := LoadEditableDirectory(res.Directory, res.Source, res.PackID)
			if err != nil || copyPack.ReadOnly || copyPack.Manifest.UID != "local/"+res.PackID {
				t.Fatalf("副本应独立且可继续编辑: %+v, %v", copyPack.Manifest, err)
			}
			pet := ReadPackComposerPetRaw(res.Directory)
			if pet == nil || pet.Captions["zh-CN"]["sleep"] != "摸鱼中…" {
				t.Fatal("副本丢失宠物台词")
			}
			for _, file := range []string{pet.SpriteLight, pet.SpriteDark} {
				if data, err := os.ReadFile(filepath.Join(res.Directory, file)); err != nil || !bytes.Equal(data, sprite) {
					t.Fatalf("精灵图 %q 未保留: %v", file, err)
				}
			}
		})
	}
}

func TestResolveActiveHostComposerPetMixedAndLegacyCompat(t *testing.T) {
	root := t.TempDir()
	shibaDir := filepath.Join(root, "pixel-shiba-11111111")
	writeMinimalThemePack(t, shibaDir, `{
		"name": "pixel-shiba-11111111",
		"displayName": "Pixel Shiba",
		"version": "1.0.0",
		"composerPet": {
			"version": 1,
			"name": "Pixel Shiba",
			"sprite": "assets/shiba.png",
			"facing": "right",
			"effects": { "bubbles": false },
			"captions": { "zh-CN": { "sleep": "打个盹…", "idea": "汪！想到了，开干" } }
		}
	}`, map[string]string{
		"light.json": `{"id":"shiba-light","mode":"light","label":"Pixel Shiba Light","seeds":{"primary":"#d97706","background":"#fffbeb","foreground":"#451a03"}}`,
		"dark.json":  `{"id":"shiba-dark","mode":"dark","label":"Pixel Shiba Dark","seeds":{"primary":"#f59e0b","background":"#1c1917","foreground":"#fef3c7"}}`,
	}, map[string][]byte{"shiba.png": makeTestPNG(t, 128, 64)})

	studioLegacyDir := filepath.Join(root, "antigravity-studio-4a215d63")
	writeMinimalThemePack(t, studioLegacyDir, `{
		"name": "antigravity-studio-4a215d63",
		"studioUid": "yuzhiqiang1993/antigravity-studio",
		"version": "1.1.0"
	}`, map[string]string{
		"dark.json": `{"id":"studio-dark","mode":"dark","label":"Antigravity Studio","seeds":{"primary":"#38bdf8","background":"#0b192c","foreground":"#e2f2ff"}}`,
	}, nil)

	// 1. 同一宠物主题双模式激活 -> SharedSprite 去重，不重复写两份 base64
	both, watched := ResolveActiveHostComposerPet(root, HostActiveThemeState{
		ActiveLightPreset: "Pixel Shiba Light",
		ActiveDarkPreset:  "Pixel Shiba Dark",
	})
	if both == nil || both.Mode != "both" || both.Hash == "" || !strings.HasPrefix(both.SharedSprite, "data:image/png;base64,") {
		t.Fatalf("expected shared sprite pet, got %+v", both)
	}
	if both.Light == nil || both.Dark == nil || both.Light.SpriteDataURL != "" || both.Dark.SpriteDataURL != "" {
		t.Fatalf("slots should share top-level sprite without duplicating base64: light=%+v dark=%+v", both.Light, both.Dark)
	}
	if both.Light.Captions["zh-CN"]["sleep"] != "打个盹…" || both.Dark.Captions["zh-CN"]["sleep"] != "打个盹…" {
		t.Fatal("浅色和深色都应保留主题的休息文案")
	}
	if both.Light.Facing != "right" || both.Light.Bubbles || !both.Light.Ripple || len(watched) < 3 {
		t.Fatalf("unexpected slot options or watched list: slot=%+v watched=%v", both.Light, watched)
	}

	// 2. 浅色用社区柴犬 + 深色用旧版 Studio 1.1.0 -> 混搭解析且旧版兜底 Builtin=true
	mixed, _ := ResolveActiveHostComposerPet(root, HostActiveThemeState{
		ActiveLightPreset: "Pixel Shiba Light",
		ActiveDarkPreset:  "Antigravity Studio",
	})
	if mixed == nil || mixed.Mode != "both" || mixed.SharedSprite != "" {
		t.Fatalf("expected distinct mixed slots without shared sprite, got %+v", mixed)
	}
	if mixed.Light == nil || mixed.Light.Builtin || !strings.HasPrefix(mixed.Light.SpriteDataURL, "data:image/png;base64,") {
		t.Fatalf("expected custom shiba in light slot, got %+v", mixed.Light)
	}
	if mixed.Dark == nil || !mixed.Dark.Builtin || !mixed.Dark.DualSheet {
		t.Fatalf("expected legacy builtin octopus in dark slot, got %+v", mixed.Dark)
	}
}

func TestComposerPetStagesValidationAndSharedDedup(t *testing.T) {
	root := t.TempDir()
	devDir := filepath.Join(root, "dev-evolution-11111111")
	s0 := makeTestPNG(t, 128, 80)
	s1 := makeTestPNG(t, 128, 80)
	s2 := makeTestPNG(t, 128, 80)
	writeMinimalThemePack(t, devDir, `{
		"name": "dev-evolution-11111111",
		"displayName": "Dev Evolution",
		"version": "1.0.0",
		"composerPet": {
			"version": 1,
			"name": "Dev Evolution",
			"sprite": "assets/junior.png",
			"sheetLayout": "single-5x8",
			"rendering": "auto",
			"displaySize": 54,
			"narrowSize": 42,
			"stationaryPoses": ["think", "walk", "reply", "tool", "subagent"],
			"captions": { "zh-CN": { "typing": "交给我！" } },
			"stages": [
				{
					"id": "mid",
					"minTurns": 6,
					"minContextPct": 30,
					"sprite": "assets/mid.png",
					"stationaryPoses": ["think", "reply"],
					"captions": { "zh-CN": { "stageUp": "升级中级主力！", "typing": "又改需求？" } }
				},
				{
					"id": "senior",
					"minTurns": 16,
					"minContextPct": 60,
					"sprite": "assets/senior.png",
					"stationaryPoses": [],
					"captions": { "zh-CN": { "stageUp": "架构师觉醒！", "typing": "说重点" } }
				}
			]
		}
	}`, map[string]string{
		"light.json": `{"id":"dev-light","mode":"light","label":"Dev Evo Light","seeds":{"primary":"#0f766e","background":"#f5f2eb","foreground":"#1f2937"}}`,
		"dark.json":  `{"id":"dev-dark","mode":"dark","label":"Dev Evo Dark","seeds":{"primary":"#5eead4","background":"#1a1e26","foreground":"#e5e7eb"}}`,
	}, map[string][]byte{"junior.png": s0, "mid.png": s1, "senior.png": s2})

	// 1. 双模式激活 -> 主图和两个 stage 图全部进入 SharedSprite / SharedStageSprites 去重，不重复写两份 base64
	active, watched := ResolveActiveHostComposerPet(root, HostActiveThemeState{
		ActiveLightPreset: "Dev Evo Light",
		ActiveDarkPreset:  "Dev Evo Dark",
	})
	if active == nil || active.Mode != "both" || active.SharedSprite == "" || len(active.SharedStageSprites) != 2 {
		t.Fatalf("expected deduplicated stage sprites, got %+v", active)
	}
	if len(active.Light.Stages) != 2 || len(active.Dark.Stages) != 2 {
		t.Fatalf("expected 2 stages on both slots, got light=%d dark=%d", len(active.Light.Stages), len(active.Dark.Stages))
	}
	if active.Light.Stages[0].SpriteDataURL != "" || active.Dark.Stages[1].SpriteDataURL != "" {
		t.Fatalf("shared stage sprites should omit duplicated inline URLs: light=%+v dark=%+v", active.Light.Stages, active.Dark.Stages)
	}
	if active.Light.Stages[0].RowsPerMode != 5 || active.Light.Stages[0].DisplaySize != 54 || active.Light.Stages[1].Captions["zh-CN"]["stageUp"] != "架构师觉醒！" {
		t.Fatalf("stage inheritance / captions mismatch: %+v", active.Light.Stages)
	}
	if active.Light.Stages[0].StationaryPoses == nil || strings.Join(*active.Light.Stages[0].StationaryPoses, ",") != "think,reply" {
		t.Fatalf("expected mid stage stationary override [think reply], got %+v", active.Light.Stages[0].StationaryPoses)
	}
	if active.Light.Stages[1].StationaryPoses == nil || len(*active.Light.Stages[1].StationaryPoses) != 0 {
		t.Fatalf("expected senior stage explicit empty stationary override [], got %+v", active.Light.Stages[1].StationaryPoses)
	}
	if rawStageJSON, err := json.Marshal(active.Light.Stages[1]); err != nil || !strings.Contains(string(rawStageJSON), `"stationary_poses":[]`) {
		t.Fatalf("expected explicit empty stationary_poses array in JSON, got err=%v json=%s", err, string(rawStageJSON))
	}
	if len(watched) < 4 {
		t.Fatalf("watched files should include stage sprites, got %v", watched)
	}

	// 2. 单模式激活 -> stage 精灵图自动内联回 slot.Stages[i].SpriteDataURL，且 SharedStageSprites 为空
	single, _ := ResolveActiveHostComposerPet(root, HostActiveThemeState{ActiveLightPreset: "Dev Evo Light"})
	if single == nil || single.Mode != "light" || len(single.SharedStageSprites) != 0 {
		t.Fatalf("single mode should inline stage sprites without shared map, got %+v", single)
	}
	if !strings.HasPrefix(single.Light.Stages[0].SpriteDataURL, "data:image/png;base64,") {
		t.Fatalf("expected inlined stage sprite on single mode, got %+v", single.Light.Stages[0])
	}

	// 2b. 宿主固定为 dark/light 模式时，ResolveActiveHostComposerPet 严格按当前生效模式返回激活槽位，不泄漏未生效槽位
	fixedDark, _ := ResolveActiveHostComposerPet(root, HostActiveThemeState{
		ThemeMode:         "dark",
		ActiveLightPreset: "Dev Evo Light",
		ActiveDarkPreset:  "Dev Evo Dark",
	})
	if fixedDark == nil || fixedDark.Mode != "dark" || fixedDark.Light != nil || fixedDark.Dark == nil || len(fixedDark.Dark.Stages) != 2 {
		t.Fatalf("fixed ThemeMode=dark should resolve only active dark slot, got %+v", fixedDark)
	}
	inactiveOnly, _ := ResolveActiveHostComposerPet(root, HostActiveThemeState{
		ThemeMode:         "dark",
		ActiveLightPreset: "Dev Evo Light",
		ActiveDarkPreset:  "Other",
	})
	if inactiveOnly != nil {
		t.Fatalf("fixed ThemeMode=dark with non-pet dark preset must not leak light slot, got %+v", inactiveOnly)
	}

	// 3. 广场只读预览加载应保留所有阶段精灵图，便于另存副本时零丢失
	editable, err := LoadEditableDirectory(devDir, model.ThemeSourceCommunity, "dev-evolution-11111111")
	if err != nil || len(editable.PetSpriteURLs) != 3 {
		t.Fatalf("expected 3 pet sprites in editable pack, got err=%v count=%d", err, len(editable.PetSpriteURLs))
	}

	// 4. 非法 stages 配置拦截
	invalidCases := []struct {
		name   string
		stages []model.ThemeComposerPetStage
		want   string
	}{
		{"bad id", []model.ThemeComposerPetStage{{ID: "Bad ID!", MinTurns: 5, Sprite: "assets/mid.png"}}, ".id"},
		{"dup id", []model.ThemeComposerPetStage{
			{ID: "mid", MinTurns: 5, Sprite: "assets/mid.png"},
			{ID: "mid", MinTurns: 10, Sprite: "assets/senior.png"},
		}, "重复"},
		{"no threshold", []model.ThemeComposerPetStage{{ID: "mid", Sprite: "assets/mid.png"}}, "minTurns"},
		{"missing sprite", []model.ThemeComposerPetStage{{ID: "mid", MinTurns: 5}}, "至少提供"},
		{"too many stages", []model.ThemeComposerPetStage{
			{ID: "s1", MinTurns: 2, Sprite: "assets/mid.png"},
			{ID: "s2", MinTurns: 4, Sprite: "assets/mid.png"},
			{ID: "s3", MinTurns: 6, Sprite: "assets/mid.png"},
			{ID: "s4", MinTurns: 8, Sprite: "assets/mid.png"},
			{ID: "s5", MinTurns: 10, Sprite: "assets/mid.png"},
		}, "最多支持"},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			errs, _ := ValidateComposerPet(devDir, &model.ThemeComposerPet{
				Version: 1, Sprite: "assets/junior.png", Stages: tc.stages,
			})
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, "; "), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, errs)
			}
		})
	}

	// 5. paceMode、normalSpeed、waitingPose 与 poseDebounceMs 声明式校验与非法值告警回退
	parsedSteady, errs, warns := loadValidatedComposerPet(devDir, &model.ThemeComposerPet{
		Version: 1, Sprite: "assets/junior.png", PaceMode: "steady", NormalSpeed: 0.65, WaitingPose: "idle", PoseDebounceMs: 650,
	})
	if len(errs) != 0 || len(warns) != 0 || parsedSteady == nil || parsedSteady.light == nil ||
		parsedSteady.light.PaceMode != "steady" || parsedSteady.light.NormalSpeed != 0.65 ||
		parsedSteady.light.WaitingPose != "idle" || parsedSteady.light.PoseDebounceMs != 650 {
		t.Fatalf("expected steady paceMode, normalSpeed 0.65, idle waitingPose and 650ms debounce without warnings, got errs=%v warns=%v slot=%+v", errs, warns, parsedSteady)
	}
	parsedBadPace, errs, warns := loadValidatedComposerPet(devDir, &model.ThemeComposerPet{
		Version: 1, Sprite: "assets/junior.png", PaceMode: "hyperdrive", NormalSpeed: 3.0, WaitingPose: "dance",
	})
	if len(errs) != 0 || len(warns) < 3 || parsedBadPace == nil || parsedBadPace.light.PaceMode != "" ||
		parsedBadPace.light.NormalSpeed != 1.5 || parsedBadPace.light.WaitingPose != "" {
		t.Fatalf("expected invalid paceMode/normalSpeed/waitingPose to warn and fallback/clamp, got errs=%v warns=%v slot=%+v", errs, warns, parsedBadPace)
	}
}
