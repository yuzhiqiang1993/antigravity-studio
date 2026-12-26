package assistance

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgHostCredentialsExpired = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，当前宿主账号凭据失效，请重新登录。",
		"en-US": "Relay is off and the host account credentials expired; sign in again.",
		"zh-TW": "帳號調度已關閉，目前宿主帳號憑證已失效，請重新登入。",
		"ja":    "アカウントルーティングが無効で、ホストアカウントの認証情報が期限切れです。再度ログインしてください。",
		"ko":    "계정 라우팅이 꺼져 있으며 호스트 계정의 인증 정보가 만료되었습니다. 다시 로그인해 주세요.",
	}
	msgHostAccountUnavailable = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭，宿主账号 %s 未录入或不可用，请同步账号或开启调度。",
		"en-US": "Relay is off and host account %s is missing or unavailable; sync it or enable relay.",
		"zh-TW": "帳號調度已關閉，宿主帳號 %s 尚未加入或無法使用，請同步帳號或啟用調度。",
		"ja":    "アカウントルーティングが無効で、ホストアカウント %s が未登録か利用できません。アカウントを同期するか、ルーティングを有効にしてください。",
		"ko":    "계정 라우팅이 꺼져 있습니다. 호스트 계정 %s 정보가 없거나 사용할 수 없습니다. 계정을 동기화하거나 라우팅을 켜 주세요.",
	}
	msgHostNotSignedIn = model.LocalizedMessage{
		"zh-CN": "账号调度已关闭且宿主未登录账号，请先登录或开启调度。",
		"en-US": "Relay is off and no host account is signed in; sign in or enable relay.",
		"zh-TW": "帳號調度已關閉，且宿主尚未登入帳號，請先登入或啟用調度。",
		"ja":    "アカウントルーティングが無効で、ホストにログイン中のアカウントがありません。ログインするか、ルーティングを有効にしてください。",
		"ko":    "계정 라우팅이 꺼져 있으며 호스트에 로그인된 계정이 없습니다. 로그인하거나 라우팅을 켜 주세요.",
	}
	msgAccountRefreshFailed = model.LocalizedMessage{
		"zh-CN": "调度账号凭据已过期且续期失败，请重新登录。",
		"en-US": "Selected account credentials expired and refresh failed; sign in again.",
		"zh-TW": "所選帳號憑證已過期，且更新失敗，請重新登入。",
		"ja":    "選択したアカウントの認証情報が期限切れで、更新に失敗しました。再度ログインしてください。",
		"ko":    "선택한 계정의 인증 정보가 만료되었으며 갱신에 실패했습니다. 다시 로그인해 주세요.",
	}
	msgModelUnsupported = model.LocalizedMessage{
		"zh-CN": "账号池内没有支持 %s 的账号，请切换模型或改用 BYOK。",
		"en-US": "No account in the pool supports %s; switch models or use BYOK.",
		"zh-TW": "帳號池中沒有支援 %s 的帳號，請切換模型或改用 BYOK。",
		"ja":    "アカウントプールに %s 対応のアカウントがありません。モデルを切り替えるか、BYOK を使用してください。",
		"ko":    "계정 풀에 모델 %s 지원 계정이 없습니다. 모델을 전환하거나 BYOK를 사용해 주세요.",
	}
	msgQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "账号池内可用账号额度已耗尽，请等待重置或改用 BYOK。",
		"en-US": "All eligible accounts are out of quota; wait for reset or use BYOK.",
		"zh-TW": "帳號池中適用帳號的額度已用盡，請等待重設或改用 BYOK。",
		"ja":    "対象アカウントのクォータをすべて使い切りました。リセットを待つか、BYOK を使用してください。",
		"ko":    "사용 가능한 모든 계정의 할당량이 소진되었습니다. 초기화를 기다리거나 BYOK를 사용해 주세요.",
	}
	msgQuotaBelowThreshold = model.LocalizedMessage{
		"zh-CN": "账号池内可用账号额度均低于阈值，请检查或改用 BYOK。",
		"en-US": "All eligible accounts are below the quota threshold; check accounts or use BYOK.",
		"zh-TW": "帳號池中適用帳號的額度皆低於門檻，請檢查或改用 BYOK。",
		"ja":    "対象アカウントのクォータがすべてしきい値を下回っています。アカウントを確認するか、BYOK を使用してください。",
		"ko":    "사용 가능한 모든 계정의 할당량이 기준값보다 적습니다. 계정을 확인하거나 BYOK를 사용해 주세요.",
	}
	msgNoEligibleAccount = model.LocalizedMessage{
		"zh-CN": "账号池内暂无可用账号（已排除或冷却中），请检查或改用 BYOK。",
		"en-US": "No eligible account available (excluded or cooling down); check accounts or use BYOK.",
		"zh-TW": "帳號池中暫無可用帳號（已排除或冷卻中），請檢查或改用 BYOK。",
		"ja":    "利用可能なアカウントがありません（除外済みまたはクールダウン中）。アカウントを確認するか、BYOK を使用してください。",
		"ko":    "사용 가능한 계정이 없습니다(제외되었거나 재시도 대기 중). 계정을 확인하거나 BYOK를 사용해 주세요.",
	}

	msgBYOKModelUnlisted = model.LocalizedMessage{
		"zh-CN": "当前服务商列表中没有所选自定义模型 %q，请在「模型」页打开服务商 %q 并重新获取模型列表；若仍未列出，请改选其他模型",
		"en-US": "The selected BYOK model %q is not in the current provider list. Open provider %q in Models and fetch the model list again; if it is still missing, select another model",
		"zh-TW": "目前的供應商清單中沒有選取的 BYOK 模型 %q。請在「模型」頁開啟供應商 %q，重新取得模型清單；若仍未列出，請改選其他模型",
		"ja":    "選択した BYOK モデル %q が現在のプロバイダー一覧にありません。「モデル」でプロバイダー %q を開き、モデル一覧を再取得してください。それでも見つからない場合は別のモデルを選択してください",
		"ko":    "현재 제공업체 목록에 BYOK 모델 %q 항목이 없습니다. 모델 페이지의 제공업체 %q 설정에서 모델 목록을 다시 가져와 주세요. 그래도 없으면 다른 모델을 선택해 주세요",
	}
	msgNoDefaultTitleModel = model.LocalizedMessage{
		"zh-CN": "当前目录没有可用的默认轻量模型，请在设置或修改会话标题弹窗中手动选择会话标题提炼模型",
		"en-US": "No lightweight default is available; choose a session title model in Settings or the Rename Session dialog",
		"zh-TW": "目前目錄沒有可用的預設輕量模型，請在「設定」或「重新命名對話」對話框中手動選擇對話標題模型",
		"ja":    "利用可能な既定の軽量モデルがありません。「設定」または「セッション名を変更」でセッションタイトルモデルを選択してください",
		"ko":    "사용 가능한 기본 경량 모델이 없습니다. 설정 또는 세션 이름 변경 대화 상자에서 세션 제목 모델을 선택해 주세요",
	}
	msgNoDefaultPromptModel = model.LocalizedMessage{
		"zh-CN": "当前目录没有可用的默认轻量模型，请在客户端界面增强设置中选择提示词优化模型",
		"en-US": "No lightweight default is available; choose a prompt optimization model in Client UI Enhancements",
		"zh-TW": "目前目錄沒有可用的預設輕量模型，請在「用戶端介面增強」設定中選擇提示詞最佳化模型",
		"ja":    "利用可能な既定の軽量モデルがありません。「クライアント UI 拡張」でプロンプト最適化モデルを選択してください",
		"ko":    "사용 가능한 기본 경량 모델이 없습니다. 클라이언트 UI 개선 설정에서 프롬프트 최적화 모델을 선택해 주세요",
	}
	msgTitleModelUnavailable = model.LocalizedMessage{
		"zh-CN": "所选会话标题提炼模型 %q 已不可用，请重新选择",
		"en-US": "The selected session title model %q is no longer available; select another model",
		"zh-TW": "選取的對話標題模型 %q 已無法使用，請重新選擇",
		"ja":    "選択したセッションタイトルモデル %q は利用できなくなりました。別のモデルを選択してください",
		"ko":    "선택한 세션 제목 모델 %q 사용이 불가능합니다. 다른 모델을 선택해 주세요",
	}
	msgPromptModelUnavailable = model.LocalizedMessage{
		"zh-CN": "所选提示词优化模型 %q 已不可用，请重新选择",
		"en-US": "The selected optimization model %q is no longer available; select another model",
		"zh-TW": "選取的提示詞最佳化模型 %q 已無法使用，請重新選擇",
		"ja":    "選択した最適化モデル %q は利用できなくなりました。別のモデルを選択してください",
		"ko":    "선택한 최적화 모델 %q 사용이 불가능합니다. 다른 모델을 선택해 주세요",
	}
	msgInvalidConversationID = model.LocalizedMessage{
		"zh-CN": "会话 ID 格式非法",
		"en-US": "Invalid conversation ID",
		"zh-TW": "對話 ID 格式無效",
		"ja":    "セッション ID の形式が無効です",
		"ko":    "세션 ID 형식이 올바르지 않습니다",
	}
	msgPromptModelMismatch = model.LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
		"zh-TW": "請求的模型與已儲存的提示詞最佳化模型不一致，請重新整理後重試",
		"ja":    "リクエストしたモデルが保存済みの最適化モデルと異なります。更新して再試行してください",
		"ko":    "요청한 모델이 저장된 최적화 모델과 다릅니다. 새로고침한 후 다시 시도해 주세요",
	}
	msgPromptBusy = model.LocalizedMessage{
		"zh-CN": "当前提示词优化请求较多，请稍候重试",
		"en-US": "Too many prompt optimization requests in progress; try again shortly",
		"zh-TW": "目前提示詞最佳化請求過多，請稍後重試",
		"ja":    "プロンプト最適化リクエストが多すぎます。しばらくしてから再試行してください",
		"ko":    "진행 중인 프롬프트 최적화 요청이 너무 많습니다. 잠시 후 다시 시도해 주세요",
	}
	msgPromptCooldown = model.LocalizedMessage{
		"zh-CN": "操作过于频繁，请稍候再试",
		"en-US": "Please wait a moment before polishing again",
		"zh-TW": "操作過於頻繁，請稍後重試",
		"ja":    "少し待ってから再試行してください",
		"ko":    "요청이 너무 잦습니다. 잠시 후 다시 시도해 주세요",
	}

	msgRecentSessionSummary = model.LocalizedMessage{"zh-CN": "【近期会话摘要】", "en-US": "[Recent Session Summary]"}
	msgProjectRules         = model.LocalizedMessage{"zh-CN": "【项目规则摘要】", "en-US": "[Project Rules Excerpt]"}
	msgWorkspaceOverview    = model.LocalizedMessage{"zh-CN": "【工作区概况】", "en-US": "[Workspace Overview]"}
	msgWorkspaceProject     = model.LocalizedMessage{"zh-CN": "- 项目：%s", "en-US": "- Project: %s"}
	msgWorkspaceOS          = model.LocalizedMessage{"zh-CN": "- 系统：%s", "en-US": "- OS: %s"}
	msgWorkspaceStack       = model.LocalizedMessage{"zh-CN": "- 技术栈：%s", "en-US": "- Stack: %s"}
	msgWorkspaceBranch      = model.LocalizedMessage{"zh-CN": "- Git 分支：%s", "en-US": "- Git Branch: %s"}
	msgWorkspaceChanges     = model.LocalizedMessage{"zh-CN": "- 近期变更文件：%s", "en-US": "- Changed Files: %s"}
	msgWorkspaceTopLevel    = model.LocalizedMessage{"zh-CN": "- 顶层结构：%s", "en-US": "- Top-level: %s"}
)
