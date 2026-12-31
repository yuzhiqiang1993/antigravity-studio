package wire

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type BrowserBindRequest struct {
	Target           string                  `json:"target"`
	Mode             model.BrowserTargetMode `json:"mode"`
	ProfileID        string                  `json:"profile_id,omitempty"`
	BrowserID        string                  `json:"browser_id,omitempty"`
	ProfileDirectory string                  `json:"profile_directory,omitempty"`
}

type BrowserProfileCreateRequest struct {
	Name                string                            `json:"name"`
	BrowserID           string                            `json:"browser_id"`
	ProxyMode           model.BrowserProxyMode            `json:"proxy_mode,omitempty"`
	CustomProxy         *model.BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	Region              string                            `json:"region,omitempty"`
	TimezoneMode        model.BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone            string                            `json:"timezone,omitempty"`
	Language            string                            `json:"language,omitempty"`
	FingerprintMode     model.BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed     string                            `json:"fingerprint_seed,omitempty"`
	FingerprintOverride *model.BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ExtraArgs           string                            `json:"extra_args,omitempty"`
	DirectoryPath       string                            `json:"directory_path,omitempty"`
	Note                string                            `json:"note,omitempty"`
	BindAccount         string                            `json:"bind_account,omitempty"`
}

type BrowserProfileUpdateRequest struct {
	ID                       string                            `json:"id"`
	BrowserID                string                            `json:"browser_id,omitempty"`
	Name                     string                            `json:"name,omitempty"`
	ProxyMode                model.BrowserProxyMode            `json:"proxy_mode,omitempty"`
	CustomProxy              *model.BrowserCustomProxy         `json:"custom_proxy,omitempty"`
	Region                   string                            `json:"region,omitempty"`
	TimezoneMode             model.BrowserTimezoneMode         `json:"timezone_mode,omitempty"`
	Timezone                 *string                           `json:"timezone,omitempty"`
	Language                 *string                           `json:"language,omitempty"`
	FingerprintMode          model.BrowserFingerprintMode      `json:"fingerprint_mode,omitempty"`
	FingerprintSeed          *string                           `json:"fingerprint_seed,omitempty"`
	FingerprintOverride      *model.BrowserFingerprintOverride `json:"fingerprint_override,omitempty"`
	ResetFingerprintOverride bool                              `json:"reset_fingerprint_override,omitempty"`
	ExtraArgs                *string                           `json:"extra_args,omitempty"`
	Note                     *string                           `json:"note,omitempty"`
	UpdateBinding            bool                              `json:"update_binding,omitempty"`
	BindAccount              string                            `json:"bind_account,omitempty"`
}

type BrowserProfileDeleteRequest struct {
	ProfileID string `json:"profile_id"`
	Confirm   bool   `json:"confirm"`
}

type BrowserProfileCloseRequest struct {
	ProfileID     string                     `json:"profile_id,omitempty"`
	Target        *model.BrowserLaunchTarget `json:"target,omitempty"`
	All           bool                       `json:"all,omitempty"`
	IncludeSystem bool                       `json:"include_system,omitempty"`
	Confirm       bool                       `json:"confirm,omitempty"`
}

type BrowserProfileClearCacheRequest struct {
	ProfileID string `json:"profile_id"`
}

type BrowserCustomRemoveRequest struct {
	BrowserID string `json:"browser_id"`
}

type BrowserOpenRequest struct {
	URL            string                     `json:"url,omitempty"`
	URLs           []string                   `json:"urls,omitempty"`
	Target         string                     `json:"target,omitempty"`
	OverrideTarget *model.BrowserLaunchTarget `json:"override_target,omitempty"`
}

type BrowserRootRequest struct {
	Dir   string `json:"dir,omitempty"`
	Reset bool   `json:"reset,omitempty"`
}

type BrowserLaunchURLsRequest struct {
	URLs  []string `json:"urls,omitempty"`
	Reset bool     `json:"reset,omitempty"`
}

type BrowserCandidatesRequest struct {
	model.ControlCandidateRequest
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

type VaultTrackingListRequest struct {
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}

type VaultTrackingUpdateRequest struct {
	model.ControlVaultTrackingRequest
	PasswordBookMaster string `json:"password_book_master,omitempty"`
}
