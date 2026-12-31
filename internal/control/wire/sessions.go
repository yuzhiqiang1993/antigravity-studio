package wire

import (
	jsonv2 "encoding/json/v2"

	"github.com/google/uuid"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

type SessionSetRequest struct {
	ID     string  `json:"id"`
	Pinned *bool   `json:"pinned,omitempty"`
	Title  *string `json:"title,omitempty"`
}

type SessionGenerateTitleRequest struct {
	ID             string   `json:"id"`
	RejectedTitles []string `json:"rejected_titles,omitempty"`
}

type SessionMoveRequest struct {
	ID        string `json:"id"`
	Workspace string `json:"workspace"`
	Confirm   bool   `json:"confirm"`
}

type SessionDeleteRequest struct {
	IDs     []string `json:"ids"`
	Confirm bool     `json:"confirm"`
}

type WorkspaceImportRequest struct {
	Path    string                             `json:"path"`
	Apply   bool                               `json:"apply,omitempty"`
	Items   []model.WorkspaceImportItemRequest `json:"items,omitempty"`
	Confirm bool                               `json:"confirm,omitempty"`
}

const HandoffReuseNotice = "相同会话、目标和项目会复用最近 64 条接力记录中的副本。Studio 重启或记录淘汰后，请先核对已有副本。"

type HandoffRequest struct {
	ID      string `json:"id"`
	To      string `json:"to"`
	Project string `json:"project,omitempty"`
	Confirm bool   `json:"confirm"`
}

// 拒绝拼错或重复的目标字段，避免带确认的请求静默落到默认项目。
func (req *HandoffRequest) UnmarshalJSON(raw []byte) error {
	type wire HandoffRequest
	return jsonv2.Unmarshal(raw, (*wire)(req), jsonv2.RejectUnknownMembers(true))
}

func HandoffUUID(id string) bool {
	return len(id) == 36 && uuid.Validate(id) == nil
}

func (req HandoffRequest) Valid() bool {
	return HandoffUUID(req.ID) &&
		(req.To == model.HostTypeApp || (req.To == model.HostTypeCLI && req.Project == ""))
}
