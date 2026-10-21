package pool

import (
	"testing"

	"github.com/yuzhiqiang1993/antigravity-studio-core-go/pkg/model"
)

func TestPassStage1ProviderMatch_ClaudeGroupsFiltering(t *testing.T) {
	acc := model.AccountInfo{
		ID:           "acc_gemini_only",
		ClaudeStatus: model.ProviderStatusAvailable,
	}

	snapGeminiOnly := &model.AccountQuotaSnapshot{
		Groups: []model.QuotaGroup{
			{Family: "gemini"},
		},
	}

	// 当配额组存在且无任何 claude 组时，必须过滤排除
	if passStage1ProviderMatch(acc, snapGeminiOnly, "claude") {
		t.Errorf("只有 gemini 组的账号不应通过 claude 候选过滤")
	}

	snapWithClaude := &model.AccountQuotaSnapshot{
		Groups: []model.QuotaGroup{
			{Family: "gemini"},
			{Family: "claude"},
		},
	}

	if !passStage1ProviderMatch(acc, snapWithClaude, "claude") {
		t.Errorf("包含 claude 组的账号应当通过候选过滤")
	}
}
