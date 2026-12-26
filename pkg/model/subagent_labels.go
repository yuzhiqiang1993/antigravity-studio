package model

// HUD 和会话树共享运行、等待、终止三态，完成态的展示文案各自保留。
var (
	SubagentRunningLabel = LocalizedMessage{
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
	SubagentWaitingLabel = LocalizedMessage{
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
	SubagentTerminatedLabel = LocalizedMessage{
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
)
