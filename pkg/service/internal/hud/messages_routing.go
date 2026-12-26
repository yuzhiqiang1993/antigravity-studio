package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgOfficialDirect = model.LocalizedMessage{
		"zh-CN": "官方直连",
		"en-US": "Official Direct",
		"zh-TW": "官方直連",
		"ja":    "公式直結",
		"ko":    "공식 직접 연결",
		"es":    "Conexión oficial",
		"pt-BR": "Conexão oficial",
		"id":    "Langsung resmi",
		"vi":    "Kết nối chính thức",
	}
	msgGatewayRelay = model.LocalizedMessage{
		"zh-CN": "网关转发",
		"en-US": "Gateway Relay",
		"zh-TW": "閘道轉送",
		"ja":    "ゲートウェイ中継",
		"ko":    "게이트웨이 중계",
		"es":    "Vía pasarela",
		"pt-BR": "Via gateway",
		"id":    "Penerusan gateway",
		"vi":    "Chuyển tiếp qua cổng",
	}
	msgWeeklyBadge = model.LocalizedMessage{
		"zh-CN": "周 %s",
		"en-US": "Wk %s",
		"zh-TW": "週 %s",
		"ja":    "週 %s",
		"ko":    "주 %s",
		"es":    "Sem. %s",
		"pt-BR": "Sem. %s",
		"id":    "Mgg %s",
		"vi":    "Tuần %s",
	}

	msgReasonWeeklyReset = model.LocalizedMessage{
		"zh-CN": "按周额度重置时间优先分配给 %s",
		"en-US": "Prioritized by earliest weekly reset: %s",
		"zh-TW": "優先分配給每週額度最早重設的帳號：%s",
		"ja":    "週間リセットが早い順に割り当て: %s",
		"ko":    "주간 초기화가 빠른 순서로 배정: %s",
		"es":    "Prioridad por reinicio semanal más cercano: %s",
		"pt-BR": "Prioridade pela redefinição semanal mais próxima: %s",
		"id":    "Prioritas reset mingguan terdekat: %s",
		"vi":    "Ưu tiên tài khoản đặt lại hằng tuần sớm nhất: %s",
	}
	msgReasonReuseBinding = model.LocalizedMessage{
		"zh-CN": "沿用当前会话绑定账号：%s",
		"en-US": "Reused session account: %s",
		"zh-TW": "沿用對話綁定帳號：%s",
		"ja":    "セッションの紐付けを継続: %s",
		"ko":    "세션 연결 계정 유지: %s",
		"es":    "Se mantiene la cuenta de la sesión: %s",
		"pt-BR": "Mantida a conta da sessão: %s",
		"id":    "Mempertahankan akun sesi: %s",
		"vi":    "Giữ tài khoản đã liên kết với phiên: %s",
	}
	msgReasonBindAccount = model.LocalizedMessage{
		"zh-CN": "已为当前会话绑定账号：%s",
		"en-US": "Bound session account: %s",
		"zh-TW": "已綁定對話帳號：%s",
		"ja":    "セッションにアカウントを紐付け: %s",
		"ko":    "세션 계정 연결: %s",
		"es":    "Cuenta vinculada a la sesión: %s",
		"pt-BR": "Conta vinculada à sessão: %s",
		"id":    "Akun ditautkan ke sesi: %s",
		"vi":    "Đã liên kết tài khoản với phiên: %s",
	}
	msgReasonTemporaryAccount = model.LocalizedMessage{
		"zh-CN": "当前模型权限临时切号（保留原绑定）：%s",
		"en-US": "Temporary model-scoped account (binding preserved): %s",
		"zh-TW": "依模型權限暫時切換帳號（保留綁定）：%s",
		"ja":    "モデル権限に応じて一時切り替え（紐付け維持）: %s",
		"ko":    "모델 권한에 따라 임시 계정 전환(연결 유지): %s",
		"es":    "Cuenta temporal según el modelo (se conserva el vínculo): %s",
		"pt-BR": "Conta temporária por modelo (vínculo preservado): %s",
		"id":    "Akun sementara sesuai model (tautan tetap): %s",
		"vi":    "Tạm đổi tài khoản theo quyền mô hình (giữ liên kết): %s",
	}
	msgReasonPrimaryHost = model.LocalizedMessage{
		"zh-CN": "优先使用客户端登录账号：%s",
		"en-US": "Preferred client account: %s",
		"zh-TW": "優先使用用戶端登入帳號：%s",
		"ja":    "クライアントのログインアカウントを優先: %s",
		"ko":    "클라이언트 로그인 계정 우선 사용: %s",
		"es":    "Se prioriza la cuenta del cliente: %s",
		"pt-BR": "Preferência pela conta do cliente: %s",
		"id":    "Utamakan akun yang masuk di klien: %s",
		"vi":    "Ưu tiên tài khoản đăng nhập ứng dụng khách: %s",
	}
	msgReasonRelayDisabled = model.LocalizedMessage{
		"zh-CN": "未开启账号轮换，直连宿主账号：%s",
		"en-US": "Relay off, using host account: %s",
		"zh-TW": "未啟用帳號輪替，直連宿主帳號：%s",
		"ja":    "リレーが無効のためホストアカウントを使用: %s",
		"ko":    "릴레이가 꺼져 있어 호스트 계정 사용: %s",
		"es":    "Reenvío desactivado; cuenta del cliente: %s",
		"pt-BR": "Encaminhamento desativado; conta do cliente: %s",
		"id":    "Penerusan nonaktif; memakai akun klien: %s",
		"vi":    "Đã tắt chuyển tiếp, dùng tài khoản ứng dụng khách: %s",
	}
	msgReasonPoolDisabled = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，使用宿主账号：%s",
		"en-US": "Scheduling off, using host account: %s",
		"zh-TW": "帳號調度已關閉，使用宿主帳號：%s",
		"ja":    "ルーティングが無効のためホストアカウントを使用: %s",
		"ko":    "라우팅이 꺼져 있어 호스트 계정 사용: %s",
		"es":    "Enrutamiento desactivado; cuenta del cliente: %s",
		"pt-BR": "Roteamento desativado; conta do cliente: %s",
		"id":    "Perutean nonaktif; memakai akun klien: %s",
		"vi":    "Đã tắt định tuyến, dùng tài khoản ứng dụng khách: %s",
	}
	msgReasonSingleAccount = model.LocalizedMessage{
		"zh-CN": "单账号准入通过，使用账号：%s",
		"en-US": "Single account admitted: %s",
		"zh-TW": "單一帳號檢查通過，使用帳號：%s",
		"ja":    "単一アカウントで利用可能: %s",
		"ko":    "단일 계정 사용 가능: %s",
		"es":    "Cuenta única admitida: %s",
		"pt-BR": "Conta única aprovada: %s",
		"id":    "Akun tunggal lolos pemeriksaan: %s",
		"vi":    "Tài khoản đơn đã qua kiểm tra: %s",
	}
	msgReasonFailover = model.LocalizedMessage{
		"zh-CN": "主账号暂不可用，切至备用账号：%s",
		"en-US": "Primary unavailable, failed over to: %s",
		"zh-TW": "主要帳號暫時無法使用，已切換至備用帳號：%s",
		"ja":    "メインアカウントが利用できないため切り替え: %s",
		"ko":    "기본 계정을 사용할 수 없어 예비 계정으로 전환: %s",
		"es":    "Cuenta principal no disponible; se usa la de respaldo: %s",
		"pt-BR": "Conta principal indisponível; usando a reserva: %s",
		"id":    "Akun utama tidak tersedia; beralih ke cadangan: %s",
		"vi":    "Tài khoản chính không khả dụng, chuyển sang dự phòng: %s",
	}
	msgReasonKeepBackup = model.LocalizedMessage{
		"zh-CN": "继续使用当前接力备用账号：%s",
		"en-US": "Keeping backup relay account: %s",
		"zh-TW": "繼續使用備用帳號：%s",
		"ja":    "現在のバックアップ中継を継続: %s",
		"ko":    "현재 백업 계정으로 중계 유지: %s",
		"es":    "Se mantiene la cuenta de respaldo: %s",
		"pt-BR": "Mantida a conta de reserva: %s",
		"id":    "Tetap memakai akun cadangan: %s",
		"vi":    "Tiếp tục dùng tài khoản dự phòng: %s",
	}
	msgReasonNextBackup = model.LocalizedMessage{
		"zh-CN": "请求异常自动重试，切换至下一备用账号：%s",
		"en-US": "Retrying on next backup account: %s",
		"zh-TW": "請求異常自動重試，切換至下一個備用帳號：%s",
		"ja":    "次の予備アカウントで再試行: %s",
		"ko":    "다음 예비 계정으로 재시도: %s",
		"es":    "Reintento con la siguiente cuenta de respaldo: %s",
		"pt-BR": "Nova tentativa com a próxima conta de reserva: %s",
		"id":    "Mencoba lagi dengan akun cadangan berikutnya: %s",
		"vi":    "Thử lại với tài khoản dự phòng tiếp theo: %s",
	}
	msgReasonPrimaryRestored = model.LocalizedMessage{
		"zh-CN": "主账号已恢复可用，切回宿主账号：%s",
		"en-US": "Primary restored, switched back to: %s",
		"zh-TW": "主要帳號已恢復可用，已切回宿主帳號：%s",
		"ja":    "メインアカウントが復旧したため切り戻し: %s",
		"ko":    "기본 계정이 복구되어 다시 전환: %s",
		"es":    "Cuenta principal recuperada; se vuelve a: %s",
		"pt-BR": "Conta principal recuperada; retorno para: %s",
		"id":    "Akun utama pulih; kembali ke: %s",
		"vi":    "Tài khoản chính đã phục hồi, chuyển lại: %s",
	}
	msgReasonAuxiliary = model.LocalizedMessage{
		"zh-CN": "辅助轻量请求，免占绑定分配给 %s",
		"en-US": "Auxiliary task routed without binding: %s",
		"zh-TW": "輕量輔助請求，不綁定對話：%s",
		"ja":    "軽量タスクを紐付けなしで転送: %s",
		"ko":    "경량 작업을 연결 없이 전달: %s",
		"es":    "Tarea auxiliar sin vincular la sesión: %s",
		"pt-BR": "Tarefa auxiliar sem vincular a sessão: %s",
		"id":    "Tugas tambahan tanpa menautkan sesi: %s",
		"vi":    "Tác vụ phụ, không liên kết phiên: %s",
	}
	msgReasonInheritBinding = model.LocalizedMessage{
		"zh-CN": "继承父会话绑定账号：%s",
		"en-US": "Inherited parent session account: %s",
		"zh-TW": "沿用上層對話綁定帳號：%s",
		"ja":    "親セッションの紐付けを継承: %s",
		"ko":    "상위 세션 연결 계정 사용: %s",
		"es":    "Cuenta heredada de la sesión principal: %s",
		"pt-BR": "Conta herdada da sessão principal: %s",
		"id":    "Mengikuti akun sesi induk: %s",
		"vi":    "Kế thừa tài khoản liên kết của phiên cha: %s",
	}
	msgReasonRoundRobin = model.LocalizedMessage{
		"zh-CN": "按负载均衡分配给 %s",
		"en-US": "Routed via round robin: %s",
		"zh-TW": "透過負載平衡分配給 %s",
		"ja":    "ラウンドロビンで転送: %s",
		"ko":    "라운드 로빈으로 전달: %s",
		"es":    "Asignación por turnos rotativos: %s",
		"pt-BR": "Distribuído por rodízio: %s",
		"id":    "Dialokasikan bergiliran: %s",
		"vi":    "Phân bổ luân phiên: %s",
	}
	msgReasonRoundRobinRetry = model.LocalizedMessage{
		"zh-CN": "遇到错误重试，按负载均衡分配给 %s",
		"en-US": "Retried via round robin: %s",
		"zh-TW": "發生錯誤後重試，透過負載平衡分配給 %s",
		"ja":    "ラウンドロビンで再試行: %s",
		"ko":    "라운드 로빈으로 재시도: %s",
		"es":    "Reintento por turnos rotativos: %s",
		"pt-BR": "Nova tentativa por rodízio: %s",
		"id":    "Dicoba ulang secara bergiliran: %s",
		"vi":    "Thử lại theo luân phiên: %s",
	}
	msgReasonLastGasp = model.LocalizedMessage{
		"zh-CN": "全部账号冷却中，启用保底账号：%s",
		"en-US": "All accounts cooling down, fallback: %s",
		"zh-TW": "所有帳號冷卻中，啟用備援帳號：%s",
		"ja":    "全アカウントがクールダウン中のため代替を使用: %s",
		"ko":    "모든 계정 쿨다운 중, 대체 계정 사용: %s",
		"es":    "Todas las cuentas están en espera; cuenta de respaldo: %s",
		"pt-BR": "Todas as contas estão em espera; conta de reserva: %s",
		"id":    "Semua akun dalam masa jeda; memakai cadangan: %s",
		"vi":    "Mọi tài khoản đang chờ, dùng dự phòng: %s",
	}
	msgReasonSoftBypass = model.LocalizedMessage{
		"zh-CN": "断路器软放行试探：%s",
		"en-US": "Circuit breaker soft-bypass attempt: %s",
		"zh-TW": "斷路器試探放行：%s",
		"ja":    "サーキットブレーカーの復旧確認: %s",
		"ko":    "서킷 브레이커 복구 확인: %s",
		"es":    "Prueba de recuperación del cortacircuitos: %s",
		"pt-BR": "Teste de recuperação do disjuntor: %s",
		"id":    "Uji pemulihan pemutus sirkuit: %s",
		"vi":    "Kiểm tra phục hồi bộ ngắt mạch: %s",
	}
	msgReasonEligibleCandidate = model.LocalizedMessage{
		"zh-CN": "按候选顺序分配给可用账号：%s",
		"en-US": "Fallback to eligible candidate: %s",
		"zh-TW": "依候選順序分配給可用帳號：%s",
		"ja":    "利用可能な候補アカウントにフォールバック: %s",
		"ko":    "사용 가능한 후보 계정으로 대체: %s",
		"es":    "Se usa la siguiente cuenta apta: %s",
		"pt-BR": "Usando a próxima conta elegível: %s",
		"id":    "Memakai kandidat akun yang tersedia: %s",
		"vi":    "Dùng tài khoản phù hợp theo thứ tự: %s",
	}
	msgReasonSingleOrRelayOff = model.LocalizedMessage{
		"zh-CN": "单账号或未开启轮换，使用 %s",
		"en-US": "Single account or relay off, using %s",
		"zh-TW": "單一帳號或未啟用輪替，使用 %s",
		"ja":    "単一アカウントまたはリレー無効のため使用: %s",
		"ko":    "단일 계정이거나 릴레이가 꺼져 있어 사용: %s",
		"es":    "Cuenta única o reenvío desactivado; se usa %s",
		"pt-BR": "Conta única ou encaminhamento desativado; usando %s",
		"id":    "Akun tunggal atau penerusan nonaktif; memakai %s",
		"vi":    "Một tài khoản hoặc đã tắt chuyển tiếp, dùng %s",
	}
	msgReasonSingleOrRelayOffNoTarget = model.LocalizedMessage{
		"zh-CN": "单账号或未开启轮换，使用 ",
		"en-US": "Single account or relay off",
		"zh-TW": "單一帳號或未啟用輪替",
		"ja":    "単一アカウントまたはリレー無効",
		"ko":    "단일 계정 또는 릴레이 꺼짐",
		"es":    "Cuenta única o reenvío desactivado",
		"pt-BR": "Conta única ou encaminhamento desativado",
		"id":    "Akun tunggal atau penerusan nonaktif",
		"vi":    "Một tài khoản hoặc đã tắt chuyển tiếp",
	}
	msgReasonProvider = model.LocalizedMessage{
		"zh-CN": "已由网关转换并路由至服务商 %s",
		"en-US": "Converted and routed via provider %s",
		"zh-TW": "已由閘道轉換並轉送至供應商：%s",
		"ja":    "ゲートウェイで変換しプロバイダーへ転送: %s",
		"ko":    "게이트웨이에서 변환 후 제공업체로 전달: %s",
		"es":    "Convertido y enviado mediante el proveedor %s",
		"pt-BR": "Convertido e encaminhado pelo provedor %s",
		"id":    "Dikonversi dan diteruskan melalui penyedia %s",
		"vi":    "Đã chuyển đổi và định tuyến qua nhà cung cấp %s",
	}
	msgReasonPoolRelay = model.LocalizedMessage{
		"zh-CN": "已触发账号池接力，由 %s 承接本轮请求",
		"en-US": "Account pool relay active via %s",
		"zh-TW": "帳號池接力中，處理帳號：%s",
		"ja":    "アカウントプール中継中、処理アカウント: %s",
		"ko":    "계정 풀 중계 중, 처리 계정: %s",
		"es":    "Relevo del grupo de cuentas; cuenta: %s",
		"pt-BR": "Revezamento do grupo de contas; conta: %s",
		"id":    "Penerusan grup akun aktif; akun: %s",
		"vi":    "Chuyển tiếp nhóm tài khoản đang bật, tài khoản: %s",
	}
	msgReasonHandledBy = model.LocalizedMessage{
		"zh-CN": "由账号 %s 承接本轮请求",
		"en-US": "Handled by account %s",
		"zh-TW": "本次請求處理帳號：%s",
		"ja":    "今回のリクエストを処理したアカウント: %s",
		"ko":    "이번 요청 처리 계정: %s",
		"es":    "Cuenta que atendió la solicitud: %s",
		"pt-BR": "Conta que atendeu à solicitação: %s",
		"id":    "Ditangani oleh akun %s",
		"vi":    "Được xử lý bởi tài khoản %s",
	}
	msgReasonRetried = model.PluralMessage{
		"zh-CN": {Other: "%s（已重试 %d 次）"},
		"en-US": {One: "%s (retried %d time)", Other: "%s (retried %d times)"},
		"zh-TW": {Other: "%s（已重試 %d 次）"},
		"ja":    {Other: "%s（%d 回再試行）"},
		"ko":    {Other: "%s (%d회 재시도)"},
		"es":    {One: "%s (%d reintento)", Other: "%s (%d reintentos)"},
		"pt-BR": {One: "%s (%d nova tentativa)", Other: "%s (%d novas tentativas)"},
		"id":    {Other: "%s (dicoba ulang %d kali)"},
		"vi":    {Other: "%s (đã thử lại %d lần)"},
	}
)
