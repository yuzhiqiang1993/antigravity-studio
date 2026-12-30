package model

// ThemeComposerPetPalette 定义输入框伙伴在单一明暗模式下的可选配色。
type ThemeComposerPetPalette struct {
	Water string `json:"water,omitempty"`
	Glint string `json:"glint,omitempty"`
	Paper string `json:"paper,omitempty"`
	Ink   string `json:"ink,omitempty"`
}

// ThemeComposerPetEffects 控制脚下波纹、游动气泡与子代理迷你跟班特效开关。
type ThemeComposerPetEffects struct {
	Ripple        *bool `json:"ripple,omitempty"`
	Bubbles       *bool `json:"bubbles,omitempty"`
	SubagentSquad *bool `json:"subagentSquad,omitempty"`
}

// ThemeComposerPetStage 定义宠物随会话轮次或上下文深度升级的可选形态覆写。
type ThemeComposerPetStage struct {
	ID              string                       `json:"id"`
	MinTurns        int                          `json:"minTurns,omitempty"`
	MinContextPct   int                          `json:"minContextPct,omitempty"`
	Sprite          string                       `json:"sprite,omitempty"`
	SpriteLight     string                       `json:"spriteLight,omitempty"`
	SpriteDark      string                       `json:"spriteDark,omitempty"`
	SheetLayout     string                       `json:"sheetLayout,omitempty"`
	Rendering       string                       `json:"rendering,omitempty"`
	DisplaySize     int                          `json:"displaySize,omitempty"`
	NarrowSize      int                          `json:"narrowSize,omitempty"`
	Facing          string                       `json:"facing,omitempty"`
	GroundOffsetY   *int                         `json:"groundOffsetY,omitempty"`
	StationaryPoses *[]string                    `json:"stationaryPoses,omitempty"`
	Captions        map[string]map[string]string `json:"captions,omitempty"`
	TapCaptions     map[string][]string          `json:"tapCaptions,omitempty"`
}

// ThemeComposerPet 对应 plugin.json 中的声明式 composerPet 协议字段（零 JS）。
type ThemeComposerPet struct {
	Version         int                                `json:"version,omitempty"`
	Name            string                             `json:"name,omitempty"`
	Sprite          string                             `json:"sprite,omitempty"`
	SpriteLight     string                             `json:"spriteLight,omitempty"`
	SpriteDark      string                             `json:"spriteDark,omitempty"`
	SheetLayout     string                             `json:"sheetLayout,omitempty"`
	Rendering       string                             `json:"rendering,omitempty"`
	DisplaySize     int                                `json:"displaySize,omitempty"`
	NarrowSize      int                                `json:"narrowSize,omitempty"`
	Facing          string                             `json:"facing,omitempty"`
	GroundOffsetY   *int                               `json:"groundOffsetY,omitempty"`
	Palette         map[string]ThemeComposerPetPalette `json:"palette,omitempty"`
	Effects         *ThemeComposerPetEffects           `json:"effects,omitempty"`
	StationaryPoses []string                           `json:"stationaryPoses,omitempty"`
	PaceMode        string                             `json:"paceMode,omitempty"`
	NormalSpeed     float64                            `json:"normalSpeed,omitempty"`
	WaitingPose     string                             `json:"waitingPose,omitempty"`
	PoseDebounceMs  int                                `json:"poseDebounceMs,omitempty"`
	Captions        map[string]map[string]string       `json:"captions,omitempty"`
	TapCaptions     map[string][]string                `json:"tapCaptions,omitempty"`
	Stages          []ThemeComposerPetStage            `json:"stages,omitempty"`
}

// ActiveComposerPetStage 表示已校验的单个成长阶段运行时快照。
type ActiveComposerPetStage struct {
	ID              string                       `json:"id"`
	MinTurns        int                          `json:"min_turns,omitempty"`
	MinContextPct   int                          `json:"min_context_pct,omitempty"`
	SpriteDataURL   string                       `json:"sprite_data_url,omitempty"`
	DualSheet       bool                         `json:"dual_sheet,omitempty"`
	RowsPerMode     int                          `json:"rows_per_mode,omitempty"`
	Rendering       string                       `json:"rendering,omitempty"`
	DisplaySize     int                          `json:"display_size,omitempty"`
	NarrowSize      int                          `json:"narrow_size,omitempty"`
	Facing          string                       `json:"facing,omitempty"`
	GroundOffsetY   int                          `json:"ground_offset_y"`
	StationaryPoses *[]string                    `json:"stationary_poses,omitempty"`
	Captions        map[string]map[string]string `json:"captions,omitempty"`
	TapCaptions     map[string][]string          `json:"tap_captions,omitempty"`
}

// ActiveComposerPetSlot 表示单个明暗模式（light / dark）下已校验的宠物运行时配置。
type ActiveComposerPetSlot struct {
	SpriteDataURL   string                       `json:"sprite_data_url,omitempty"`
	Builtin         bool                         `json:"builtin,omitempty"`
	DualSheet       bool                         `json:"dual_sheet,omitempty"`
	RowsPerMode     int                          `json:"rows_per_mode,omitempty"`
	Rendering       string                       `json:"rendering,omitempty"`
	DisplaySize     int                          `json:"display_size,omitempty"`
	NarrowSize      int                          `json:"narrow_size,omitempty"`
	Facing          string                       `json:"facing,omitempty"`
	GroundOffsetY   int                          `json:"ground_offset_y"`
	Palette         *ThemeComposerPetPalette     `json:"palette,omitempty"`
	Ripple          bool                         `json:"ripple"`
	Bubbles         bool                         `json:"bubbles"`
	SubagentSquad   bool                         `json:"subagent_squad"`
	StationaryPoses []string                     `json:"stationary_poses,omitempty"`
	PaceMode        string                       `json:"pace_mode,omitempty"`
	NormalSpeed     float64                      `json:"normal_speed,omitempty"`
	WaitingPose     string                       `json:"waiting_pose,omitempty"`
	PoseDebounceMs  int                          `json:"pose_debounce_ms,omitempty"`
	Captions        map[string]map[string]string `json:"captions,omitempty"`
	TapCaptions     map[string][]string          `json:"tap_captions,omitempty"`
	Stages          []ActiveComposerPetStage     `json:"stages,omitempty"`
}

// ActiveComposerPet 是通过 HUD Bridge 下发给当前宿主窗口的声明式宠物快照。
// 当客户端上传的 petHash 与当前 Hash 一致时，仅下发 Hash / Mode / Unchanged=true，避免重复传输精灵图。
type ActiveComposerPet struct {
	Hash               string                 `json:"hash,omitempty"`
	Mode               string                 `json:"mode,omitempty"`
	Unchanged          bool                   `json:"unchanged,omitempty"`
	SharedSprite       string                 `json:"shared_sprite,omitempty"`
	SharedStageSprites map[string]string      `json:"shared_stage_sprites,omitempty"`
	Light              *ActiveComposerPetSlot `json:"light,omitempty"`
	Dark               *ActiveComposerPetSlot `json:"dark,omitempty"`
}

// HostComposerPetPreview 描述当前 Antigravity App 生效主题的宠物支持状态与完整精灵预览快照。
// Status 取值："supported" | "no_theme" | "no_pet" | "discovery_disabled"。
type HostComposerPetPreview struct {
	Status        string             `json:"status"`
	HostThemeMode string             `json:"host_theme_mode,omitempty"`
	ThemeName     string             `json:"theme_name,omitempty"`
	PetName       string             `json:"pet_name,omitempty"`
	Pet           *ActiveComposerPet `json:"pet,omitempty"`
}
