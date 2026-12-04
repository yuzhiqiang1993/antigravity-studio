package model

// VisitAgentModelSortGroups 按响应顺序访问 agentModelSorts 里的对象分组。
// 缺失字段、非数组和非对象项会被跳过。
func VisitAgentModelSortGroups(root map[string]any, visit func(group map[string]any)) {
	if len(root) == 0 || visit == nil {
		return
	}
	sorts, ok := root["agentModelSorts"].([]any)
	if !ok {
		return
	}
	for _, sortEntry := range sorts {
		sortObj, ok := sortEntry.(map[string]any)
		if !ok {
			continue
		}
		groups, ok := sortObj["groups"].([]any)
		if !ok {
			continue
		}
		for _, groupEntry := range groups {
			if groupObj, ok := groupEntry.(map[string]any); ok {
				visit(groupObj)
			}
		}
	}
}
