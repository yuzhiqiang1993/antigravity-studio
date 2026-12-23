package themes

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// ResolveActiveHostComposerPet 扫描已安装插件目录，解析当前 Antigravity App 激活明暗主题对应的宠物配置，
// 同时向后兼容尚未写入 composerPet 字段的旧版 Antigravity Studio 1.1.0 主题。
func ResolveActiveHostComposerPet(pluginsRoot string, state HostActiveThemeState) (*model.ActiveComposerPet, []string) {
	if state.ActiveLightPreset == "" && state.ActiveDarkPreset == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	var (
		lightSlot, darkSlot             *model.ActiveComposerPetSlot
		lightShared, darkShared         string
		lightStageShared, darkStageShrd map[string]string
		watched                         []string
	)
	for _, name := range names {
		dir := filepath.Join(pluginsRoot, name)
		watched = append(watched, filepath.Join(dir, "plugin.json"))
		pack, loadErr := loadPackDirectoryWithOptions(dir, model.ThemeSourceAntigravityPlugin, name, false)
		if loadErr != nil || len(pack.variants) == 0 {
			continue
		}
		activeMode := PackActiveHostMode(pack.summary, state)
		if activeMode == "" {
			continue
		}
		wantLight := (activeMode == "light" || activeMode == "both") && lightSlot == nil
		wantDark := (activeMode == "dark" || activeMode == "both") && darkSlot == nil
		if !wantLight && !wantDark {
			continue
		}
		pet, files := resolvePackPetForSlots(dir, pack.summary)
		if pet == nil {
			continue
		}
		used := false
		if wantLight && pet.light != nil {
			lightSlot = pet.light
			lightShared = pet.sharedURL
			lightStageShared = pet.sharedStageURLs
			used = true
		}
		if wantDark && pet.dark != nil {
			darkSlot = pet.dark
			darkShared = pet.sharedURL
			darkStageShrd = pet.sharedStageURLs
			used = true
		}
		if used {
			watched = append(watched, files...)
		}
		if lightSlot != nil && darkSlot != nil {
			break
		}
	}
	return buildActiveComposerPet(lightSlot, darkSlot, lightShared, darkShared, lightStageShared, darkStageShrd), watched
}

func isLegacyStudioOctopusPack(summary model.ThemePackSummary) bool {
	if summary.UID != studioThemeUID {
		return false
	}
	version, valid := parseThemeSemver(summary.Version)
	return valid && (version[0] > 1 || (version[0] == 1 && version[1] >= 1))
}

func resolvePackPetForSlots(packDir string, summary model.ThemePackSummary) (*validatedComposerPet, []string) {
	if raw := ReadPackComposerPetRaw(packDir); raw != nil {
		parsed, errs, _ := loadValidatedComposerPet(packDir, raw)
		if len(errs) == 0 && parsed != nil {
			return parsed, parsed.spritePaths
		}
		return nil, nil
	}
	// 向后兼容旧版 Studio 1.1.0（未含 composerPet 字段时回退使用 HUD 内置章鱼精灵）
	if isLegacyStudioOctopusPack(summary) {
		slot := defaultBuiltinOctopusSlot()
		return &validatedComposerPet{light: slot, dark: clonePetSlot(slot)}, nil
	}
	return nil, nil
}

// InspectActiveHostThemeForPet 检查当前宿主激活的插件主题是否命中，并返回本地化主题名及宠物名。
// 若命中多个明暗槽位，优先返回包含有效宠物的主题；无宠物时返回命中的任意激活主题。
func InspectActiveHostThemeForPet(pluginsRoot string, state HostActiveThemeState, studioLocale string) (matchedTheme bool, themeName, petName string) {
	if state.ActiveLightPreset == "" && state.ActiveDarkPreset == "" {
		return false, "", ""
	}
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return false, "", ""
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	var fallbackTheme string
	for _, name := range names {
		dir := filepath.Join(pluginsRoot, name)
		pack, loadErr := loadPackDirectoryWithOptions(dir, model.ThemeSourceAntigravityPlugin, name, false)
		if loadErr != nil || len(pack.variants) == 0 {
			continue
		}
		if PackActiveHostMode(pack.summary, state) == "" {
			continue
		}
		matchedTheme = true
		LocalizePackSummary(&pack.summary, studioLocale)
		displayName := strings.TrimSpace(pack.summary.DisplayName)
		if fallbackTheme == "" && displayName != "" {
			fallbackTheme = displayName
		}
		rawPet := ReadPackComposerPetRaw(dir)
		if rawPet != nil {
			if parsed, errs, _ := loadValidatedComposerPet(dir, rawPet); len(errs) == 0 && parsed != nil {
				return true, displayName, strings.TrimSpace(rawPet.Name)
			}
			continue
		}
		if isLegacyStudioOctopusPack(pack.summary) {
			return true, displayName, ""
		}
	}
	return matchedTheme, fallbackTheme, ""
}

func defaultBuiltinOctopusSlot() *model.ActiveComposerPetSlot {
	return &model.ActiveComposerPetSlot{
		Builtin:       true,
		DualSheet:     true,
		RowsPerMode:   4,
		Rendering:     "pixelated",
		DisplaySize:   44,
		NarrowSize:    36,
		Facing:        "left",
		GroundOffsetY: 9,
		Ripple:        true,
		Bubbles:       true,
		SubagentSquad: true,
	}
}

func clonePetSlot(in *model.ActiveComposerPetSlot) *model.ActiveComposerPetSlot {
	if in == nil {
		return nil
	}
	cp := *in
	if len(in.StationaryPoses) > 0 {
		cp.StationaryPoses = append([]string(nil), in.StationaryPoses...)
	}
	return &cp
}

func buildActiveComposerPet(
	light, dark *model.ActiveComposerPetSlot,
	lightShared, darkShared string,
	lightStageShared, darkStageShared map[string]string,
) *model.ActiveComposerPet {
	if light == nil && dark == nil {
		return nil
	}
	out := &model.ActiveComposerPet{Light: light, Dark: dark}
	switch {
	case light != nil && dark != nil:
		out.Mode = "both"
	case light != nil:
		out.Mode = "light"
	default:
		out.Mode = "dark"
	}
	if light != nil && dark != nil && lightShared != "" && lightShared == darkShared {
		out.SharedSprite = lightShared
	} else {
		if light != nil && light.SpriteDataURL == "" && lightShared != "" {
			light.SpriteDataURL = lightShared
		}
		if dark != nil && dark.SpriteDataURL == "" && darkShared != "" {
			dark.SpriteDataURL = darkShared
		}
	}
	// 对齐 SharedSprite 语义：双模式共用同一 stage 精灵图时去重至 SharedStageSprites，否则内联回各自 stage。
	sharedStages := make(map[string]string)
	if light != nil {
		for i := range light.Stages {
			st := &light.Stages[i]
			if st.SpriteDataURL != "" {
				continue
			}
			lURL := lightStageShared[st.ID]
			if lURL == "" {
				continue
			}
			if dark != nil && darkStageShared[st.ID] == lURL {
				sharedStages[st.ID] = lURL
			} else {
				st.SpriteDataURL = lURL
			}
		}
	}
	if dark != nil {
		for i := range dark.Stages {
			st := &dark.Stages[i]
			if st.SpriteDataURL != "" {
				continue
			}
			dURL := darkStageShared[st.ID]
			if dURL == "" {
				continue
			}
			if sharedStages[st.ID] != dURL {
				st.SpriteDataURL = dURL
			}
		}
	}
	if len(sharedStages) > 0 {
		out.SharedStageSprites = sharedStages
	}
	raw, err := json.Marshal(out)
	if err == nil {
		sum := sha256.Sum256(raw)
		out.Hash = hex.EncodeToString(sum[:6])
	}
	return out
}

var allowedComposerPetStationaryPoses = map[string]bool{
	"think":    true,
	"walk":     true,
	"reply":    true,
	"tool":     true,
	"subagent": true,
}

func normalizePetStationaryPoses(raw []string) ([]string, []string) {
	return normalizePetStationaryPosesWithPrefix("composerPet.stationaryPoses", raw)
}

func normalizePetStationaryPosesWithPrefix(prefix string, raw []string) ([]string, []string) {
	if len(raw) == 0 {
		return nil, nil
	}
	var poses, warns []string
	seen := make(map[string]bool, len(raw))
	for _, p := range raw {
		norm := strings.ToLower(strings.TrimSpace(p))
		if !allowedComposerPetStationaryPoses[norm] {
			warns = append(warns, fmt.Sprintf("%s 中 %q 无效（仅支持 think/walk/reply/tool/subagent），已忽略", prefix, p))
			continue
		}
		if !seen[norm] {
			seen[norm] = true
			poses = append(poses, norm)
		}
	}
	return poses, warns
}

func normalizePetPaceMode(raw string) (string, string) {
	pm := strings.ToLower(strings.TrimSpace(raw))
	switch pm {
	case "", "adaptive":
		return "", ""
	case "steady":
		return "steady", ""
	default:
		return "", fmt.Sprintf("composerPet.paceMode %q 无效（仅支持 adaptive / steady），已回退 adaptive", raw)
	}
}

func normalizePetWaitingPose(raw string) (string, string) {
	wp := strings.ToLower(strings.TrimSpace(raw))
	switch wp {
	case "", "walk":
		return "", ""
	case "idle":
		return "idle", ""
	default:
		return "", fmt.Sprintf("composerPet.waitingPose %q 无效（仅支持 walk / idle），已回退 walk", raw)
	}
}

func normalizePetNormalSpeed(raw float64) (float64, string) {
	if raw == 0 {
		return 0, ""
	}
	if math.IsNaN(raw) || math.IsInf(raw, 0) {
		return 0, "composerPet.normalSpeed 非法数值，已回退默认档位"
	}
	clamped := raw
	warn := ""
	if clamped < 0.25 {
		clamped = 0.25
		warn = fmt.Sprintf("composerPet.normalSpeed %.2f 低于下限 0.25，已截断为 0.25", raw)
	} else if clamped > 1.5 {
		clamped = 1.5
		warn = fmt.Sprintf("composerPet.normalSpeed %.2f 超过上限 1.50，已截断为 1.50", raw)
	}
	return math.Round(clamped*100) / 100, warn
}

func normalizePetOptions(raw *model.ThemeComposerPet) (normalizedPetOptions, []string) {
	var warns []string
	opts := normalizedPetOptions{
		rendering:     "pixelated",
		facing:        "left",
		displaySize:   clampIntOrDefault(raw.DisplaySize, 28, 64, 44),
		narrowSize:    clampIntOrDefault(raw.NarrowSize, 24, 52, 36),
		groundOffset:  9,
		ripple:        true,
		bubbles:       true,
		subagentSquad: true,
	}
	if r := strings.ToLower(strings.TrimSpace(raw.Rendering)); r != "" {
		if r == "pixelated" || r == "auto" {
			opts.rendering = r
		} else {
			warns = append(warns, fmt.Sprintf("composerPet.rendering %q 无效，已回退 pixelated", raw.Rendering))
		}
	}
	if f := strings.ToLower(strings.TrimSpace(raw.Facing)); f != "" {
		if f == "left" || f == "right" {
			opts.facing = f
		} else {
			warns = append(warns, fmt.Sprintf("composerPet.facing %q 无效，已回退 left", raw.Facing))
		}
	}
	if raw.GroundOffsetY != nil {
		opts.groundOffset = clampInt(*raw.GroundOffsetY, -10, 20)
	}
	if raw.Effects != nil {
		if raw.Effects.Ripple != nil {
			opts.ripple = *raw.Effects.Ripple
		}
		if raw.Effects.Bubbles != nil {
			opts.bubbles = *raw.Effects.Bubbles
		}
		if raw.Effects.SubagentSquad != nil {
			opts.subagentSquad = *raw.Effects.SubagentSquad
		}
	}
	if poses, poseWarns := normalizePetStationaryPoses(raw.StationaryPoses); len(poses) > 0 || len(poseWarns) > 0 {
		opts.stationaryPoses = poses
		warns = append(warns, poseWarns...)
	}
	if pm, paceWarn := normalizePetPaceMode(raw.PaceMode); paceWarn != "" || pm != "" {
		opts.paceMode = pm
		if paceWarn != "" {
			warns = append(warns, paceWarn)
		}
	}
	if ns, speedWarn := normalizePetNormalSpeed(raw.NormalSpeed); speedWarn != "" || ns > 0 {
		opts.normalSpeed = ns
		if speedWarn != "" {
			warns = append(warns, speedWarn)
		}
	}
	if wp, waitWarn := normalizePetWaitingPose(raw.WaitingPose); waitWarn != "" || wp != "" {
		opts.waitingPose = wp
		if waitWarn != "" {
			warns = append(warns, waitWarn)
		}
	}
	if raw.PoseDebounceMs != 0 {
		opts.poseDebounceMs = clampInt(raw.PoseDebounceMs, 0, 2000)
	}
	return opts, warns
}
