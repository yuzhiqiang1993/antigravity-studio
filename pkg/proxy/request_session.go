package proxy

import (
	"cmp"
	"net/http"
	"strings"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/proxy/requestctx"
)

// requestSessionContext 聚合官方透传与 BYOK 链路共享的会话、客户端来源、意图与子代理上下文。
type requestSessionContext struct {
	SessionID          string
	ClientSource       string
	Purpose            requestctx.RequestPurposeInfo
	CompressionState   requestctx.ContextCompressionState
	CheckpointIndex    *int
	IsAuxTask          bool
	IsSubagent         bool
	ParentSessionID    string
	SubagentTypeName   string
	SubagentRole       string
	SubagentRoleBucket string
}

func readSubagentHeaderMeta(r *http.Request) (typeName, role string) {
	if r == nil {
		return "", ""
	}
	typeName = model.FirstNonEmptyTrimmed(r.Header.Get("X-Subagent-Type"), r.Header.Get("X-Antigravity-Subagent-Type"))
	role = model.FirstNonEmptyTrimmed(r.Header.Get("X-Subagent-Role"), r.Header.Get("X-Antigravity-Subagent-Role"))
	return typeName, role
}

// Studio 辅助请求与日志脱敏共用同一组显式用途，优先于正文和 CLI 摘要识别。
func resolveRequestPurpose(r *http.Request, body []byte, path, modelID string) requestctx.RequestPurposeInfo {
	if header, ok := isStudioAuxiliaryHeader(r); ok {
		state := requestctx.ContextCompressionState(header)
		subtype := header
		if state == requestctx.CompressionStateTitleGeneration {
			subtype = requestctx.StudioSessionTitlePurposeSubtype
		}
		return requestctx.RequestPurposeInfo{
			CompressionState: state,
			PurposeSubtype:   subtype,
			OperationID:      strings.TrimSpace(r.Header.Get(model.HeaderStudioOperationID)),
		}
	}
	purpose := requestctx.DetectRequestPurpose(body, path, modelID)
	if isCLIGeminiGateway(r) && isGatewayCheckpoint(body) {
		return requestctx.RequestPurposeInfo{CompressionState: requestctx.CompressionStateCompressionTask, PurposeSubtype: gatewayCheckpointSubtype}
	}
	return purpose
}

func (s *Server) resolveRequestSessionContext(
	r *http.Request,
	bodyBytes []byte,
	pathForPurpose string,
	explicitSessionID string,
	modelForPurpose string,
) requestSessionContext {
	sessionID := explicitSessionID
	if sessionID == "" {
		sessionID = requestctx.ExtractSessionID(r, bodyBytes)
	}

	purpose := resolveRequestPurpose(r, bodyBytes, pathForPurpose, modelForPurpose)
	compressionState := purpose.CompressionState
	isAuxTask := requestctx.IsAuxiliaryTask(compressionState) || requestctx.IsBackgroundNonAgentRequest(bodyBytes)

	clientSource := ""
	if requestctx.IsStudioAuxiliaryPurposeInfo(purpose) && r != nil {
		clientSource = requestctx.NormalizeClientName(r.Header.Get(model.HeaderClientSource))
	}
	if clientSource == "" {
		clientSource = s.detectClientSource(r, sessionID)
	}
	// 预测正文包含会话摘录，不把引用的子代理信息当作本次任务或提取到日志里。
	skipSubagent := compressionState == requestctx.CompressionStateAgentMonitoring || compressionState == requestctx.CompressionStatePromptPrediction
	isSubagent := !skipSubagent && s.detectIsSubagent(r, sessionID, bodyBytes)
	parentSessionID := ""
	subTypeName, subRole := readSubagentHeaderMeta(r)
	if sessionID != "" && !skipSubagent {
		ident := s.resolveSubagentIdentity(sessionID)
		parentSessionID = ident.ParentSessionID
		isSubagent = isSubagent || ident.IsSubagent || parentSessionID != ""
		subTypeName = cmp.Or(subTypeName, ident.TypeName)
		subRole = cmp.Or(subRole, ident.Role)
	}
	subRoleBucket := ""
	if isSubagent {
		subRoleBucket = model.ClassifySubagentRoleBucket(subTypeName, subRole)
		purpose.ParentSessionID = cmp.Or(purpose.ParentSessionID, parentSessionID)
		if purpose.SubagentTask == "" {
			purpose.SubagentTask = requestctx.ExtractSubagentTask(bodyBytes)
		}
		purpose.SubagentTypeName = cmp.Or(purpose.SubagentTypeName, subTypeName)
		purpose.SubagentRole = cmp.Or(purpose.SubagentRole, subRole)
		purpose.SubagentRoleBucket = cmp.Or(purpose.SubagentRoleBucket, subRoleBucket)
	}

	return requestSessionContext{
		SessionID:          sessionID,
		ClientSource:       clientSource,
		Purpose:            purpose,
		CompressionState:   compressionState,
		CheckpointIndex:    purpose.CheckpointIndex,
		IsAuxTask:          isAuxTask,
		IsSubagent:         isSubagent,
		ParentSessionID:    parentSessionID,
		SubagentTypeName:   subTypeName,
		SubagentRole:       subRole,
		SubagentRoleBucket: subRoleBucket,
	}
}
