package auxiliary

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgPromptOptimization = model.LocalizedMessage{
		"zh-CN": "提示词优化",
		"en-US": "Prompt optimization",
		"zh-TW": "提示詞最佳化",
		"ja":    "プロンプト最適化",
		"ko":    "프롬프트 최적화",
	}
	msgMissingPromptModel = model.LocalizedMessage{
		"zh-CN": "请先选择提示词优化模型",
		"en-US": "Select a prompt optimization model first",
		"zh-TW": "請先選擇提示詞最佳化模型",
		"ja":    "先にプロンプト最適化モデルを選択してください",
		"ko":    "먼저 프롬프트 최적화 모델을 선택해 주세요",
	}
	msgSwitchPromptModel = model.LocalizedMessage{
		"zh-CN": "请更换提示词优化模型配置后重试",
		"en-US": "please switch the optimization model and retry",
		"zh-TW": "請更換提示詞最佳化模型後重試",
		"ja":    "最適化モデルを変更して再試行してください",
		"ko":    "최적화 모델을 변경한 후 다시 시도해 주세요",
	}
	msgEmptyPrompt = model.LocalizedMessage{
		"zh-CN": "待优化的提示词不能为空",
		"en-US": "Prompt to optimize cannot be empty",
		"zh-TW": "待最佳化的提示詞不可為空",
		"ja":    "最適化するプロンプトを入力してください",
		"ko":    "최적화할 프롬프트를 입력해 주세요",
	}
	msgPromptTooLong = model.LocalizedMessage{
		"zh-CN": "待优化的提示词过长（上限 24000 字符 / 32KB），请精简后重试",
		"en-US": "Prompt is too long to optimize (limit: 24,000 chars / 32KB); shorten it and retry",
		"zh-TW": "待最佳化的提示詞過長（上限 24,000 字元 / 32KB），請精簡後重試",
		"ja":    "プロンプトが長すぎます（上限: 24,000 文字 / 32KB）。短くして再試行してください",
		"ko":    "프롬프트가 너무 깁니다(제한: 24,000자 / 32KB). 줄인 후 다시 시도해 주세요",
	}
	msgInvalidOptimizedPrompt = model.LocalizedMessage{
		"zh-CN": "未能从模型响应中解析出有效优化提示词",
		"en-US": "Failed to parse an optimized prompt from model response",
		"zh-TW": "無法從模型回應解析出有效的最佳化提示詞",
		"ja":    "モデルの応答から有効な最適化プロンプトを解析できませんでした",
		"ko":    "모델 응답에서 유효한 최적화 프롬프트를 추출하지 못했습니다",
	}
	msgEmptyProxyPrompt = model.LocalizedMessage{
		"zh-CN": "本地代理响应中没有可用优化内容",
		"en-US": "Local proxy response has no usable optimization content",
		"zh-TW": "本機代理回應中沒有可用的最佳化內容",
		"ja":    "ローカルプロキシの応答に利用可能な最適化内容がありません",
		"ko":    "로컬 프록시 응답에 사용 가능한 최적화 내용이 없습니다",
	}
	msgInvalidProxyPrompt = model.LocalizedMessage{
		"zh-CN": "未能从本地代理响应中解析出有效优化提示词",
		"en-US": "Failed to parse an optimized prompt from local proxy response",
		"zh-TW": "無法從本機代理回應解析出有效的最佳化提示詞",
		"ja":    "ローカルプロキシの応答から有効な最適化プロンプトを解析できませんでした",
		"ko":    "로컬 프록시 응답에서 유효한 최적화 프롬프트를 추출하지 못했습니다",
	}

	msgTitleGeneration = model.LocalizedMessage{
		"zh-CN": "会话标题生成",
		"en-US": "Session title generation",
		"zh-TW": "對話標題產生",
		"ja":    "セッションタイトル生成",
		"ko":    "세션 제목 생성",
	}
	msgMissingTitleModel = model.LocalizedMessage{
		"zh-CN": "请先选择会话标题提炼模型",
		"en-US": "Select a session title model first",
		"zh-TW": "請先選擇對話標題模型",
		"ja":    "先にセッションタイトルモデルを選択してください",
		"ko":    "먼저 세션 제목 모델을 선택해 주세요",
	}
	msgSwitchTitleModel = model.LocalizedMessage{
		"zh-CN": "请更换会话标题提炼模型配置后重试",
		"en-US": "please switch the session title model and retry",
		"zh-TW": "請更換對話標題模型後重試",
		"ja":    "セッションタイトルモデルを変更して再試行してください",
		"ko":    "세션 제목 모델을 변경한 후 다시 시도해 주세요",
	}
	msgEmptyTitleConversation = model.LocalizedMessage{
		"zh-CN": "没有可用于生成标题的会话内容",
		"en-US": "No session content available for title generation",
		"zh-TW": "沒有可用來產生標題的對話內容",
		"ja":    "タイトル生成に利用できるセッション内容がありません",
		"ko":    "제목 생성에 사용할 세션 내용이 없습니다",
	}
	msgInvalidTitles = model.LocalizedMessage{
		"zh-CN": "未能从大模型响应中解析出有效标题",
		"en-US": "Failed to parse valid session titles from model response",
		"zh-TW": "無法從模型回應解析出有效的對話標題",
		"ja":    "モデルの応答から有効なセッションタイトルを解析できませんでした",
		"ko":    "모델 응답에서 유효한 세션 제목을 추출하지 못했습니다",
	}
	msgEmptyProxyTitles = model.LocalizedMessage{
		"zh-CN": "本地代理响应中没有可用的标题内容",
		"en-US": "Local proxy response has no usable title content",
		"zh-TW": "本機代理回應中沒有可用的標題內容",
		"ja":    "ローカルプロキシの応答に利用可能なタイトル内容がありません",
		"ko":    "로컬 프록시 응답에 사용 가능한 제목 내용이 없습니다",
	}
	msgInvalidProxyTitles = model.LocalizedMessage{
		"zh-CN": "未能从本地代理响应中解析出有效标题",
		"en-US": "Failed to parse valid session titles from local proxy response",
		"zh-TW": "無法從本機代理回應解析出有效的對話標題",
		"ja":    "ローカルプロキシの応答から有効なセッションタイトルを解析できませんでした",
		"ko":    "로컬 프록시 응답에서 유효한 세션 제목을 추출하지 못했습니다",
	}

	msgGatewayNotRunning = model.LocalizedMessage{
		"zh-CN": "本地代理网关未运行，无法调用模型 %s，请开启网关或%s",
		"en-US": "Local proxy gateway is not running, cannot call model %s; start the gateway or %s",
		"zh-TW": "本機代理閘道未啟動，無法呼叫模型 %s；請啟動閘道或%s",
		"ja":    "ローカルゲートウェイが停止中のため、モデル %s を呼び出せません。ゲートウェイを起動するか、%s",
		"ko":    "로컬 프록시 게이트웨이가 중지되어 모델 %s 호출에 실패했습니다. 게이트웨이를 시작하거나 %s",
	}
	msgModelCallFailed = model.LocalizedMessage{
		"zh-CN": "模型 %s 调用失败: %w，%s",
		"en-US": "Model %s call failed: %w; %s",
		"zh-TW": "模型 %s 呼叫失敗：%w；%s",
		"ja":    "モデル %s の呼び出しに失敗しました: %w; %s",
		"ko":    "모델 %s 호출에 실패했습니다: %w; %s",
	}
	msgActionTimeout = model.LocalizedMessage{
		"zh-CN": "%s超时（总上限 %d 秒），请检查网络连接或更换更快的 Flash 模型: %w",
		"en-US": "%s timed out (%ds limit); check your network or try a faster Flash model: %w",
		"zh-TW": "%s逾時（上限 %d 秒）；請檢查網路或改用更快的 Flash 模型：%w",
		"ja":    "%s がタイムアウトしました（上限 %d 秒）。ネットワークを確認するか、より高速な Flash モデルをお試しください: %w",
		"ko":    "%s 시간이 초과되었습니다(제한 %d초). 네트워크를 확인하거나 더 빠른 Flash 모델을 사용해 주세요: %w",
	}
	msgNoAccountOrQuota = model.LocalizedMessage{
		"zh-CN": "当前没有可用于模型 %s 的健康账号或可用配额，%s",
		"en-US": "No healthy account or quota available for model %s; %s",
		"zh-TW": "目前沒有適用於模型 %s 的正常帳號或可用額度；%s",
		"ja":    "モデル %s に利用できる正常なアカウントまたはクォータがありません。%s",
		"ko":    "모델 %s에 사용 가능한 정상 계정 또는 할당량이 없습니다. %s",
	}
	msgRequestFailed = model.LocalizedMessage{
		"zh-CN": "%s请求失败: %w",
		"en-US": "%s request failed: %w",
		"zh-TW": "%s請求失敗：%w",
		"ja":    "%s のリクエストに失敗しました: %w",
		"ko":    "%s 요청에 실패했습니다: %w",
	}
	msgProxyRequestFailed = model.LocalizedMessage{
		"zh-CN": "本地代理%s请求失败: %w",
		"en-US": "Local proxy %s request failed: %w",
		"zh-TW": "本機代理 %s 請求失敗：%w",
		"ja":    "ローカルプロキシの %s リクエストに失敗しました: %w",
		"ko":    "로컬 프록시 %s 요청에 실패했습니다: %w",
	}
	msgUpstreamHTTPError = model.LocalizedMessage{
		"zh-CN": "上游返回 HTTP %d: %s",
		"en-US": "Upstream returned HTTP %d: %s",
		"zh-TW": "上游傳回 HTTP %d：%s",
		"ja":    "上流が HTTP %d を返しました: %s",
		"ko":    "상위 서버에서 HTTP %d 응답을 반환했습니다: %s",
	}
	msgProxyHTTPError = model.LocalizedMessage{
		"zh-CN": "本地代理返回 HTTP %d: %s",
		"en-US": "Local proxy returned HTTP %d: %s",
		"zh-TW": "本機代理傳回 HTTP %d：%s",
		"ja":    "ローカルプロキシが HTTP %d を返しました: %s",
		"ko":    "로컬 프록시에서 HTTP %d 응답을 반환했습니다: %s",
	}
	msgResponseTooLarge = model.LocalizedMessage{
		"zh-CN": "%s响应超过 %d 字节上限",
		"en-US": "%s response exceeded %d bytes limit",
		"zh-TW": "%s回應超過 %d 位元組上限",
		"ja":    "%s の応答が上限の %d バイトを超えました",
		"ko":    "%s 응답이 %d바이트 제한을 초과했습니다",
	}
	msgProxyResponseTooLarge = model.LocalizedMessage{
		"zh-CN": "本地代理%s响应超过 %d 字节上限",
		"en-US": "Local proxy %s response exceeded %d bytes limit",
		"zh-TW": "本機代理 %s 回應超過 %d 位元組上限",
		"ja":    "ローカルプロキシの %s 応答が上限の %d バイトを超えました",
		"ko":    "로컬 프록시 %s 응답이 %d바이트 제한을 초과했습니다",
	}
)
