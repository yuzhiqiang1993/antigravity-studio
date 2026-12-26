package updatemgr

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgUpdateRequired = model.LocalizedMessage{
		"zh-CN": "需要更新至 v%s 才能继续使用，请打开应用完成升级。",
		"en-US": "Update v%s is required. Open Antigravity Studio to upgrade.",
		"zh-TW": "需要更新至 v%s 才能繼續使用，請開啟 Antigravity Studio 完成升級。",
		"ja":    "継続して使用するには v%s への更新が必要です。Antigravity Studio を開いて更新してください。",
		"ko":    "계속 사용하려면 v%s 업데이트가 필요합니다. Antigravity Studio를 열어 업데이트해 주세요.",
		"es":    "Se requiere la versión v%s. Abre Antigravity Studio para actualizar.",
		"pt-BR": "É necessário atualizar para v%s. Abra o Antigravity Studio para atualizar.",
		"id":    "Pembaruan ke v%s diperlukan. Buka Antigravity Studio untuk memperbarui.",
		"vi":    "Cần cập nhật lên v%s. Mở Antigravity Studio để nâng cấp.",
		"ru":    "Требуется обновление до v%s. Откройте Antigravity Studio для обновления.",
	}
	msgUpdateReady = model.LocalizedMessage{
		"zh-CN": "新版本 v%s 已下载就绪，重启即可完成升级。",
		"en-US": "Version v%s is downloaded and ready. Restart to update.",
		"zh-TW": "新版本 v%s 已下載完成，重新啟動即可完成更新。",
		"ja":    "バージョン v%s のダウンロードが完了しました。再起動すると更新されます。",
		"ko":    "버전 v%s 다운로드가 완료되었습니다. 다시 시작하여 업데이트해 주세요.",
		"es":    "La versión v%s ya se descargó. Reinicia para actualizar.",
		"pt-BR": "A versão v%s foi baixada. Reinicie para atualizar.",
		"id":    "Versi v%s sudah diunduh. Mulai ulang untuk memperbarui.",
		"vi":    "Đã tải xong phiên bản v%s. Khởi động lại để cập nhật.",
		"ru":    "Версия v%s загружена. Перезапустите приложение для обновления.",
	}
	msgUpdateAvailable = model.LocalizedMessage{
		"zh-CN": "发现新版本 v%s，可打开应用查看更新详情。",
		"en-US": "New version v%s is available. Open the app to review.",
		"zh-TW": "發現新版本 v%s，可開啟應用程式查看更新詳情。",
		"ja":    "新しいバージョン v%s が利用可能です。アプリを開いて更新内容をご確認ください。",
		"ko":    "새 버전 v%s 업데이트가 있습니다. 앱을 열어 상세 내용을 확인해 주세요.",
		"es":    "Hay una nueva versión v%s. Abre la aplicación para ver los detalles.",
		"pt-BR": "A nova versão v%s está disponível. Abra o aplicativo para ver os detalhes.",
		"id":    "Versi baru v%s tersedia. Buka aplikasi untuk melihat detailnya.",
		"vi":    "Có phiên bản mới v%s. Mở ứng dụng để xem chi tiết.",
		"ru":    "Доступна новая версия v%s. Откройте приложение, чтобы узнать подробности.",
	}
)
