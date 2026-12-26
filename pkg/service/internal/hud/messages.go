package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgUnsupportedBridgeAction = model.LocalizedMessage{
		"zh-CN": "不支持的 Bridge 操作 %q",
		"en-US": "Unsupported bridge action %q",
		"zh-TW": "不支援的 Bridge 操作 %q",
		"ja":    "未対応の Bridge 操作 %q",
		"ko":    "지원하지 않는 Bridge 작업 %q",
		"es":    "Acción de Bridge no admitida: %q",
		"pt-BR": "Ação do Bridge não suportada: %q",
		"id":    "Tindakan Bridge tidak didukung: %q",
		"vi":    "Thao tác Bridge không được hỗ trợ: %q",
	}
	msgInvalidConversationID = model.LocalizedMessage{
		"zh-CN": "会话 ID 格式非法",
		"en-US": "Invalid conversation ID",
		"zh-TW": "對話 ID 格式無效",
		"ja":    "セッション ID の形式が無効です",
		"ko":    "세션 ID 형식이 올바르지 않습니다",
		"es":    "ID de conversación no válido",
		"pt-BR": "ID de conversa inválido",
		"id":    "ID percakapan tidak valid",
		"vi":    "ID cuộc trò chuyện không hợp lệ",
	}
	msgOptimizeModelMismatch = model.LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
		"zh-TW": "請求的模型與已儲存的提示詞最佳化模型不一致，請重新整理後重試",
		"ja":    "リクエストしたモデルが保存済みの最適化モデルと異なります。更新して再試行してください",
		"ko":    "요청한 모델이 저장된 최적화 모델과 다릅니다. 새로고침한 후 다시 시도해 주세요",
		"es":    "El modelo solicitado no coincide con el modelo de optimización guardado; actualiza y vuelve a intentarlo",
		"pt-BR": "O modelo solicitado difere do modelo de otimização salvo; atualize e tente novamente",
		"id":    "Model yang diminta berbeda dari model optimasi tersimpan; perbarui, lalu coba lagi",
		"vi":    "Mô hình được yêu cầu khác với mô hình tối ưu đã lưu; hãy làm mới rồi thử lại",
	}
	msgConfigStoreNotReady = model.LocalizedMessage{
		"zh-CN": "配置存储未初始化",
		"en-US": "Configuration store is not initialized",
		"zh-TW": "設定儲存區尚未初始化",
		"ja":    "設定ストアが初期化されていません",
		"ko":    "설정 저장소가 초기화되지 않았습니다",
		"es":    "El almacén de configuración no está inicializado",
		"pt-BR": "O armazenamento de configurações não foi inicializado",
		"id":    "Penyimpanan konfigurasi belum diinisialisasi",
		"vi":    "Kho cấu hình chưa được khởi tạo",
	}

	msgNewChat = model.LocalizedMessage{
		"zh-CN": "新会话",
		"en-US": "New Chat",
		"zh-TW": "新對話",
		"ja":    "新しいチャット",
		"ko":    "새 채팅",
		"es":    "Nuevo chat",
		"pt-BR": "Nova sessão",
		"id":    "Chat baru",
		"vi":    "Trò chuyện mới",
	}
	msgLiveSync = model.LocalizedMessage{
		"zh-CN": "实时同步",
		"en-US": "Live Sync",
		"zh-TW": "即時同步",
		"ja":    "リアルタイム同期",
		"ko":    "실시간 동기화",
		"es":    "Sincronización en vivo",
		"pt-BR": "Sincronização ao vivo",
		"id":    "Sinkronisasi langsung",
		"vi":    "Đồng bộ tức thời",
	}
	msgLocalHistory = model.LocalizedMessage{
		"zh-CN": "本地记录",
		"en-US": "Local History",
		"zh-TW": "本機紀錄",
		"ja":    "ローカル履歴",
		"ko":    "로컬 기록",
		"es":    "Historial local",
		"pt-BR": "Histórico local",
		"id":    "Riwayat lokal",
		"vi":    "Lịch sử cục bộ",
	}
	msgLocalEstimate = model.LocalizedMessage{
		"zh-CN": "本地估算",
		"en-US": "Local Estimate",
		"zh-TW": "本機估算",
		"ja":    "ローカル推定",
		"ko":    "로컬 추정",
		"es":    "Estimación local",
		"pt-BR": "Estimativa local",
		"id":    "Perkiraan lokal",
		"vi":    "Ước tính cục bộ",
	}
	msgGatewayLive = model.LocalizedMessage{
		"zh-CN": "网关实时",
		"en-US": "Gateway Live",
		"zh-TW": "閘道即時",
		"ja":    "ゲートウェイ同期",
		"ko":    "게이트웨이 동기화",
		"es":    "Pasarela en vivo",
		"pt-BR": "Gateway em tempo real",
		"id":    "Data terkini gateway",
		"vi":    "Trực tiếp từ cổng",
	}

	msgRateLimited = model.LocalizedMessage{
		"zh-CN": "请求触发限流 (429)",
		"en-US": "Rate limited (429)",
		"zh-TW": "流量限制（429）",
		"ja":    "レート制限（429）",
		"ko":    "요청 제한(429)",
		"es":    "Límite de solicitudes (429)",
		"pt-BR": "Limite de solicitações (429)",
		"id":    "Permintaan dibatasi (429)",
		"vi":    "Giới hạn yêu cầu (429)",
	}
	msgContextOverflow = model.LocalizedMessage{
		"zh-CN": "输入超出模型上下文物理上限",
		"en-US": "Input exceeds model context limit",
		"zh-TW": "輸入超出模型上下文上限",
		"ja":    "入力がモデルのコンテキスト上限を超えています",
		"ko":    "입력이 모델 컨텍스트 제한을 초과했습니다",
		"es":    "La entrada supera el límite de contexto del modelo",
		"pt-BR": "A entrada excede o limite de contexto do modelo",
		"id":    "Input melebihi batas konteks model",
		"vi":    "Đầu vào vượt giới hạn ngữ cảnh của mô hình",
	}
	msgQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "当前账号配额已耗尽",
		"en-US": "Current account quota exhausted",
		"zh-TW": "目前帳號額度已用盡",
		"ja":    "現在のアカウントのクォータを使い切りました",
		"ko":    "현재 계정의 할당량이 소진되었습니다",
		"es":    "La cuenta actual agotó su cuota",
		"pt-BR": "A cota da conta atual se esgotou",
		"id":    "Kuota akun saat ini habis",
		"vi":    "Tài khoản hiện tại đã hết hạn mức",
	}
	msgAuthError = model.LocalizedMessage{
		"zh-CN": "上游鉴权失败，请检查账号凭据",
		"en-US": "Upstream authentication failed, check credentials",
		"zh-TW": "上游驗證失敗，請檢查帳號憑證",
		"ja":    "上流の認証に失敗しました。認証情報を確認してください",
		"ko":    "업스트림 인증에 실패했습니다. 인증 정보를 확인해 주세요",
		"es":    "Error de autenticación del servidor de origen; revisa las credenciales",
		"pt-BR": "Falha na autenticação do servidor de origem; verifique as credenciais",
		"id":    "Autentikasi server hulu gagal; periksa kredensial",
		"vi":    "Xác thực máy chủ thượng nguồn thất bại; hãy kiểm tra thông tin xác thực",
	}
	msgUpstreamUnavailable = model.LocalizedMessage{
		"zh-CN": "上游服务暂时过载或不可用",
		"en-US": "Upstream service overloaded or unavailable",
		"zh-TW": "上游服務暫時過載或無法使用",
		"ja":    "上流サービスが過負荷または利用できません",
		"ko":    "업스트림 서비스가 과부하 상태이거나 사용할 수 없습니다",
		"es":    "El servicio de origen está saturado o no está disponible",
		"pt-BR": "O serviço de origem está sobrecarregado ou indisponível",
		"id":    "Layanan hulu kelebihan beban atau tidak tersedia",
		"vi":    "Dịch vụ thượng nguồn quá tải hoặc không khả dụng",
	}
	msgNetworkError = model.LocalizedMessage{
		"zh-CN": "上游网络连接或响应超时",
		"en-US": "Upstream network error or response timeout",
		"zh-TW": "上游網路連線錯誤或回應逾時",
		"ja":    "上流のネットワークエラーまたは応答タイムアウトです",
		"ko":    "업스트림 네트워크 오류 또는 응답 시간 초과입니다",
		"es":    "Error de red o tiempo de espera agotado en el servidor de origen",
		"pt-BR": "Erro de rede ou tempo de resposta excedido no servidor de origem",
		"id":    "Kesalahan jaringan atau waktu respons server hulu habis",
		"vi":    "Lỗi mạng hoặc hết thời gian chờ phản hồi từ thượng nguồn",
	}
	msgRequestCanceled = model.LocalizedMessage{
		"zh-CN": "当前请求已被取消",
		"en-US": "Request canceled",
		"zh-TW": "目前請求已取消",
		"ja":    "リクエストをキャンセルしました",
		"ko":    "요청이 취소되었습니다",
		"es":    "Solicitud cancelada",
		"pt-BR": "Solicitação cancelada",
		"id":    "Permintaan dibatalkan",
		"vi":    "Yêu cầu đã bị hủy",
	}
	msgRequestErrorCode = model.LocalizedMessage{
		"zh-CN": "请求异常 (%d)",
		"en-US": "Request error (%d)",
		"zh-TW": "請求異常（%d）",
		"ja":    "リクエストエラー（%d）",
		"ko":    "요청 오류(%d)",
		"es":    "Error de solicitud (%d)",
		"pt-BR": "Erro de solicitação (%d)",
		"id":    "Kesalahan permintaan (%d)",
		"vi":    "Lỗi yêu cầu (%d)",
	}

	msgSubagent = model.LocalizedMessage{
		"zh-CN": "子代理",
		"en-US": "Subagent",
		"zh-TW": "子代理",
		"ja":    "サブエージェント",
		"ko":    "하위 에이전트",
		"es":    "Subagente",
		"pt-BR": "Subagente",
		"id":    "Subagen",
		"vi":    "Tác nhân phụ",
	}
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
	}
	msgSubagentDone = model.LocalizedMessage{
		"zh-CN": "待命 / 已完成",
		"en-US": "Standby / Done",
		"zh-TW": "待命 / 完成",
		"ja":    "待機 / 完了",
		"ko":    "대기 / 완료",
		"es":    "En espera / Listo",
		"pt-BR": "Em espera / Concluído",
		"id":    "Siaga / Selesai",
		"vi":    "Chờ / Xong",
	}

	msgSubagentRateLimited = model.LocalizedMessage{
		"zh-CN": "限流 (429)",
		"en-US": "Rate Limited (429)",
		"zh-TW": "流量限制（429）",
		"ja":    "レート制限（429）",
		"ko":    "요청 제한(429)",
		"es":    "Límite de solicitudes (429)",
		"pt-BR": "Limite de solicitações (429)",
		"id":    "Permintaan dibatasi (429)",
		"vi":    "Giới hạn yêu cầu (429)",
	}
	msgSubagentQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "配额耗尽",
		"en-US": "Quota Exhausted",
		"zh-TW": "額度用盡",
		"ja":    "クォータ消尽",
		"ko":    "할당량 소진",
		"es":    "Cuota agotada",
		"pt-BR": "Cota esgotada",
		"id":    "Kuota habis",
		"vi":    "Hết hạn mức",
	}
	msgSubagentContextOverflow = model.LocalizedMessage{
		"zh-CN": "上下文超限",
		"en-US": "Context Limit",
		"zh-TW": "上下文超限",
		"ja":    "コンテキスト上限",
		"ko":    "컨텍스트 한도 초과",
		"es":    "Límite de contexto",
		"pt-BR": "Limite de contexto",
		"id":    "Batas konteks",
		"vi":    "Vượt ngữ cảnh",
	}
	msgSubagentAuthError = model.LocalizedMessage{
		"zh-CN": "鉴权失败",
		"en-US": "Auth Failed",
		"zh-TW": "驗證失敗",
		"ja":    "認証失敗",
		"ko":    "인증 실패",
		"es":    "Error de autenticación",
		"pt-BR": "Falha na autenticação",
		"id":    "Autentikasi gagal",
		"vi":    "Lỗi xác thực",
	}
	msgSubagentUpstreamBusy = model.LocalizedMessage{
		"zh-CN": "上游繁忙",
		"en-US": "Upstream Busy",
		"zh-TW": "上游忙碌",
		"ja":    "上流サービス混雑",
		"ko":    "상위 서비스 혼잡",
		"es":    "Servidor saturado",
		"pt-BR": "Servidor sobrecarregado",
		"id":    "Server sibuk",
		"vi":    "Máy chủ bận",
	}
	msgSubagentNetworkError = model.LocalizedMessage{
		"zh-CN": "网络中断",
		"en-US": "Network Error",
		"zh-TW": "網路錯誤",
		"ja":    "ネットワークエラー",
		"ko":    "네트워크 오류",
		"es":    "Error de red",
		"pt-BR": "Erro de rede",
		"id":    "Kesalahan jaringan",
		"vi":    "Lỗi mạng",
	}
	msgSubagentCanceled = model.LocalizedMessage{
		"zh-CN": "已取消",
		"en-US": "Canceled",
		"zh-TW": "已取消",
		"ja":    "キャンセル済み",
		"ko":    "취소됨",
		"es":    "Cancelado",
		"pt-BR": "Cancelado",
		"id":    "Dibatalkan",
		"vi":    "Đã hủy",
	}
	msgSubagentRequestError = model.LocalizedMessage{
		"zh-CN": "请求异常",
		"en-US": "Request Error",
		"zh-TW": "請求異常",
		"ja":    "リクエストエラー",
		"ko":    "요청 오류",
		"es":    "Error de solicitud",
		"pt-BR": "Erro de solicitação",
		"id":    "Kesalahan permintaan",
		"vi":    "Lỗi yêu cầu",
	}
	msgSubagentRunError = model.LocalizedMessage{
		"zh-CN": "运行异常",
		"en-US": "Run Error",
		"zh-TW": "執行異常",
		"ja":    "実行エラー",
		"ko":    "실행 오류",
		"es":    "Error de ejecución",
		"pt-BR": "Erro de execução",
		"id":    "Kesalahan eksekusi",
		"vi":    "Lỗi thực thi",
	}
)
