package wire

type ThemePathRequest struct {
	Path string `json:"path"`
}

type ThemeInstallRequest struct {
	Path     string `json:"path"`
	Target   string `json:"target,omitempty"` // "host" | "studio"
	Apply    bool   `json:"apply,omitempty"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type ThemeCommunityInstallRequest struct {
	ThemeID  string `json:"theme_id"`
	Activate bool   `json:"activate,omitempty"`
	Mode     string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type ThemeActivateHostRequest struct {
	Source string `json:"source,omitempty"` // "" | "antigravity_plugin" | "preset" | "pack"
	PackID string `json:"pack_id"`
	Mode   string `json:"mode,omitempty"` // "" | "light" | "dark"
}

type ThemePackRequest struct {
	Dir    string `json:"dir"`
	Output string `json:"output,omitempty"`
}

type ThemeExportAppRequest struct {
	Source string `json:"source,omitempty"`
	PackID string `json:"pack_id"`
}

type ThemeUninstallRequest struct {
	PackID  string `json:"pack_id"`
	Target  string `json:"target,omitempty"` // "" | "host" | "studio"
	Confirm bool   `json:"confirm"`
}
