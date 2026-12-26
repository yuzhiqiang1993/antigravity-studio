package updatemgr

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgUpdateRequired = model.LocalizedMessage{
		"zh-CN": "需要更新至 v%s 才能继续使用，请打开应用完成升级。",
		"en-US": "Update v%s is required. Open Antigravity Studio to upgrade.",
	}
	msgUpdateReady = model.LocalizedMessage{
		"zh-CN": "新版本 v%s 已下载就绪，重启即可完成升级。",
		"en-US": "Version v%s is downloaded and ready. Restart to update.",
	}
	msgUpdateAvailable = model.LocalizedMessage{
		"zh-CN": "发现新版本 v%s，可打开应用查看更新详情。",
		"en-US": "New version v%s is available. Open the app to review.",
	}
)
