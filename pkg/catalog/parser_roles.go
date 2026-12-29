package catalog

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/jsonwire"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

// parseAgentModelOrder 解析 `agentModelSorts[].groups[].modelIds[]` 得到模型排序权重。
func parseAgentModelOrder(response jsonwire.Object) map[string]*int64 {
	out := map[string]*int64{}
	order := int64(0)
	for _, entry := range response.Objects("agentModelSorts") {
		for _, groupObj := range entry.Objects("groups") {
			for _, id := range parseStringValues(groupObj["modelIds"]) {
				norm := model.NormalizeModelID(id)
				if norm == "" {
					continue
				}
				if _, exists := out[norm]; !exists {
					v := order
					out[norm] = &v
					order++
				}
			}
		}
	}
	return out
}

// parseOfficialModelRoles 解析官方模型角色元数据：
// 涵盖：agentModelSorts、defaultAgentModelId、专用角色字段（commandModelIds、tabModelIds、
// imageGenerationModelIds、mqueryModelIds、webSearchModelIds、commitMessageModelIds、
// audioTranscriptionModelIds、musicGenerationModelIds、ttsModelIds）以及 clientModelRoles。
//
// 返回 (模型 → 角色列表, 是否存在 role 元数据)。
func parseOfficialModelRoles(response jsonwire.Object, agentOrder map[string]*int64) (map[string][]string, bool) {
	rolesByModel := make(map[string]map[string]struct{})

	roleFields := []struct {
		field string
		role  string
	}{
		{"commandModelIds", "command"},
		{"tabModelIds", "tab"},
		{"imageGenerationModelIds", "image_generation"},
		{"mqueryModelIds", "mquery"},
		{"webSearchModelIds", "web_search"},
		{"commitMessageModelIds", "commit_message"},
		{"audioTranscriptionModelIds", "audio_transcription"},
		{"musicGenerationModelIds", "music_generation"},
		{"ttsModelIds", "tts"},
	}

	_, hasAgentSorts := response["agentModelSorts"]
	_, hasDefaultAgent := response["defaultAgentModelId"]
	_, hasClientRoles := response["clientModelRoles"]
	hasAnyRoleField := false
	for _, rf := range roleFields {
		if _, ok := response[rf.field]; ok {
			hasAnyRoleField = true
			break
		}
	}

	hasMetadata := len(agentOrder) > 0 || hasAgentSorts || hasDefaultAgent || hasClientRoles || hasAnyRoleField

	add := func(role string, modelIDs []string) {
		for _, rawID := range modelIDs {
			norm := model.NormalizeModelID(rawID)
			if norm != "" {
				hasMetadata = true
				if rolesByModel[norm] == nil {
					rolesByModel[norm] = make(map[string]struct{})
				}
				rolesByModel[norm][role] = struct{}{}
			}
		}
	}

	// 1. agentModelSorts 中的所有模型标记为 "agent"
	agentIDs := make([]string, 0, len(agentOrder))
	for id := range agentOrder {
		agentIDs = append(agentIDs, id)
	}
	add("agent", agentIDs)

	// 2. defaultAgentModelId 标记为 "agent"
	if defAgent := response.FirstString("defaultAgentModelId"); defAgent != "" {
		add("agent", []string{defAgent})
	}

	// 3. 常见专用模型角色字段
	for _, rf := range roleFields {
		add(rf.role, parseStringValues(response[rf.field]))
	}

	// 4. clientModelRoles (支持 map 或 array)
	parseClientModelRoles(response["clientModelRoles"], add)

	// 5. 兼容历史 roleModelIds 与 roles 字典
	for _, field := range []string{"roleModelIds", "roles"} {
		if roleObj, ok := response.LookupObject(field); ok {
			for role, idsValue := range roleObj {
				add(strings.ToLower(role), parseStringValues(idsValue))
			}
		}
	}

	out := make(map[string][]string, len(rolesByModel))
	for id, rolesMap := range rolesByModel {
		rolesList := make([]string, 0, len(rolesMap))
		for r := range rolesMap {
			rolesList = append(rolesList, r)
		}
		slices.Sort(rolesList)
		out[id] = rolesList
	}

	return out, hasMetadata
}

func parseClientModelRoles(raw json.RawMessage, add func(string, []string)) {
	if clientRoles, ok := jsonwire.AsObject(raw); ok {
		for role, ids := range clientRoles {
			add(strings.ToLower(role), parseStringValues(ids))
		}
		return
	}
	clientRolesArr := jsonwire.Array(raw)
	if len(clientRolesArr) == 0 {
		return
	}
	for _, elem := range clientRolesArr {
		roleObj, ok := jsonwire.AsObject(elem)
		if !ok {
			continue
		}
		role := strings.ToLower(roleObj.FirstString("role", "name", "id"))
		if role == "" {
			continue
		}
		var rawList json.RawMessage
		if v, ok := roleObj["modelIds"]; ok {
			rawList = v
		} else if v, ok := roleObj["models"]; ok {
			rawList = v
		} else if v, ok := roleObj["ids"]; ok {
			rawList = v
		}
		add(role, parseStringValues(rawList))
	}
}

// parseTierGroups 解析 `tieredModelIds` 得到 (分组 → 模型列表) 与 (模型 → 分组列表)。
func parseTierGroups(value json.RawMessage) (map[string][]string, map[string][]string) {
	byGroup := map[string][]string{}
	byModel := map[string][]string{}

	root, ok := jsonwire.AsObject(value)
	if !ok {
		return byGroup, byModel
	}

	for groupID, idsValue := range root {
		ids := parseStringValues(idsValue)
		normalized := make([]string, 0, len(ids))
		for _, id := range ids {
			norm := model.NormalizeModelID(id)
			if norm == "" {
				continue
			}
			normalized = append(normalized, norm)
			byModel[norm] = append(byModel[norm], groupID)
		}
		byGroup[groupID] = normalized
	}

	return byGroup, byModel
}
