package themes

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type resolvedPetStageOptions struct {
	rendering       string
	facing          string
	displaySize     int
	narrowSize      int
	groundOffset    int
	stationaryPoses *[]string
}

func loadPetStages(
	packDir string,
	rawStages []model.ThemeComposerPetStage,
	baseOpts normalizedPetOptions,
	spriteURLs map[string]string,
) (lightOut, darkOut []model.ActiveComposerPetStage, shared map[string]string, paths, errs, warns []string) {
	if len(rawStages) == 0 {
		return nil, nil, nil, nil, nil, nil
	}
	if len(rawStages) > MaxComposerPetStages {
		errs = append(errs, fmt.Sprintf("composerPet.stages 最多支持 %d 个进阶阶段（收到 %d 个）", MaxComposerPetStages, len(rawStages)))
		return nil, nil, nil, nil, errs, nil
	}
	seenIDs := make(map[string]bool, len(rawStages))
	shared = make(map[string]string)
	for i, st := range rawStages {
		prefix := fmt.Sprintf("composerPet.stages[%d]", i)
		id := strings.TrimSpace(st.ID)
		if !isValidPetStageID(id) {
			errs = append(errs, fmt.Sprintf("%s.id 须为 1..%d 位小写字母/数字/连字符/下划线（收到 %q）", prefix, MaxComposerPetStageIDRunes, st.ID))
			continue
		}
		if seenIDs[id] {
			errs = append(errs, fmt.Sprintf("%s.id %q 重复", prefix, id))
			continue
		}
		seenIDs[id] = true
		stLight, stDark, sharedURL, stPaths, stErrs, stWarns := loadSinglePetStage(packDir, prefix, id, st, baseOpts, spriteURLs)
		paths = append(paths, stPaths...)
		errs = append(errs, stErrs...)
		warns = append(warns, stWarns...)
		if sharedURL != "" {
			shared[id] = sharedURL
		}
		if stLight != nil {
			lightOut = append(lightOut, *stLight)
		}
		if stDark != nil {
			darkOut = append(darkOut, *stDark)
		}
	}
	if len(shared) == 0 {
		shared = nil
	}
	return lightOut, darkOut, shared, paths, errs, warns
}

func loadSinglePetStage(
	packDir, prefix, id string,
	st model.ThemeComposerPetStage,
	baseOpts normalizedPetOptions,
	spriteURLs map[string]string,
) (lightOut, darkOut *model.ActiveComposerPetStage, sharedURL string, paths, errs, warns []string) {
	if st.MinTurns < 0 || st.MinTurns > MaxComposerPetStageTurns {
		errs = append(errs, fmt.Sprintf("%s.minTurns 须在 0..%d 范围内（收到 %d）", prefix, MaxComposerPetStageTurns, st.MinTurns))
	}
	if st.MinContextPct < 0 || st.MinContextPct > 100 {
		errs = append(errs, fmt.Sprintf("%s.minContextPct 须在 0..100 范围内（收到 %d）", prefix, st.MinContextPct))
	}
	if st.MinTurns <= 0 && st.MinContextPct <= 0 {
		errs = append(errs, fmt.Sprintf("%s 必须至少设置正整数 minTurns 或 minContextPct 之一", prefix))
	}
	stCommon, stLight, stDark, stPaths, sErrs := loadPetSpriteGroup(packDir, prefix, st.SheetLayout, st.Sprite, st.SpriteLight, st.SpriteDark)
	paths = append(paths, stPaths...)
	errs = append(errs, sErrs...)
	if stCommon == nil && stLight == nil && stDark == nil && len(sErrs) == 0 {
		errs = append(errs, fmt.Sprintf("%s 必须至少提供 sprite、spriteLight 或 spriteDark 之一", prefix))
	}
	for _, sp := range []*validatedPetSprite{stCommon, stLight, stDark} {
		if sp != nil {
			spriteURLs[sp.relPath] = sp.dataURL
		}
	}
	captions, cErrs, cWarns := sanitizePetCaptions(st.Captions, prefix+".captions")
	tapCaptions, tErrs := sanitizePetTapCaptions(st.TapCaptions, prefix+".tapCaptions")
	errs = append(errs, cErrs...)
	errs = append(errs, tErrs...)
	warns = append(warns, cWarns...)

	opts, oWarns := resolvePetStageOptions(prefix, st, baseOpts)
	warns = append(warns, oWarns...)

	makeStage := func(sp *validatedPetSprite, useShared bool) *model.ActiveComposerPetStage {
		url := sp.dataURL
		if useShared {
			url = ""
		}
		var stStationary *[]string
		if opts.stationaryPoses != nil {
			cp := make([]string, len(*opts.stationaryPoses))
			copy(cp, *opts.stationaryPoses)
			stStationary = &cp
		}
		return &model.ActiveComposerPetStage{
			ID:              id,
			MinTurns:        st.MinTurns,
			MinContextPct:   st.MinContextPct,
			SpriteDataURL:   url,
			DualSheet:       sp.dual,
			RowsPerMode:     sp.rowsPerMode,
			Rendering:       opts.rendering,
			DisplaySize:     opts.displaySize,
			NarrowSize:      opts.narrowSize,
			Facing:          opts.facing,
			GroundOffsetY:   opts.groundOffset,
			StationaryPoses: stStationary,
			Captions:        captions,
			TapCaptions:     tapCaptions,
		}
	}
	if stCommon != nil && stLight == nil && stDark == nil {
		return makeStage(stCommon, true), makeStage(stCommon, true), stCommon.dataURL, paths, errs, warns
	}
	if stLight != nil {
		lightOut = makeStage(stLight, false)
	} else if stCommon != nil {
		lightOut = makeStage(stCommon, false)
	}
	if stDark != nil {
		darkOut = makeStage(stDark, false)
	} else if stCommon != nil {
		darkOut = makeStage(stCommon, false)
	}
	return lightOut, darkOut, "", paths, errs, warns
}

func resolvePetStageOptions(prefix string, st model.ThemeComposerPetStage, baseOpts normalizedPetOptions) (resolvedPetStageOptions, []string) {
	var warns []string
	opts := resolvedPetStageOptions{
		rendering:    baseOpts.rendering,
		facing:       baseOpts.facing,
		displaySize:  baseOpts.displaySize,
		narrowSize:   baseOpts.narrowSize,
		groundOffset: baseOpts.groundOffset,
	}
	if r := strings.ToLower(strings.TrimSpace(st.Rendering)); r != "" {
		if r == "pixelated" || r == "auto" {
			opts.rendering = r
		} else {
			warns = append(warns, fmt.Sprintf("%s.rendering %q 无效，已继承基础设置", prefix, st.Rendering))
		}
	}
	if f := strings.ToLower(strings.TrimSpace(st.Facing)); f != "" {
		if f == "left" || f == "right" {
			opts.facing = f
		} else {
			warns = append(warns, fmt.Sprintf("%s.facing %q 无效，已继承基础设置", prefix, st.Facing))
		}
	}
	if st.DisplaySize != 0 {
		opts.displaySize = clampInt(st.DisplaySize, 28, 64)
	}
	if st.NarrowSize != 0 {
		opts.narrowSize = clampInt(st.NarrowSize, 24, 52)
	}
	if st.GroundOffsetY != nil {
		opts.groundOffset = clampInt(*st.GroundOffsetY, -10, 20)
	}
	if st.StationaryPoses != nil {
		poses, poseWarns := normalizePetStationaryPosesWithPrefix(prefix+".stationaryPoses", *st.StationaryPoses)
		warns = append(warns, poseWarns...)
		if poses == nil {
			poses = []string{}
		}
		opts.stationaryPoses = &poses
	}
	return opts, warns
}

func isValidPetStageID(id string) bool {
	if id == "" || len(id) > MaxComposerPetStageIDRunes {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func sanitizePetTapCaptions(raw map[string][]string, prefix string) (map[string][]string, []string) {
	if len(raw) == 0 {
		return nil, nil
	}
	var errs []string
	out := make(map[string][]string)
	for localeKey, list := range raw {
		norm := NormalizeLocaleTag(localeKey)
		if norm == "" {
			errs = append(errs, fmt.Sprintf("%s 不支持语言 %q（支持 %s）", prefix, localeKey, strings.Join(supportedLocaleOrder, ", ")))
			continue
		}
		if len(list) > MaxComposerPetTapCaptions {
			errs = append(errs, fmt.Sprintf("%s.%s 超过 %d 条上限", prefix, localeKey, MaxComposerPetTapCaptions))
			continue
		}
		var cleanList []string
		for i, v := range list {
			clean := stripControlChars(strings.TrimSpace(v))
			if clean == "" {
				continue
			}
			if utf8.RuneCountInString(clean) > MaxComposerPetCaptionRunes {
				errs = append(errs, fmt.Sprintf("%s.%s[%d] 超过 %d 字符上限", prefix, localeKey, i, MaxComposerPetCaptionRunes))
				continue
			}
			cleanList = append(cleanList, clean)
		}
		if len(cleanList) > 0 {
			out[norm] = append(out[norm], cleanList...)
			if len(out[norm]) > MaxComposerPetTapCaptions {
				out[norm] = out[norm][:MaxComposerPetTapCaptions]
			}
		}
	}
	if len(out) == 0 {
		return nil, errs
	}
	return out, errs
}
