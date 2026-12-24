package sessionrpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/yuzhiqiang1993/antigravity-studio/pkg/host"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/session"
)

type nativeTitleReply struct {
	Summaries map[string]struct {
		Summary     string `json:"summary"`
		Annotations struct {
			Title string `json:"title"`
		} `json:"annotations"`
		TrajectoryMetadata *sessionWorkspaceMetadata `json:"trajectoryMetadata"`
	} `json:"trajectorySummaries"`
}

type conversationMetadataReply struct {
	Metadata *sessionWorkspaceMetadata `json:"metadata"`
}

type projectListReply struct {
	ProjectIDs []string `json:"projectIds"`
}

type readProjectsReply struct {
	Projects []session.WorkspaceProject `json:"projects"`
}

type cascadeMetadataRequest struct {
	CascadeID       string `json:"cascadeId"`
	Offset          int    `json:"generatorMetadataOffset"`
	IncludeMessages bool   `json:"includeMessages"`
}

type conversationMetadataRequest struct {
	ID string `json:"conversation_id"`
}
type readProjectsRequest struct {
	IDs []string `json:"ids"`
}

type workspaceRequest interface {
	struct{} | host.CascadeRequest | conversationMetadataRequest | readProjectsRequest | cascadeMetadataRequest
}
type workspaceReply interface {
	struct{} | nativeTitleReply | conversationMetadataReply | projectListReply | readProjectsReply | rawCascadeGeneratorResponse
}

// Keep both successful and error JSON bounded. Only the Connect not_found code
// proves absence; a bare HTTP 404 can mean an unsupported RPC route instead.
func readWorkspaceRPC[Q workspaceRequest, R workspaceReply](
	ctx context.Context, c *Client, endpoint *host.ActiveLSEndpoint, method string, payload Q, result *R,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("%s request encoding failed", method)
	}
	const maxJSON = 4 << 20
	statusCode, data, err := host.DoLanguageServerConnectRPC(ctx, c.rpc.HTTPClient(), endpoint.Protocol, endpoint.Port, method, endpoint.CSRFToken, body, maxJSON)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if statusCode > 0 || errors.Is(err, host.ErrConnectRPCResponseTooLarge) {
			return fmt.Errorf("%s response unreadable or exceeds 4 MiB", method)
		}
		return fmt.Errorf("%s request failed", method)
	}
	if statusCode != http.StatusOK {
		var rpcError struct {
			Code string `json:"code"`
		}
		if statusCode == http.StatusNotFound && json.Unmarshal(data, &rpcError) == nil && rpcError.Code == "not_found" && method == "GetConversationMetadata" {
			return errSessionWorkspaceNotFound
		}
		return fmt.Errorf("%s returned HTTP %d", method, statusCode)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("%s returned invalid JSON", method)
	}
	return nil
}
