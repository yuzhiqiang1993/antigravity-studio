package model

import (
	"regexp"
	"strings"
)

var (
	trivialPromptFillerRe = regexp.MustCompile(`^(嗯|恩|好|好的|可以|行|开始吧|开始|继续|收到|确认|没问题|ok|okay|yes|go|done|please)+$`)
	trivialPromptReplacer = strings.NewReplacer("，", "", ",", "", " ", "", "、", "", "吧", "")
	trivialPromptSet      = map[string]bool{
		"开始": true, "继续": true, "好的": true, "确认": true, "启动": true, "确定": true,
		"运行": true, "收到": true, "同意": true, "执行": true, "提交": true, "开始吧": true,
		"可以": true, "行": true, "没问题": true, "你好": true, "hi": true, "hello": true,
		"在吗": true, "测试": true, "go": true, "yes": true, "ok": true, "run": true,
		"start": true, "continue": true, "proceed": true, "done": true, "push": true,
		"commit": true,
	}
)

// IsTrivialPrompt 判断文本是否仅为寒暄、确认等无实质信息量的提示词。
func IsTrivialPrompt(text string) bool {
	normalized := strings.ToLower(strings.TrimSpace(text))
	normalized = strings.Trim(normalized, "。！？!?.,，、~～ ")
	if trivialPromptSet[normalized] {
		return true
	}
	return trivialPromptFillerRe.MatchString(trivialPromptReplacer.Replace(normalized))
}
