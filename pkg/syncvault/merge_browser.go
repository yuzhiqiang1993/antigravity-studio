package syncvault

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

// 浏览器与凭据共用账号分片，但独立比较和选择方向，避免改浏览器时重写登录凭据或账号时间戳。
func planAccountBrowser(in SyncPlanInput, plan *SyncPlan, dec *accountDecision, local, remote AccountShard, base AccountSyncBaseline) {
	if dec.newBase == nil { // 删除记录不带浏览器配置
		return
	}
	if remote.DeletedAt != 0 {
		remote.Browser = nil
	}
	if local.AccountKey == "" {
		base.BrowserHash = "" // 本机尚无账号，缺少绑定不代表主动解绑
	}
	dec.newBase.BrowserHash = base.BrowserHash
	if dec.putRemote != nil {
		dec.putRemote.Browser = remote.Browser // 未勾选时保留远端已有的配置
	}
	if !in.Scope.IncludeAccountBrowser {
		return
	}
	l, r := local.Browser, remote.Browser
	if !l.Valid() || !r.Valid() || (r != nil && AccountKeyForEmail(remote.Email) != dec.diff.AccountKey) {
		dec.diff.BrowserAction = model.SyncActionSkipped
		plan.Preview.Warnings = append(plan.Preview.Warnings, msgBrowserSkipped.Text(in.LocalConfig.Language))
		return
	}
	if l == nil && r == nil {
		dec.newBase.BrowserHash = l.contentHash()
		return
	}
	action := browserSyncAction(l, r, base.BrowserHash, in.BrowserConflictOverride)
	dec.diff.BrowserAction = action
	dec.diff.BrowserNeedsConfirmation = (action == model.SyncActionUpdateLocal || action == model.SyncActionConflict) && r.needsConfirmationOn(in.LocalConfig.ExternalBrowser)
	switch action {
	case model.SyncActionUpToDate:
		dec.newBase.BrowserHash = l.contentHash()
	case model.SyncActionConflict:
		plan.Preview.BrowserConflicts++
	case model.SyncActionUpdateLocal:
		if r.Mode == model.BrowserTargetSystemDefault {
			dec.diff.BrowserAction = model.SyncActionDeleteLocal
		}
		plan.LocalBrowsers[dec.diff.AccountKey] = *r
		plan.Preview.BrowsersPulled++
		dec.newBase.BrowserHash = r.contentHash()
	case model.SyncActionPushRemote:
		if dec.putRemote == nil {
			plan.BrowserOnlyPuts++
			copy := remote
			dec.putRemote = &copy
		}
		if l == nil {
			dec.diff.BrowserAction = model.SyncActionDeleteRemote
			l = &AccountBrowser{Mode: model.BrowserTargetSystemDefault}
		}
		dec.putRemote.Browser = l
		plan.Preview.BrowsersPushed++
		dec.newBase.BrowserHash = l.contentHash()
	}
}

func browserSyncAction(local, remote *AccountBrowser, base, resolution string) string {
	lh, rh := local.contentHash(), remote.contentHash()
	switch {
	case lh == rh:
		return model.SyncActionUpToDate
	case remote == nil || rh == base: // 老版本没有该字段，不把缺失当成解绑
		return model.SyncActionPushRemote
	case lh == base || (base == "" && local == nil):
		return model.SyncActionUpdateLocal
	case resolution == model.SyncConflictUseLocal:
		return model.SyncActionPushRemote
	case resolution == model.SyncConflictUseRemote:
		return model.SyncActionUpdateLocal
	default:
		return model.SyncActionConflict
	}
}

func browserPending(base AccountSyncBaseline, browser *AccountBrowser) bool {
	if base.BrowserHash == "" {
		return browser != nil
	}
	return browser.contentHash() != base.BrowserHash
}
