package store

import (
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/syslocale"
)

// DetectDefaultStudioLanguage 按系统首选语言匹配 Studio 已注册的界面语言；
// 若当前系统语言不在支持列表中，默认回退为英文（en-US）。
func DetectDefaultStudioLanguage() string {
	return model.ResolveStudioDefaultLanguage(syslocale.DetectPreferredRaw())
}
