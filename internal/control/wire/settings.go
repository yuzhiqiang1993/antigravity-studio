package wire

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type SettingsRequest struct {
	model.ControlGeneralSettingsInput
	Language            *string                  `json:"language,omitempty"`
	TitleModel          *string                  `json:"title_model,omitempty"`
	HUDOptimizeModel    *string                  `json:"hud_optimize_model,omitempty"`
	Subagent            *SubagentPolicyRequest   `json:"subagent,omitempty"`
	Guardian            *GuardianPolicyRequest   `json:"guardian,omitempty"`
	HostPath            *HostPathRequest         `json:"host_path,omitempty"`
	CatalogHost         *string                  `json:"catalog_host,omitempty"`
	CatalogAccount      *string                  `json:"catalog_account,omitempty"`
	ClearCatalogAccount bool                     `json:"clear_catalog_account,omitempty"`
	SidebarOrder        *[]string                `json:"sidebar_order,omitempty"`
	PinAccountManager   *bool                    `json:"pin_account_manager,omitempty"`
	DesktopPreferences  *DesktopPreferencesPatch `json:"desktop_preferences,omitempty"`
}

type SubagentPolicyRequest struct {
	Role      string                    `json:"role,omitempty"`
	Remove    bool                      `json:"remove,omitempty"`
	Mode      *string                   `json:"mode,omitempty"`
	ModelID   *string                   `json:"model_id,omitempty"`
	RoleRules *[]model.SubagentRoleRule `json:"role_rules,omitempty"`
}

type GuardianPolicyRequest struct {
	Mode    *string `json:"mode,omitempty"`
	ModelID *string `json:"model_id,omitempty"`
}

type HostPathRequest struct {
	Host  string `json:"host"`
	Path  string `json:"path,omitempty"`
	Clear bool   `json:"clear"`
}

type AccountCardViewPatch struct {
	Density         *string `json:"density,omitempty"`
	QuotaStyle      *string `json:"quota_style,omitempty"`
	ResetTime       *string `json:"reset_time,omitempty"`
	FeatureModels   *string `json:"feature_models,omitempty"`
	NoteMode        *string `json:"note_mode,omitempty"`
	ShowTierBadge   *bool   `json:"show_tier_badge,omitempty"`
	ShowRuntimeRow  *bool   `json:"show_runtime_row,omitempty"`
	ShowCustomTags  *bool   `json:"show_custom_tags,omitempty"`
	ShowProxy       *bool   `json:"show_proxy,omitempty"`
	ShowBankedReset *bool   `json:"show_banked_reset,omitempty"`
	ShowSyncTime    *bool   `json:"show_sync_time,omitempty"`
	ShowDiagnostics *bool   `json:"show_diagnostics,omitempty"`
}

type DesktopPreferencesPatch struct {
	CardView                       *AccountCardViewPatch `json:"card_view,omitempty"`
	RefreshBatchCheckAvailability  *bool                 `json:"refresh_batch_check_availability,omitempty"`
	RefreshSingleCheckAvailability *bool                 `json:"refresh_single_check_availability,omitempty"`
	ActivityListMode               *string               `json:"activity_list_mode,omitempty"`
	OverviewListMode               *string               `json:"overview_list_mode,omitempty"`
	ThemePreviewAutoplay           *bool                 `json:"theme_preview_autoplay,omitempty"`
}

type HUDSidebarPatch struct {
	Enabled          *bool   `json:"enabled,omitempty"`
	Expanded         *bool   `json:"expanded,omitempty"`
	ShowPoolQuota    *bool   `json:"show_pool_quota,omitempty"`
	PoolFamily       *string `json:"pool_family,omitempty"`
	PoolWindow       *string `json:"pool_window,omitempty"`
	ShowPoolMembers  *bool   `json:"show_pool_members,omitempty"`
	ShowHostAccount  *bool   `json:"show_host_account,omitempty"`
	ShowAccountQuota *bool   `json:"show_account_quota,omitempty"`
}

type EnableHUDRequest struct {
	Host                 string           `json:"host"`
	OptimizeModel        *string          `json:"optimize_model,omitempty"`
	OptimizeCustomPrompt *string          `json:"optimize_custom_prompt,omitempty"`
	OptimizeShortcut     *string          `json:"optimize_shortcut,omitempty"`
	OptimizeWorkspace    *bool            `json:"optimize_workspace,omitempty"`
	OptimizeRules        *bool            `json:"optimize_rules,omitempty"`
	OptimizeHistory      *bool            `json:"optimize_history,omitempty"`
	PromptPrediction     *bool            `json:"prompt_prediction,omitempty"`
	PredictionModel      *string          `json:"prediction_model,omitempty"`
	ShowPoolQuota        *bool            `json:"show_pool_quota,omitempty"`
	PoolSidebar          *HUDSidebarPatch `json:"pool_sidebar,omitempty"`
	PetSize              *int             `json:"pet_size,omitempty"`
	PetSpeed             *int             `json:"pet_speed,omitempty"`
	PetStages            *[]int           `json:"pet_stages,omitempty"`
	ShowPet              *bool            `json:"show_pet,omitempty"`
	ResetPet             bool             `json:"reset_pet,omitempty"`
	ShowFileActions      *bool            `json:"show_file_actions,omitempty"`
}

type ExperimentsRequest struct {
	Enabled    *bool           `json:"enabled,omitempty"`
	Overrides  map[string]bool `json:"overrides"`
	Items      map[string]bool `json:"items,omitempty"`
	Remove     []string        `json:"remove"`
	Replace    bool            `json:"replace"`
	EnableAll  bool            `json:"enable_all,omitempty"`
	DisableAll bool            `json:"disable_all,omitempty"`
	Confirm    bool            `json:"confirm,omitempty"`
}
