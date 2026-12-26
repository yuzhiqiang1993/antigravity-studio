package sessions

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgSubagentRunning    = model.LocalizedMessage{"zh-CN": "运行中", "en-US": "Running"}
	msgSubagentTerminated = model.LocalizedMessage{"zh-CN": "已终止", "en-US": "Terminated"}
	msgSubagentWaiting    = model.LocalizedMessage{"zh-CN": "等待响应", "en-US": "Waiting"}
	msgSubagentDone       = model.LocalizedMessage{"zh-CN": "已完成", "en-US": "Done"}
)
