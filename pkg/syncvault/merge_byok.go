package syncvault

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func planBYOK(in SyncPlanInput, plan *SyncPlan, now int64) {
	localPayload, skippedCreds := ExtractBYOKPayload(in.LocalConfig, in.LocalAccounts)
	localHash := BYOKContentHash(localPayload)
	localUpdatedAt := in.LocalState.LocalBYOKUpdatedAt
	if in.LocalState.LastLocalBYOKHash != localHash || localUpdatedAt == 0 {
		localUpdatedAt = now
	}
	preview := buildBYOKBasePreview(localPayload, skippedCreds, localUpdatedAt, in.Remote.BYOK)
	if !in.Scope.BYOK {
		preview.Action = model.SyncActionSkipped
		preview.Summary = "未勾选 BYOK 同步"
		plan.Preview.BYOK = preview
		return
	}
	if len(skippedCreds) > 0 {
		plan.Preview.Warnings = append(plan.Preview.Warnings,
			"以下 Vertex 服务商使用本机凭据文件路径，同步时已自动跳过路径："+strings.Join(skippedCreds, "、"))
	}

	if in.Remote.BYOK == nil {
		applyBYOKWhenRemoteMissing(in, plan, &preview, localPayload, localHash, localUpdatedAt)
		plan.Preview.BYOK = preview
		return
	}

	remoteHash := in.Remote.BYOK.ContentHash
	if remoteHash == "" {
		remoteHash = BYOKContentHash(in.Remote.BYOK.Payload)
	}
	if localHash == remoteHash {
		preview.Action = model.SyncActionUpToDate
		preview.Summary = "双端 BYOK 服务商、路由与调度策略完全一致"
		recordBYOKState(&plan.NextLocalState, localHash, localUpdatedAt)
		plan.Preview.BYOK = preview
		return
	}

	applyBYOKDivergence(in, plan, &preview, localPayload, localHash, localUpdatedAt, remoteHash)
	plan.Preview.BYOK = preview
}

func buildBYOKBasePreview(localPayload BYOKPayload, skippedCreds []string, localUpdatedAt int64, remote *BYOKShard) model.SyncBYOKPreview {
	preview := model.SyncBYOKPreview{
		ProvidersLocal:          len(localPayload.Providers),
		BindingsLocal:           len(localPayload.ProviderModelBindings),
		VariantsLocal:           len(localPayload.ModelRouteVariants),
		RelayStrategyLocal:      string(localPayload.AccountPoolRelayConfig.Strategy),
		LocalUpdatedAt:          localUpdatedAt,
		SkippedCredentialsFiles: nonNilSlice(skippedCreds),
	}
	if remote != nil {
		rp := remote.Payload
		preview.ProvidersRemote = len(rp.Providers)
		preview.BindingsRemote = len(rp.ProviderModelBindings)
		preview.VariantsRemote = len(rp.ModelRouteVariants)
		preview.RelayStrategyRemote = string(rp.AccountPoolRelayConfig.Strategy)
		preview.RemoteUpdatedAt = remote.UpdatedAt
		preview.RemoteMachine = remote.UpdatedByMachine
	}
	return preview
}

func applyBYOKWhenRemoteMissing(in SyncPlanInput, plan *SyncPlan, preview *model.SyncBYOKPreview, localPayload BYOKPayload, localHash string, localUpdatedAt int64) {
	if IsEmptyBYOK(localPayload) {
		preview.Action = model.SyncActionUpToDate
		preview.Summary = "双端均暂无自定义 BYOK 配置"
		return
	}
	preview.Action = model.SyncActionPushRemote
	preview.Summary = "远端尚无 BYOK 配置，将加密推送本机配置"
	plan.BYOKPushToRemote = &BYOKShard{
		Payload:          localPayload,
		ContentHash:      localHash,
		UpdatedAt:        localUpdatedAt,
		UpdatedByMachine: in.LocalState.MachineName,
	}
	recordBYOKState(&plan.NextLocalState, localHash, localUpdatedAt)
}

func applyBYOKDivergence(in SyncPlanInput, plan *SyncPlan, preview *model.SyncBYOKPreview, localPayload BYOKPayload, localHash string, localUpdatedAt int64, remoteHash string) {
	baseHash := in.LocalState.BaseBYOKHash
	localChanged := baseHash == "" || localHash != baseHash
	remoteChanged := baseHash == "" || remoteHash != baseHash
	if baseHash == "" && IsEmptyBYOK(localPayload) {
		localChanged = false
	}

	if !localChanged && remoteChanged {
		rp := in.Remote.BYOK.Payload
		preview.Action = model.SyncActionUpdateLocal
		preview.Summary = "远端 BYOK 配置有更新，将合入本机"
		plan.BYOKApplyToLocal = &rp
		recordBYOKState(&plan.NextLocalState, remoteHash, in.Remote.BYOK.UpdatedAt)
		return
	}
	if localChanged && !remoteChanged {
		preview.Action = model.SyncActionPushRemote
		preview.Summary = "本机 BYOK 配置有更新，将推送到远端"
		plan.BYOKPushToRemote = &BYOKShard{
			Payload:          localPayload,
			ContentHash:      localHash,
			UpdatedAt:        localUpdatedAt,
			UpdatedByMachine: in.LocalState.MachineName,
		}
		recordBYOKState(&plan.NextLocalState, localHash, localUpdatedAt)
		return
	}

	switch in.BYOKConflictOverride {
	case model.SyncConflictUseRemote:
		rp := in.Remote.BYOK.Payload
		preview.Action = model.SyncActionUpdateLocal
		preview.Summary = "已选择以远端 BYOK 配置覆盖本机（写前自动备份）"
		plan.BYOKApplyToLocal = &rp
		recordBYOKState(&plan.NextLocalState, remoteHash, in.Remote.BYOK.UpdatedAt)
	case model.SyncConflictUseLocal:
		preview.Action = model.SyncActionPushRemote
		preview.Summary = "已选择以本机 BYOK 配置覆盖远端"
		plan.BYOKPushToRemote = &BYOKShard{
			Payload:          localPayload,
			ContentHash:      localHash,
			UpdatedAt:        localUpdatedAt,
			UpdatedByMachine: in.LocalState.MachineName,
		}
		recordBYOKState(&plan.NextLocalState, localHash, localUpdatedAt)
	default:
		preview.Action = model.SyncActionConflict
		preview.Conflict = true
		preview.Summary = "双端均修改了 BYOK 配置，请在同步确认中选择保留远端或推送本机"
	}
}

func recordBYOKState(state *LocalSyncState, hash string, updatedAt int64) {
	state.BaseBYOKHash = hash
	state.LastLocalBYOKHash = hash
	state.LocalBYOKUpdatedAt = updatedAt
}
