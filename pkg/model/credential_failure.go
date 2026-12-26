package model

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// 前端直接导入同一份小写子串表，判读快照里的刷新错误原文。
//
//go:embed credential_failure_markers.json
var credentialFailureMarkersJSON []byte

//go:embed account_suspension_markers.json
var suspensionMarkersJSON []byte

var credentialFailureMarkers, suspensionMarkers []string

func init() {
	if err := json.Unmarshal(credentialFailureMarkersJSON, &credentialFailureMarkers); err != nil {
		panic(err)
	}
	if err := json.Unmarshal(suspensionMarkersJSON, &suspensionMarkers); err != nil {
		panic(err)
	}
}

// IsCredentialFailureMessage 判断错误文案是否匹配已知凭据失效特征。
func IsCredentialFailureMessage(msg string) bool {
	return matchesFailureMarker(msg, credentialFailureMarkers)
}

func matchesFailureMarker(msg string, markers []string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return false
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
