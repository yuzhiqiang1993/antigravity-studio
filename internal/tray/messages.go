package tray

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgActiveSessions = model.LocalizedMessage{
		"zh-CN": "会话 %d",
		"en-US": "SES %d",
		"zh-TW": "對話 %d",
		"ja":    "会話 %d",
		"ko":    "세션 %d",
		"es":    "Ses. %d",
		"pt-BR": "Sess. %d",
		"id":    "Sesi %d",
		"vi":    "Phiên %d",
	}
	msgAvgLatency = model.LocalizedMessage{
		"zh-CN": "耗时 %.2fs",
		"en-US": "LAT %.2fs",
		"zh-TW": "耗時 %.2fs",
		"ja":    "時間 %.2fs",
		"ko":    "시간 %.2fs",
		"es":    "Dur. %.2fs",
		"pt-BR": "Dur. %.2fs",
		"id":    "Dur. %.2fs",
		"vi":    "TG %.2fs",
	}
	msgHideWindow = model.LocalizedMessage{
		"zh-CN": "隐藏主窗口",
		"en-US": "Hide main window",
		"zh-TW": "隱藏主視窗",
		"ja":    "メインウィンドウを隠す",
		"ko":    "기본 창 숨기기",
		"es":    "Ocultar ventana principal",
		"pt-BR": "Ocultar janela principal",
		"id":    "Sembunyikan jendela utama",
		"vi":    "Ẩn cửa sổ chính",
	}
	msgLightweight = model.LocalizedMessage{
		"zh-CN": "轻量模式",
		"en-US": "Lightweight mode",
		"zh-TW": "輕量模式",
		"ja":    "軽量モード",
		"ko":    "경량 모드",
		"es":    "Modo ligero",
		"pt-BR": "Modo leve",
		"id":    "Mode ringan",
		"vi":    "Chế độ nhẹ",
	}
	msgOpenTray = model.LocalizedMessage{
		"zh-CN": "打开托盘面板",
		"en-US": "Open tray panel",
		"zh-TW": "開啟系統匣面板",
		"ja":    "トレイパネルを開く",
		"ko":    "트레이 패널 열기",
		"es":    "Abrir panel de la bandeja",
		"pt-BR": "Abrir painel da bandeja",
		"id":    "Buka panel baki sistem",
		"vi":    "Mở bảng khay hệ thống",
	}
	msgOpenWindow = model.LocalizedMessage{
		"zh-CN": "打开主窗口",
		"en-US": "Open main window",
		"zh-TW": "開啟主視窗",
		"ja":    "メインウィンドウを開く",
		"ko":    "기본 창 열기",
		"es":    "Abrir ventana principal",
		"pt-BR": "Abrir janela principal",
		"id":    "Buka jendela utama",
		"vi":    "Mở cửa sổ chính",
	}
	msgQuit = model.LocalizedMessage{
		"zh-CN": "退出 Antigravity Studio",
		"en-US": "Quit Antigravity Studio",
		"zh-TW": "結束 Antigravity Studio",
		"ja":    "Antigravity Studio を終了",
		"ko":    "Antigravity Studio 종료",
		"es":    "Salir de Antigravity Studio",
		"pt-BR": "Sair do Antigravity Studio",
		"id":    "Keluar dari Antigravity Studio",
		"vi":    "Thoát Antigravity Studio",
	}
	msgRateLimited = model.LocalizedMessage{
		"zh-CN": "官方限流",
		"en-US": "Rate limited",
		"zh-TW": "流量限制",
		"ja":    "レート制限中",
		"ko":    "요청 제한 중",
		"es":    "Límite de solicitudes",
		"pt-BR": "Limite de solicitações",
		"id":    "Permintaan dibatasi",
		"vi":    "Giới hạn yêu cầu",
	}
	msgLowQuota = model.LocalizedMessage{
		"zh-CN": "额度告急",
		"en-US": "Low quota",
		"zh-TW": "額度不足",
		"ja":    "クォータ不足",
		"ko":    "할당량 부족",
		"es":    "Cuota baja",
		"pt-BR": "Cota baixa",
		"id":    "Kuota menipis",
		"vi":    "Sắp hết hạn mức",
	}
	msgStandby = model.LocalizedMessage{
		"zh-CN": "待命中",
		"en-US": "Standby",
		"zh-TW": "待命",
		"ja":    "待機中",
		"ko":    "대기 중",
		"es":    "En espera",
		"pt-BR": "Em espera",
		"id":    "Siaga",
		"vi":    "Chờ",
	}
	msgProxyNotReady = model.LocalizedMessage{
		"zh-CN": "代理未就绪",
		"en-US": "Gateway not ready",
		"zh-TW": "閘道未就緒",
		"ja":    "ゲートウェイ準備未完了",
		"ko":    "게이트웨이 준비 안 됨",
		"es":    "Puerta de enlace no lista",
		"pt-BR": "Gateway não está pronto",
		"id":    "Gateway belum siap",
		"vi":    "Cổng chưa sẵn sàng",
	}
	msgPoolCount = model.PluralMessage{
		"zh-CN": {Other: "%s (%d 个账号)"},
		"en-US": {One: "%s (%d account)", Other: "%s (%d accounts)"},
		"zh-TW": {Other: "%s（%d 個帳號）"},
		"ja":    {Other: "%s（%d アカウント）"},
		"ko":    {Other: "%s (계정 %d개)"},
		"es":    {One: "%s (%d cuenta)", Other: "%s (%d cuentas)"},
		"pt-BR": {One: "%s (%d conta)", Other: "%s (%d contas)"},
		"id":    {Other: "%s (%d akun)"},
		"vi":    {Other: "%s (%d tài khoản)"},
	}
	msgSessions = model.PluralMessage{
		"zh-CN": {Other: "%d 个会话"},
		"en-US": {One: "%d session", Other: "%d sessions"},
		"zh-TW": {Other: "%d 個對話"},
		"ja":    {Other: "%d セッション"},
		"ko":    {Other: "세션 %d개"},
		"es":    {One: "%d sesión", Other: "%d sesiones"},
		"pt-BR": {One: "%d sessão", Other: "%d sessões"},
		"id":    {Other: "%d sesi"},
		"vi":    {Other: "%d phiên"},
	}
	msgCooldown = model.LocalizedMessage{
		"zh-CN": "429 冷却中",
		"en-US": "429 cooldown",
		"zh-TW": "429 冷卻中",
		"ja":    "429 待機中",
		"ko":    "429 대기 중",
		"es":    "Espera por 429",
		"pt-BR": "Espera por 429",
		"id":    "Jeda 429",
		"vi":    "Chờ sau lỗi 429",
	}
	msgLatency = model.LocalizedMessage{
		"zh-CN": "耗时 %.2fs",
		"en-US": "Latency %.2fs",
		"zh-TW": "耗時 %.2fs",
		"ja":    "所要時間 %.2fs",
		"ko":    "소요 시간 %.2fs",
		"es":    "Duración %.2fs",
		"pt-BR": "Duração %.2fs",
		"id":    "Durasi %.2fs",
		"vi":    "Thời gian %.2fs",
	}
)
