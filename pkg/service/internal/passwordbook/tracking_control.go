package passwordbook

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/store"
)

// VaultEntrySummary 是面向本机控制面的脱敏密码本运维条目（绝不含密码、2FA、手机号、恢复邮箱或备注明文）。
type VaultEntrySummary struct {
	EntryID              string                     `json:"entry_id"`
	AccountID            string                     `json:"account_id,omitempty"`
	IsStandalone         bool                       `json:"is_standalone"`
	Status               string                     `json:"status,omitempty"`
	CoolingStart         int64                      `json:"cooling_start,omitempty"`
	CoolingDays          int                        `json:"cooling_days,omitempty"`
	CoolingEnd           int64                      `json:"cooling_end,omitempty"`
	Profile              *model.BrowserLaunchTarget `json:"profile,omitempty"`
	HasPassword          bool                       `json:"has_password"`
	HasTOTP              bool                       `json:"has_totp"`
	ProxyCandidatesCount int                        `json:"proxy_candidates_count"`
}

// VaultTrackingRequest 用于通过控制面调整密码本条目的自定义状态、冷静期和独立浏览器绑定。
type VaultTrackingRequest struct {
	Target       string                     `json:"target"`
	CreateEmail  string                     `json:"create_email,omitempty"`
	Status       *string                    `json:"status,omitempty"`
	CoolingStart *int64                     `json:"cooling_start,omitempty"`
	CoolingDays  *int                       `json:"cooling_days,omitempty"`
	ClearCooling bool                       `json:"clear_cooling,omitempty"`
	Profile      *model.BrowserLaunchTarget `json:"profile,omitempty"`
	ClearProfile bool                       `json:"clear_profile,omitempty"`
}

// ListVaultTracking 读取密码本中所有条目的非凭据运维视图（短生命周期打开，不修改桌面窗口状态）。
func ListVaultTracking(ctx context.Context, paths *store.AppDataPaths, accounts []model.AccountInfo, master string) ([]VaultEntrySummary, error) {
	b := New(paths)
	defer b.Lock()
	exists, protected, err := b.InspectFile()
	if err != nil || !exists {
		return []VaultEntrySummary{}, err
	}
	if err = b.openForOperation(ctx, master, protected, false); err != nil {
		return nil, err
	}
	rows, err := b.records()
	if err != nil {
		return nil, err
	}
	defer wipe(rows)
	accountByEmail := buildAccountEmailIndex(accounts)
	out := make([]VaultEntrySummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, summarizeVaultRecord(r, accountByEmail))
	}
	return out, nil
}

// ApplyVaultTracking 更新单条密码本记录的状态、冷静期或独立浏览器绑定，可按需创建仅含运维信息的独立条目。
func ApplyVaultTracking(ctx context.Context, paths *store.AppDataPaths, accounts []model.AccountInfo, req VaultTrackingRequest, master string) (VaultEntrySummary, bool, error) {
	if err := validateVaultTrackingRequest(req); err != nil {
		return VaultEntrySummary{}, false, err
	}
	b := New(paths)
	defer b.Lock()
	exists, protected, err := b.InspectFile()
	if err != nil {
		return VaultEntrySummary{}, false, err
	}
	var rows []record
	if exists {
		if err = b.openForOperation(ctx, master, protected, false); err != nil {
			return VaultEntrySummary{}, false, err
		}
		rows, err = b.records()
		if err != nil {
			return VaultEntrySummary{}, false, err
		}
		defer wipe(rows)
	}
	idx, seedEntry, err := resolveTrackingRow(rows, accounts, req)
	if err != nil {
		return VaultEntrySummary{}, false, err
	}
	var prev record
	if idx >= 0 {
		prev = rows[idx]
	} else {
		prev = record{Entry: seedEntry}
	}
	next, err := applyTrackingPatch(prev, rows, idx, req)
	if err != nil {
		return VaultEntrySummary{}, false, err
	}
	changed := !trackingFieldsEqual(prev, next)
	accountByEmail := buildAccountEmailIndex(accounts)
	if !changed {
		if idx < 0 {
			return VaultEntrySummary{}, false, nil
		}
		return summarizeVaultRecord(rows[idx], accountByEmail), false, nil
	}
	if idx < 0 {
		next.ID = uuid.NewString()
		rows = append(rows, next)
		idx = len(rows) - 1
	} else {
		rows[idx] = next
	}
	removed := false
	if rows[idx].Empty() && len(rows[idx].Seed) == 0 && len(rows[idx].Password) == 0 && len(rows[idx].Candidates) == 0 {
		rows = slices.Delete(rows, idx, idx+1)
		removed = true
	}
	if err = b.writeCandidateBatch(ctx, rows); err != nil {
		return VaultEntrySummary{}, false, err
	}
	if removed {
		return VaultEntrySummary{EntryID: next.ID, AccountID: next.AccountID, IsStandalone: next.AccountID == ""}, true, nil
	}
	return summarizeVaultRecord(rows[idx], accountByEmail), true, nil
}

func validateVaultTrackingRequest(req VaultTrackingRequest) error {
	if strings.TrimSpace(req.Target) == "" && strings.TrimSpace(req.CreateEmail) == "" {
		return ErrCandidateTarget
	}
	if req.Status == nil && req.CoolingStart == nil && req.CoolingDays == nil && !req.ClearCooling && req.Profile == nil && !req.ClearProfile {
		return ErrProfile
	}
	if req.ClearCooling && (req.CoolingStart != nil || req.CoolingDays != nil) {
		return ErrCooling
	}
	if req.ClearProfile && req.Profile != nil {
		return ErrProfile
	}
	return nil
}

func resolveTrackingRow(rows []record, accounts []model.AccountInfo, req VaultTrackingRequest) (int, Entry, error) {
	rawTarget := strings.TrimSpace(req.Target)
	if rawTarget != "" {
		entry, err := resolveCandidateTarget(rawTarget, accounts, rows)
		if err != nil {
			if model.IsValidAccountEmail(rawTarget) {
				return -1, Entry{Email: rawTarget}, nil
			}
			return -1, Entry{}, err
		}
		idx, err := candidateRow(rows, entry)
		return idx, entry, err
	}
	email := strings.TrimSpace(req.CreateEmail)
	if !model.IsValidAccountEmail(email) {
		return -1, Entry{}, ErrEmail
	}
	if entry, err := resolveCandidateTarget(email, accounts, rows); err == nil {
		idx, rErr := candidateRow(rows, entry)
		return idx, entry, rErr
	}
	return -1, Entry{Email: email}, nil
}

func applyTrackingPatch(prev record, rows []record, selfIdx int, req VaultTrackingRequest) (record, error) {
	next := prev
	if req.Status != nil {
		next.Status = strings.TrimSpace(*req.Status)
	}
	if req.ClearCooling {
		next.CoolingStart, next.CoolingDays = 0, 0
	} else if req.CoolingStart != nil || req.CoolingDays != nil {
		if req.CoolingStart != nil {
			next.CoolingStart = *req.CoolingStart
		} else if next.CoolingStart == 0 {
			next.CoolingStart = time.Now().Unix()
		}
		if req.CoolingDays != nil {
			next.CoolingDays = *req.CoolingDays
		}
		if next.CoolingDays <= 0 || !next.validCooling() {
			return record{}, ErrCooling
		}
	}
	if req.ClearProfile {
		next.Profile = model.BrowserLaunchTarget{}
	} else if req.Profile != nil {
		if prev.AccountID != "" {
			return record{}, ErrProfile
		}
		target, err := model.NormalizeBrowserLaunchTarget(*req.Profile)
		if err != nil {
			return record{}, ErrProfile
		}
		if target.Mode == model.BrowserTargetSystemDefault {
			next.Profile = model.BrowserLaunchTarget{}
		} else {
			for i, r := range rows {
				if i != selfIdx && r.Profile == target {
					return record{}, ErrProfile
				}
			}
			next.Profile = target
		}
	}
	next.HasPassword = len(next.Password) > 0
	next.HasProxyCandidates = len(next.Candidates) > 0
	next.HasTOTP = len(next.Seed) > 0
	return next, nil
}

func trackingFieldsEqual(a, b record) bool {
	return a.Status == b.Status && a.CoolingStart == b.CoolingStart && a.CoolingDays == b.CoolingDays && a.Profile == b.Profile
}

func buildAccountEmailIndex(accounts []model.AccountInfo) map[string]string {
	out := make(map[string]string, len(accounts))
	for _, a := range accounts {
		if email := strings.ToLower(strings.TrimSpace(a.Profile.Email)); email != "" && a.ID != "" {
			out[email] = a.ID
		}
	}
	return out
}

func summarizeVaultRecord(r record, accountByEmail map[string]string) VaultEntrySummary {
	accID := strings.TrimSpace(r.AccountID)
	if accID == "" {
		accID = accountByEmail[strings.ToLower(strings.TrimSpace(r.Email))]
	}
	var profile *model.BrowserLaunchTarget
	if r.Profile.Mode != "" {
		cp := r.Profile
		profile = &cp
	}
	return VaultEntrySummary{
		EntryID:              r.ID,
		AccountID:            accID,
		IsStandalone:         accID == "",
		Status:               r.Status,
		CoolingStart:         r.CoolingStart,
		CoolingDays:          r.CoolingDays,
		CoolingEnd:           r.CoolingEnd(),
		Profile:              profile,
		HasPassword:          len(r.Password) > 0,
		HasTOTP:              len(r.Seed) > 0,
		ProxyCandidatesCount: len(r.Candidates),
	}
}
