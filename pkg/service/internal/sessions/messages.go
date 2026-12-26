package sessions

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgSubagentRunning = model.LocalizedMessage{
		"zh-CN": "运行中",
		"en-US": "Running",
		"zh-TW": "執行中",
		"ja":    "実行中",
		"ko":    "실행 중",
		"es":    "En ejecución",
		"pt-BR": "Em execução",
		"id":    "Berjalan",
		"vi":    "Đang chạy",
		"ru":    "Выполняется",
	}
	msgSubagentTerminated = model.LocalizedMessage{
		"zh-CN": "已终止",
		"en-US": "Terminated",
		"zh-TW": "已終止",
		"ja":    "終了",
		"ko":    "종료됨",
		"es":    "Finalizado",
		"pt-BR": "Encerrado",
		"id":    "Dihentikan",
		"vi":    "Đã dừng",
		"ru":    "Остановлен",
	}
	msgSubagentWaiting = model.LocalizedMessage{
		"zh-CN": "等待响应",
		"en-US": "Waiting",
		"zh-TW": "等待回應",
		"ja":    "応答待ち",
		"ko":    "응답 대기",
		"es":    "Esperando respuesta",
		"pt-BR": "Aguardando resposta",
		"id":    "Menunggu respons",
		"vi":    "Chờ phản hồi",
		"ru":    "Ожидание ответа",
	}
	msgSubagentDone = model.LocalizedMessage{
		"zh-CN": "已完成",
		"en-US": "Done",
		"zh-TW": "已完成",
		"ja":    "完了",
		"ko":    "완료",
		"es":    "Listo",
		"pt-BR": "Concluído",
		"id":    "Selesai",
		"vi":    "Xong",
		"ru":    "Готово",
	}
)
