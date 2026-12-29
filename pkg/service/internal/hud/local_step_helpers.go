package hud

import (
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// BYOK 优先保留本轮记录的名称和推理档位。返回型号只属于响应，不能用来推断用户选择的模型。
func localBYOKModelName(s *Deps, cand *localSessionCandidate) string {
	id := &cand.identity
	name := s.Identities.FirstNonInternalModelCandidate(id.DetailedDisplayName, id.DisplayName)
	if name == "" {
		name = lookupBYOKVariantDisplayName(s.ConfigStore.ReadOnlySnapshot(), id.RuntimeModelID, id.CatalogModelID, id.RequestedModelID, cand.modelID)
	}
	if name == "" {
		return s.Identities.FirstNonInternalModelCandidate(cand.modelID, id.RequestedModelID, id.RuntimeModelID, id.UpstreamModelID)
	}
	if profile := id.ReasoningProfile; profile != nil && profile.Level != nil {
		return model.FormatActivityModelLabel(name, *profile.Level)
	}
	return name
}

func ResolveLocalCandidateHost(clientSource string, srcType model.SessionSourceType) (sourceHost, clientName string) {
	lower := strings.ToLower(strings.TrimSpace(clientSource))
	switch {
	case strings.Contains(lower, "ide"):
		return "ide", model.HostDisplayName(model.HostTypeIDE)
	case strings.Contains(lower, "vscode") || strings.Contains(lower, "vs code") || strings.Contains(lower, "extension") || strings.Contains(lower, "cockpit"):
		return "vscode", model.HostDisplayName(model.HostTypeVSCode)
	case strings.Contains(lower, "cli") || strings.Contains(lower, "agy"):
		return "cli", model.HostDisplayName(model.HostTypeCLI)
	case strings.Contains(lower, "app"):
		return "app", model.HostDisplayName(model.HostTypeApp)
	}
	switch srcType {
	case model.SessionSourceIDE:
		return "ide", model.HostDisplayName(model.HostTypeIDE)
	case model.SessionSourceVSCode:
		return "vscode", model.HostDisplayName(model.HostTypeVSCode)
	case model.SessionSourceCLI:
		return "cli", model.HostDisplayName(model.HostTypeCLI)
	default:
		return "app", model.HostDisplayName(model.HostTypeApp)
	}
}
