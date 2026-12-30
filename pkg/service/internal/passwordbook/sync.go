package passwordbook

import (
	"bytes"
	"context"
	"net/mail"
	"reflect"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// InspectFile 检查本机密码本文件是否存在以及是否使用主密码保护（AGPB\x01）。
func (b *Book) InspectFile() (exists bool, requiresMaster bool, err error) {
	data, err := b.read()
	if err != nil {
		return false, false, err
	}
	if data == nil {
		return false, false, nil
	}
	return true, bytes.HasPrefix(data, []byte(version)), nil
}

// ExportEntries 解锁本机密码本并导出可移植条目切片；导出结束后立即销毁会话密钥。
func (b *Book) ExportEntries(
	ctx context.Context,
	master string,
	includeSecrets bool,
	profileKeyFn func(model.BrowserLaunchTarget) string,
) ([]model.PasswordBookBackupEntry, error) {
	exists, requiresMaster, err := b.InspectFile()
	if err != nil || !exists {
		return nil, err
	}
	if err := b.openForOperation(ctx, master, requiresMaster, false); err != nil {
		return nil, err
	}
	defer b.Lock()

	b.mu.Lock()
	rows, err := b.records()
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	defer wipe(rows)

	out := make([]model.PasswordBookBackupEntry, 0, len(rows))
	for _, r := range rows {
		item := model.PasswordBookBackupEntry{
			Email:            strings.TrimSpace(r.Email),
			Phone:            strings.TrimSpace(r.Phone),
			RecoveryEmail:    strings.TrimSpace(r.RecoveryEmail),
			Note:             strings.TrimSpace(r.Note),
			Status:           strings.TrimSpace(r.Status),
			CoolingStart:     r.CoolingStart,
			CoolingDays:      r.CoolingDays,
			HasPassword:      len(r.Password) > 0,
			HasTOTP:          len(r.Seed) > 0,
			Candidates:       cloneBackupCandidates(r.Candidates),
			ProfileMode:      r.Profile.Mode,
			ProfileBrowserID: r.Profile.BrowserID,
			ProfileDirectory: r.Profile.ProfileDirectory,
		}
		if r.Profile.Mode == model.BrowserTargetManagedProfile && profileKeyFn != nil {
			item.ProfileKey = profileKeyFn(r.Profile)
		}
		if includeSecrets {
			item.Password = string(r.Password)
			item.TOTPSecret = string(r.Seed)
		}
		out = append(out, item)
	}
	return out, nil
}

// MergeEntries 按邮箱安全合并密码本条目；未开启 includeSecrets 时保留本机已有密码和 2FA 密钥。
func (b *Book) MergeEntries(
	ctx context.Context,
	master string,
	incoming []model.PasswordBookBackupEntry,
	includeSecrets bool,
	resolveAccountID func(email string) string,
	resolveProfile func(model.PasswordBookBackupEntry) model.BrowserLaunchTarget,
) (added, updated int, err error) {
	if len(incoming) == 0 {
		return 0, 0, nil
	}
	exists, requiresMaster, err := b.InspectFile()
	if err != nil {
		return 0, 0, err
	}
	if err := b.openForOperation(ctx, master, requiresMaster, !exists); err != nil {
		return 0, 0, err
	}
	defer b.Lock()

	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return 0, 0, err
	}
	defer wipe(rows)

	changed := false
	for _, item := range incoming {
		email := strings.TrimSpace(item.Email)
		if !validBackupEmail(email) {
			continue
		}
		idx := slices.IndexFunc(rows, func(r record) bool { return strings.EqualFold(strings.TrimSpace(r.Email), email) })
		if idx >= 0 {
			if mergeIntoRecord(&rows[idx], rows, idx, item, includeSecrets, resolveAccountID, resolveProfile) {
				updated++
				changed = true
			}
			continue
		}
		rec, ok := buildNewRecord(rows, item, includeSecrets, resolveAccountID, resolveProfile)
		if !ok {
			continue
		}
		rows = append(rows, rec)
		added++
		changed = true
	}
	if !changed {
		return 0, 0, nil
	}
	if err := b.write(rows, b.data[:headerSize]); err != nil {
		return 0, 0, err
	}
	return added, updated, nil
}

func (b *Book) openForOperation(ctx context.Context, master string, requiresMaster, create bool) error {
	if create {
		if master != "" {
			return b.Unlock(ctx, master, true)
		}
		return b.OpenLocal(ctx, true)
	}
	if requiresMaster {
		if master == "" {
			return ErrMaster
		}
		return b.Unlock(ctx, master, false)
	}
	return b.OpenLocal(ctx, false)
}

func validBackupEmail(email string) bool {
	_, domain, _ := strings.Cut(email, "@")
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(domain, ".")
}

func cloneBackupCandidates(src []model.BrowserCustomProxy) []model.BrowserCustomProxy {
	if len(src) == 0 {
		return nil
	}
	out := make([]model.BrowserCustomProxy, 0, len(src))
	for _, c := range src {
		norm, err := model.NormalizeBrowserCustomProxy(&c)
		if err != nil || norm == nil {
			continue
		}
		out = append(out, *norm)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func resolveSafeProfile(rows []record, selfIdx int, item model.PasswordBookBackupEntry, resolve func(model.PasswordBookBackupEntry) model.BrowserLaunchTarget) model.BrowserLaunchTarget {
	if resolve == nil {
		return model.BrowserLaunchTarget{}
	}
	target := resolve(item)
	if target.Mode == "" || target.Mode == model.BrowserTargetSystemDefault {
		return model.BrowserLaunchTarget{}
	}
	for i, r := range rows {
		if i != selfIdx && r.Profile == target {
			return model.BrowserLaunchTarget{}
		}
	}
	return target
}

func mergeIntoRecord(
	dst *record,
	rows []record,
	selfIdx int,
	item model.PasswordBookBackupEntry,
	includeSecrets bool,
	resolveAccountID func(string) string,
	resolveProfile func(model.PasswordBookBackupEntry) model.BrowserLaunchTarget,
) bool {
	beforeEntry := dst.Entry
	beforePass := bytes.Clone(dst.Password)
	beforeSeed := bytes.Clone(dst.Seed)
	beforeCands := slices.Clone(dst.Candidates)
	defer clear(beforePass)
	defer clear(beforeSeed)

	applyEntryMetadata(&dst.Entry, item, resolveAccountID)
	if target := resolveSafeProfile(rows, selfIdx, item, resolveProfile); target.Mode != "" {
		dst.Profile = target
	}
	if cands := cloneBackupCandidates(item.Candidates); len(cands) > 0 {
		dst.Candidates = cands
	}
	if includeSecrets {
		if item.Password != "" {
			clear(dst.Password)
			dst.Password = []byte(item.Password)
		}
		if item.TOTPSecret != "" {
			if seed, err := parseSeed(item.TOTPSecret); err == nil && len(seed) > 0 {
				clear(dst.Seed)
				dst.Seed = seed
			}
		}
	}
	dst.HasPassword = len(dst.Password) > 0
	dst.HasTOTP = len(dst.Seed) > 0
	dst.HasProxyCandidates = len(dst.Candidates) > 0
	return dst.Entry != beforeEntry || !bytes.Equal(dst.Password, beforePass) || !bytes.Equal(dst.Seed, beforeSeed) || !reflect.DeepEqual(dst.Candidates, beforeCands)
}

func buildNewRecord(
	rows []record,
	item model.PasswordBookBackupEntry,
	includeSecrets bool,
	resolveAccountID func(string) string,
	resolveProfile func(model.PasswordBookBackupEntry) model.BrowserLaunchTarget,
) (record, bool) {
	rec := record{Entry: Entry{ID: uuid.NewString(), Email: strings.TrimSpace(item.Email)}}
	applyEntryMetadata(&rec.Entry, item, resolveAccountID)
	rec.Profile = resolveSafeProfile(rows, -1, item, resolveProfile)
	rec.Candidates = cloneBackupCandidates(item.Candidates)
	if includeSecrets {
		if item.Password != "" {
			rec.Password = []byte(item.Password)
		}
		if item.TOTPSecret != "" {
			if seed, err := parseSeed(item.TOTPSecret); err == nil && len(seed) > 0 {
				rec.Seed = seed
			}
		}
	}
	rec.HasPassword = len(rec.Password) > 0
	rec.HasTOTP = len(rec.Seed) > 0
	rec.HasProxyCandidates = len(rec.Candidates) > 0
	if rec.Empty() {
		clear(rec.Password)
		clear(rec.Seed)
		return record{}, false
	}
	return rec, true
}

func applyEntryMetadata(dst *Entry, item model.PasswordBookBackupEntry, resolveAccountID func(string) string) {
	if v := strings.TrimSpace(item.Phone); v != "" {
		dst.Phone = v
	}
	if v := strings.TrimSpace(item.RecoveryEmail); v != "" {
		if a, err := mail.ParseAddress(v); err == nil && a.Address == v {
			dst.RecoveryEmail = v
		}
	}
	if v := strings.TrimSpace(item.Note); v != "" {
		dst.Note = v
	}
	if v := strings.TrimSpace(item.Status); v != "" {
		dst.Status = v
	}
	if item.CoolingStart > 0 && item.CoolingDays > 0 {
		probe := Entry{CoolingStart: item.CoolingStart, CoolingDays: item.CoolingDays}
		if probe.validCooling() {
			dst.CoolingStart, dst.CoolingDays = item.CoolingStart, item.CoolingDays
		}
	}
	if dst.AccountID == "" && resolveAccountID != nil {
		dst.AccountID = strings.TrimSpace(resolveAccountID(dst.Email))
	}
}
