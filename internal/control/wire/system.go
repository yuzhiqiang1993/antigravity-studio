package wire

import (
	jsonv2 "encoding/json/v2"
)

type HostRequest struct {
	Host string `json:"host"`
}

type HostControlRequest struct {
	Host          string `json:"host"`
	Action        string `json:"action"` // start | restart | stop
	Confirm       bool   `json:"confirm"`
	SkipPreflight bool   `json:"skip_preflight"`
}

type HostClearRequest struct {
	Host    string `json:"host"`
	Confirm bool   `json:"confirm"`
}

type IssueDraftRequest struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Repo  string `json:"repo,omitempty"`
}

type UpdateActionRequest struct {
	Action  string `json:"action"` // status | check | changelog | download | cancel_download | ignore | clear_ignore | open
	Version string `json:"version,omitempty"`
	List    bool   `json:"list,omitempty"`
	Limit   int    `json:"limit,omitempty"`
	Lang    string `json:"lang,omitempty"`
	Fresh   bool   `json:"fresh,omitempty"`
}

type SystemPerfRequest struct {
	TriggerGC bool `json:"trigger_gc,omitempty"`
}

type MaintenanceRequest struct {
	Storage     bool `json:"storage,omitempty"`
	PreviewSync bool `json:"preview_sync,omitempty"`
	CheckUpdate bool `json:"check_update,omitempty"`
	OpenUpdate  bool `json:"open_update,omitempty"`
}

// 未知操作不能被当成普通查询并返回成功。
func (req *MaintenanceRequest) UnmarshalJSON(raw []byte) error {
	type wire MaintenanceRequest
	return jsonv2.Unmarshal(raw, (*wire)(req), jsonv2.RejectUnknownMembers(true))
}

func (req MaintenanceRequest) Valid() bool {
	count := 0
	for _, enabled := range []bool{req.Storage, req.PreviewSync, req.CheckUpdate, req.OpenUpdate} {
		if enabled {
			count++
		}
	}
	return count <= 1
}
