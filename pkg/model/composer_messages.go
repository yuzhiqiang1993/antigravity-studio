package model

// 宿主桥接和提示词请求对相同的无效输入返回一致的本地化消息。
var (
	InvalidConversationIDMessage = LocalizedMessage{
		"zh-CN": "会话 ID 格式非法",
		"en-US": "Invalid conversation ID",
		"zh-TW": "對話 ID 格式無效",
		"ja":    "セッション ID の形式が無効です",
		"ko":    "세션 ID 형식이 올바르지 않습니다",
		"es":    "ID de conversación no válido",
		"pt-BR": "ID de conversa inválido",
		"id":    "ID percakapan tidak valid",
		"vi":    "ID cuộc trò chuyện không hợp lệ",
		"ru":    "Некорректный ID разговора",
	}
	OptimizeModelMismatchMessage = LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
		"zh-TW": "請求的模型與已儲存的提示詞最佳化模型不一致，請重新整理後重試",
		"ja":    "リクエストしたモデルが保存済みの最適化モデルと異なります。更新して再試行してください",
		"ko":    "요청한 모델이 저장된 최적화 모델과 다릅니다. 새로고침한 후 다시 시도해 주세요",
		"es":    "El modelo solicitado no coincide con el modelo de optimización guardado; actualiza y vuelve a intentarlo",
		"pt-BR": "O modelo solicitado difere do modelo de otimização salvo; atualize e tente novamente",
		"id":    "Model yang diminta berbeda dari model optimasi tersimpan; perbarui, lalu coba lagi",
		"vi":    "Mô hình được yêu cầu khác với mô hình tối ưu đã lưu; hãy làm mới rồi thử lại",
		"ru":    "Запрошенная модель отличается от сохранённой модели оптимизации; обновите данные и повторите попытку",
	}
)
