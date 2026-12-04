package pool

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

// ResolveHostAccount 在给定账号集合中定位宿主主号（effective host）。
// 优先使用显式 HostAccountID，其次按 HostAccountEmail 大小写不敏感匹配。
func ResolveHostAccount(accounts []model.AccountInfo, dCtx model.AccountDecisionContext) *model.AccountInfo {
	if dCtx.HostAccountID != "" {
		if account := findAccountByID(accounts, dCtx.HostAccountID); account != nil {
			return account
		}
	}
	if email := strings.TrimSpace(dCtx.HostAccountEmail); email != "" {
		for i := range accounts {
			if strings.EqualFold(accounts[i].Profile.Email, email) {
				return &accounts[i]
			}
		}
	}
	return nil
}

// resolveDisabledHost never substitutes another identity for an explicit, unknown host.
func resolveDisabledHost(accounts []model.AccountInfo, dCtx model.AccountDecisionContext) *model.AccountInfo {
	if dCtx.HostAccountID != "" {
		dCtx.HostAccountEmail = ""
		return ResolveHostAccount(accounts, dCtx)
	}
	if strings.TrimSpace(dCtx.HostAccountEmail) != "" {
		return ResolveHostAccount(accounts, dCtx)
	}
	return InferHostAccount(accounts)
}

// IsRelayedAccount 判定选中账号是否偏离宿主主号（即需要代跑）。
func IsRelayedAccount(chosen *model.AccountInfo, host *model.AccountInfo) bool {
	if chosen == nil {
		return false
	}
	if host == nil {
		return true
	}
	return chosen.ID != host.ID
}

// ResolveHostKey 返回用于宿主代跑映射的稳定 Key。
func ResolveHostKey(host *model.AccountInfo, dCtx model.AccountDecisionContext) string {
	if host != nil {
		return host.ID
	}
	if dCtx.HostAccountID != "" {
		return dCtx.HostAccountID
	}
	return strings.TrimSpace(dCtx.HostAccountEmail)
}

// PreferredActiveAccount 返回未出错的当前激活账号，其次状态为 Active 或空的账号。
// 不回退到列表首项。返回值指向 accounts 中的元素。
func PreferredActiveAccount(accounts []model.AccountInfo) *model.AccountInfo {
	for i := range accounts {
		if accounts[i].IsActive && accounts[i].Status != model.AccountStatusError {
			return &accounts[i]
		}
	}
	for i := range accounts {
		if accounts[i].Status == model.AccountStatusActive || accounts[i].Status == "" {
			return &accounts[i]
		}
	}
	return nil
}

// InferHostAccount 在未显式传入宿主主号时推断 effective host：
// 优先当前激活账号，其次首个可用账号，最后首个账号。
func InferHostAccount(accounts []model.AccountInfo) *model.AccountInfo {
	if picked := PreferredActiveAccount(accounts); picked != nil {
		return picked
	}
	if len(accounts) > 0 {
		return &accounts[0]
	}
	return nil
}

func findAccountByID(accounts []model.AccountInfo, id string) *model.AccountInfo {
	for i := range accounts {
		if accounts[i].ID == id {
			return &accounts[i]
		}
	}
	return nil
}

func resolveSelectionHost(accounts []model.AccountInfo, dCtx model.AccountDecisionContext) *model.AccountInfo {
	if dCtx.HostAccountID == "" && strings.TrimSpace(dCtx.HostAccountEmail) == "" {
		return InferHostAccount(accounts)
	}
	return ResolveHostAccount(accounts, dCtx)
}
