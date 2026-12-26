package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgUnsupportedBridgeAction = model.LocalizedMessage{
		"zh-CN": "不支持的 Bridge 操作 %q",
		"en-US": "Unsupported bridge action %q",
		"zh-TW": "不支援的 Bridge 操作 %q",
		"ja":    "未対応の Bridge 操作 %q",
		"ko":    "지원하지 않는 Bridge 작업 %q",
	}
	msgInvalidConversationID = model.LocalizedMessage{
		"zh-CN": "会话 ID 格式非法",
		"en-US": "Invalid conversation ID",
		"zh-TW": "對話 ID 格式無效",
		"ja":    "セッション ID の形式が無効です",
		"ko":    "세션 ID 형식이 올바르지 않습니다",
	}
	msgOptimizeModelMismatch = model.LocalizedMessage{
		"zh-CN": "请求的模型与设置中的提示词优化模型不一致，请刷新后重试",
		"en-US": "The requested model differs from the saved optimization model; refresh and retry",
		"zh-TW": "請求的模型與已儲存的提示詞最佳化模型不一致，請重新整理後重試",
		"ja":    "リクエストしたモデルが保存済みの最適化モデルと異なります。更新して再試行してください",
		"ko":    "요청한 모델이 저장된 최적화 모델과 다릅니다. 새로고침한 후 다시 시도해 주세요",
	}
	msgConfigStoreNotReady = model.LocalizedMessage{
		"zh-CN": "配置存储未初始化",
		"en-US": "Configuration store is not initialized",
		"zh-TW": "設定儲存區尚未初始化",
		"ja":    "設定ストアが初期化されていません",
		"ko":    "설정 저장소가 초기화되지 않았습니다",
	}

	msgNewChat = model.LocalizedMessage{
		"zh-CN": "新会话",
		"en-US": "New Chat",
		"zh-TW": "新對話",
		"ja":    "新しいチャット",
		"ko":    "새 채팅",
	}
	msgLiveSync = model.LocalizedMessage{
		"zh-CN": "实时同步",
		"en-US": "Live Sync",
		"zh-TW": "即時同步",
		"ja":    "リアルタイム同期",
		"ko":    "실시간 동기화",
	}
	msgLocalHistory = model.LocalizedMessage{
		"zh-CN": "本地记录",
		"en-US": "Local History",
		"zh-TW": "本機紀錄",
		"ja":    "ローカル履歴",
		"ko":    "로컬 기록",
	}
	msgLocalEstimate = model.LocalizedMessage{
		"zh-CN": "本地估算",
		"en-US": "Local Estimate",
		"zh-TW": "本機估算",
		"ja":    "ローカル推定",
		"ko":    "로컬 추정",
	}
	msgGatewayLive = model.LocalizedMessage{
		"zh-CN": "网关实时",
		"en-US": "Gateway Live",
		"zh-TW": "閘道即時",
		"ja":    "ゲートウェイ同期",
		"ko":    "게이트웨이 동기화",
	}

	msgRateLimited = model.LocalizedMessage{
		"zh-CN": "请求触发限流 (429)",
		"en-US": "Rate limited (429)",
		"zh-TW": "流量限制（429）",
		"ja":    "レート制限（429）",
		"ko":    "요청 제한(429)",
	}
	msgContextOverflow = model.LocalizedMessage{
		"zh-CN": "输入超出模型上下文物理上限",
		"en-US": "Input exceeds model context limit",
		"zh-TW": "輸入超出模型上下文上限",
		"ja":    "入力がモデルのコンテキスト上限を超えています",
		"ko":    "입력이 모델 컨텍스트 제한을 초과했습니다",
	}
	msgQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "当前账号配额已耗尽",
		"en-US": "Current account quota exhausted",
		"zh-TW": "目前帳號額度已用盡",
		"ja":    "現在のアカウントのクォータを使い切りました",
		"ko":    "현재 계정의 할당량이 소진되었습니다",
	}
	msgAuthError = model.LocalizedMessage{
		"zh-CN": "上游鉴权失败，请检查账号凭据",
		"en-US": "Upstream authentication failed, check credentials",
		"zh-TW": "上游驗證失敗，請檢查帳號憑證",
		"ja":    "上流の認証に失敗しました。認証情報を確認してください",
		"ko":    "업스트림 인증에 실패했습니다. 인증 정보를 확인해 주세요",
	}
	msgUpstreamUnavailable = model.LocalizedMessage{
		"zh-CN": "上游服务暂时过载或不可用",
		"en-US": "Upstream service overloaded or unavailable",
		"zh-TW": "上游服務暫時過載或無法使用",
		"ja":    "上流サービスが過負荷または利用できません",
		"ko":    "업스트림 서비스가 과부하 상태이거나 사용할 수 없습니다",
	}
	msgNetworkError = model.LocalizedMessage{
		"zh-CN": "上游网络连接或响应超时",
		"en-US": "Upstream network error or response timeout",
		"zh-TW": "上游網路連線錯誤或回應逾時",
		"ja":    "上流のネットワークエラーまたは応答タイムアウトです",
		"ko":    "업스트림 네트워크 오류 또는 응답 시간 초과입니다",
	}
	msgRequestCanceled = model.LocalizedMessage{
		"zh-CN": "当前请求已被取消",
		"en-US": "Request canceled",
		"zh-TW": "目前請求已取消",
		"ja":    "リクエストをキャンセルしました",
		"ko":    "요청이 취소되었습니다",
	}
	msgRequestErrorCode = model.LocalizedMessage{
		"zh-CN": "请求异常 (%d)",
		"en-US": "Request error (%d)",
		"zh-TW": "請求異常（%d）",
		"ja":    "リクエストエラー（%d）",
		"ko":    "요청 오류(%d)",
	}

	msgSubagent = model.LocalizedMessage{
		"zh-CN": "子代理",
		"en-US": "Subagent",
		"zh-TW": "子代理",
		"ja":    "サブエージェント",
		"ko":    "하위 에이전트",
	}
	msgSubagentRunning = model.LocalizedMessage{
		"zh-CN": "运行中",
		"en-US": "Running",
		"zh-TW": "執行中",
		"ja":    "実行中",
		"ko":    "실행 중",
	}
	msgSubagentWaiting = model.LocalizedMessage{
		"zh-CN": "等待响应",
		"en-US": "Waiting",
		"zh-TW": "等待回應",
		"ja":    "応答待ち",
		"ko":    "응답 대기",
	}
	msgSubagentTerminated = model.LocalizedMessage{
		"zh-CN": "已终止",
		"en-US": "Terminated",
		"zh-TW": "已終止",
		"ja":    "終了",
		"ko":    "종료됨",
	}
	msgSubagentDone = model.LocalizedMessage{
		"zh-CN": "待命 / 已完成",
		"en-US": "Standby / Done",
		"zh-TW": "待命 / 完成",
		"ja":    "待機 / 完了",
		"ko":    "대기 / 완료",
	}

	msgSubagentRateLimited = model.LocalizedMessage{
		"zh-CN": "限流 (429)",
		"en-US": "Rate Limited (429)",
		"zh-TW": "流量限制（429）",
		"ja":    "レート制限（429）",
		"ko":    "요청 제한(429)",
	}
	msgSubagentQuotaExhausted = model.LocalizedMessage{
		"zh-CN": "配额耗尽",
		"en-US": "Quota Exhausted",
		"zh-TW": "額度用盡",
		"ja":    "クォータ消尽",
		"ko":    "할당량 소진",
	}
	msgSubagentContextOverflow = model.LocalizedMessage{
		"zh-CN": "上下文超限",
		"en-US": "Context Limit",
		"zh-TW": "上下文超限",
		"ja":    "コンテキスト上限",
		"ko":    "컨텍스트 한도 초과",
	}
	msgSubagentAuthError = model.LocalizedMessage{
		"zh-CN": "鉴权失败",
		"en-US": "Auth Failed",
		"zh-TW": "驗證失敗",
		"ja":    "認証失敗",
		"ko":    "인증 실패",
	}
	msgSubagentUpstreamBusy = model.LocalizedMessage{
		"zh-CN": "上游繁忙",
		"en-US": "Upstream Busy",
		"zh-TW": "上游忙碌",
		"ja":    "上流サービス混雑",
		"ko":    "상위 서비스 혼잡",
	}
	msgSubagentNetworkError = model.LocalizedMessage{
		"zh-CN": "网络中断",
		"en-US": "Network Error",
		"zh-TW": "網路錯誤",
		"ja":    "ネットワークエラー",
		"ko":    "네트워크 오류",
	}
	msgSubagentCanceled = model.LocalizedMessage{
		"zh-CN": "已取消",
		"en-US": "Canceled",
		"zh-TW": "已取消",
		"ja":    "キャンセル済み",
		"ko":    "취소됨",
	}
	msgSubagentRequestError = model.LocalizedMessage{
		"zh-CN": "请求异常",
		"en-US": "Request Error",
		"zh-TW": "請求異常",
		"ja":    "リクエストエラー",
		"ko":    "요청 오류",
	}
	msgSubagentRunError = model.LocalizedMessage{
		"zh-CN": "运行异常",
		"en-US": "Run Error",
		"zh-TW": "執行異常",
		"ja":    "実行エラー",
		"ko":    "실행 오류",
	}

	msgFileActionsDisabled = model.LocalizedMessage{
		"zh-CN": "聊天文件快捷菜单已关闭",
		"en-US": "Chat file actions are disabled",
		"zh-TW": "聊天檔案快捷選單已關閉",
		"ja":    "チャットのファイル操作は無効です",
		"ko":    "채팅 파일 작업이 비활성화되어 있습니다",
	}
	msgInvalidFilePath = model.LocalizedMessage{
		"zh-CN": "无效的本地文件路径",
		"en-US": "Invalid local file path",
		"zh-TW": "無效的本機檔案路徑",
		"ja":    "ローカルファイルのパスが無効です",
		"ko":    "로컬 파일 경로가 올바르지 않습니다",
	}
	msgFolder = model.LocalizedMessage{
		"zh-CN": "文件夹",
		"en-US": "Folder",
		"zh-TW": "資料夾",
		"ja":    "フォルダー",
		"ko":    "폴더",
	}
	msgFileExplorer = model.LocalizedMessage{
		"zh-CN": "文件资源管理器",
		"en-US": "File Explorer",
		"zh-TW": "檔案總管",
		"ja":    "エクスプローラー",
		"ko":    "파일 탐색기",
	}
	msgFileManager = model.LocalizedMessage{
		"zh-CN": "文件管理器",
		"en-US": "File Manager",
		"zh-TW": "檔案管理員",
		"ja":    "ファイルマネージャー",
		"ko":    "파일 관리자",
	}
	msgOpenExecutableManually = model.LocalizedMessage{
		"zh-CN": "安全保护：可执行文件请通过文件管理器手动打开",
		"en-US": "Protected: open executable files manually from your file manager",
		"zh-TW": "安全保護：請透過檔案管理員手動開啟可執行檔",
		"ja":    "安全のため、実行ファイルはファイルマネージャーから手動で開いてください",
		"ko":    "보안을 위해 실행 파일은 파일 관리자에서 직접 열어 주세요",
	}
	msgNoFilesToCopy = model.LocalizedMessage{
		"zh-CN": "没有可复制的本地文件",
		"en-US": "No valid local files to copy",
		"zh-TW": "沒有可複製的本機檔案",
		"ja":    "コピーできる有効なローカルファイルがありません",
		"ko":    "복사할 수 있는 유효한 로컬 파일이 없습니다",
	}
	msgCopyFilesFailed = model.LocalizedMessage{
		"zh-CN": "批量复制文件失败: %s",
		"en-US": "Failed to copy files: %s",
		"zh-TW": "批次複製檔案失敗：%s",
		"ja":    "ファイルのコピーに失敗しました: %s",
		"ko":    "파일 복사에 실패했습니다: %s",
	}
	msgFilesCopied = model.PluralMessage{
		"zh-CN": {Other: "已复制 %d 个文件，可直接粘贴"},
		"en-US": {One: "Copied %d file to clipboard", Other: "Copied %d files to clipboard"},
		"zh-TW": {Other: "已複製 %d 個檔案，可直接貼上"},
		"ja":    {Other: "%d 個のファイルをクリップボードにコピーしました"},
		"ko":    {Other: "파일 %d개를 클립보드에 복사했습니다"},
	}
	msgCopyPathFailed = model.LocalizedMessage{
		"zh-CN": "复制路径失败: %s",
		"en-US": "Failed to copy path: %s",
		"zh-TW": "複製路徑失敗：%s",
		"ja":    "パスのコピーに失敗しました: %s",
		"ko":    "경로 복사에 실패했습니다: %s",
	}
	msgPathCopied = model.LocalizedMessage{
		"zh-CN": "已复制路径",
		"en-US": "Copied path",
		"zh-TW": "已複製路徑",
		"ja":    "パスをコピーしました",
		"ko":    "경로를 복사했습니다",
	}
	msgFileNotFound = model.LocalizedMessage{
		"zh-CN": "找不到本地文件: %s",
		"en-US": "File not found: %s",
		"zh-TW": "找不到本機檔案：%s",
		"ja":    "ファイルが見つかりません: %s",
		"ko":    "파일을 찾을 수 없습니다: %s",
	}
	msgUnsupportedFileAction = model.LocalizedMessage{
		"zh-CN": "不支持的文件操作: %s",
		"en-US": "Unsupported file action: %s",
		"zh-TW": "不支援的檔案操作：%s",
		"ja":    "未対応のファイル操作: %s",
		"ko":    "지원하지 않는 파일 작업: %s",
	}

	msgRevealFailed = model.LocalizedMessage{
		"zh-CN": "打开文件管理器失败: %s",
		"en-US": "Failed to reveal file: %s",
		"zh-TW": "開啟檔案管理員失敗：%s",
		"ja":    "ファイルの場所を表示できませんでした: %s",
		"ko":    "파일 위치 표시에 실패했습니다: %s",
	}
	msgFileRevealed = model.LocalizedMessage{
		"zh-CN": "已在%s中显示",
		"en-US": "Revealed in %s",
		"zh-TW": "已在%s中顯示",
		"ja":    "%s に表示しました",
		"ko":    "%s에서 표시했습니다",
	}
	msgExecutionBlocked = model.LocalizedMessage{
		"zh-CN": "出于安全考虑已拦截直接运行",
		"en-US": "Blocked direct execution for safety",
		"zh-TW": "基於安全考量，已封鎖直接執行",
		"ja":    "安全のため直接実行をブロックしました",
		"ko":    "안전을 위해 직접 실행을 차단했습니다",
	}
	msgRevealedInstead = model.LocalizedMessage{
		"zh-CN": "安全保护：未直接运行，已在%s中定位",
		"en-US": "Safety guard: revealed in %s instead of executing",
		"zh-TW": "基於安全考量，未直接執行，已在%s中顯示",
		"ja":    "安全のため実行せず、%s に表示しました",
		"ko":    "보안을 위해 실행하지 않고 %s에서 표시했습니다",
	}
	msgAppNotAllowed = model.LocalizedMessage{
		"zh-CN": "所选打开方式不在本机关联应用列表中",
		"en-US": "Selected app is not an authorized handler for this file",
		"zh-TW": "所選應用程式未與此檔案類型建立關聯",
		"ja":    "選択したアプリは、このファイルの関連付けアプリではありません",
		"ko":    "선택한 앱은 이 파일에 허용된 연결 프로그램이 아닙니다",
	}
	msgOpenFailed = model.LocalizedMessage{
		"zh-CN": "打开失败: %s",
		"en-US": "Failed to open: %s",
		"zh-TW": "開啟失敗：%s",
		"ja":    "開けませんでした: %s",
		"ko":    "열기에 실패했습니다: %s",
	}
	msgOpenedInApp = model.LocalizedMessage{
		"zh-CN": "已在 %s 中打开",
		"en-US": "Opened in %s",
		"zh-TW": "已在 %s 中開啟",
		"ja":    "%s で開きました",
		"ko":    "%s에서 열었습니다",
	}
	msgOpenFileFailed = model.LocalizedMessage{
		"zh-CN": "打开文件失败: %s",
		"en-US": "Failed to open file: %s",
		"zh-TW": "開啟檔案失敗：%s",
		"ja":    "ファイルを開けませんでした: %s",
		"ko":    "파일 열기에 실패했습니다: %s",
	}
	msgFileOpened = model.LocalizedMessage{
		"zh-CN": "已打开: %s",
		"en-US": "Opened: %s",
		"zh-TW": "已開啟：%s",
		"ja":    "開きました: %s",
		"ko":    "열었습니다: %s",
	}
	msgCopyFileFailed = model.LocalizedMessage{
		"zh-CN": "复制文件失败: %s",
		"en-US": "Failed to copy file: %s",
		"zh-TW": "複製檔案失敗：%s",
		"ja":    "ファイルのコピーに失敗しました: %s",
		"ko":    "파일 복사에 실패했습니다: %s",
	}
	msgFileCopied = model.LocalizedMessage{
		"zh-CN": "已复制文件，可直接粘贴",
		"en-US": "Copied file to clipboard",
		"zh-TW": "已複製檔案，可直接貼上",
		"ja":    "ファイルをクリップボードにコピーしました",
		"ko":    "파일을 클립보드에 복사했습니다",
	}
	msgReadContentFailed = model.LocalizedMessage{
		"zh-CN": "读取文件内容失败: %s",
		"en-US": "Failed to read file: %s",
		"zh-TW": "讀取檔案內容失敗：%s",
		"ja":    "ファイルの読み取りに失敗しました: %s",
		"ko":    "파일 읽기에 실패했습니다: %s",
	}
	msgCopyContentFailed = model.LocalizedMessage{
		"zh-CN": "复制文件内容失败: %s",
		"en-US": "Failed to copy content: %s",
		"zh-TW": "複製檔案內容失敗：%s",
		"ja":    "内容のコピーに失敗しました: %s",
		"ko":    "내용 복사에 실패했습니다: %s",
	}
	msgContentCopied = model.LocalizedMessage{
		"zh-CN": "已复制文件内容",
		"en-US": "Copied file content",
		"zh-TW": "已複製檔案內容",
		"ja":    "ファイルの内容をコピーしました",
		"ko":    "파일 내용을 복사했습니다",
	}

	msgSaveAs = model.LocalizedMessage{
		"zh-CN": "另存为...",
		"en-US": "Save As...",
		"zh-TW": "另存新檔...",
		"ja":    "名前を付けて保存...",
		"ko":    "다른 이름으로 저장...",
	}
	msgSaveAsBusy = model.LocalizedMessage{
		"zh-CN": "已有另存为窗口正在打开",
		"en-US": "A Save As dialog is already open",
		"zh-TW": "「另存新檔」視窗已開啟",
		"ja":    "「名前を付けて保存」ダイアログは既に開いています",
		"ko":    "다른 이름으로 저장 대화 상자가 이미 열려 있습니다",
	}
	msgSaveAsFailed = model.LocalizedMessage{
		"zh-CN": "另存为失败: %s",
		"en-US": "Save As failed: %s",
		"zh-TW": "另存新檔失敗：%s",
		"ja":    "名前を付けて保存できませんでした: %s",
		"ko":    "다른 이름으로 저장하지 못했습니다: %s",
	}
	msgSaveAsCanceled = model.LocalizedMessage{
		"zh-CN": "已取消另存为",
		"en-US": "Save As cancelled",
		"zh-TW": "已取消另存新檔",
		"ja":    "名前を付けて保存をキャンセルしました",
		"ko":    "다른 이름으로 저장을 취소했습니다",
	}
	msgSameDestination = model.LocalizedMessage{
		"zh-CN": "目标与原文件相同，无需重复保存",
		"en-US": "Destination matches source file",
		"zh-TW": "目標與原始檔案相同，無須重複儲存",
		"ja":    "保存先が元のファイルと同じです",
		"ko":    "대상이 원본 파일과 같습니다",
	}
	msgSaveFileFailed = model.LocalizedMessage{
		"zh-CN": "保存文件失败: %s",
		"en-US": "Failed to save file: %s",
		"zh-TW": "儲存檔案失敗：%s",
		"ja":    "ファイルの保存に失敗しました: %s",
		"ko":    "파일 저장에 실패했습니다: %s",
	}
	msgSavedAs = model.LocalizedMessage{
		"zh-CN": "已另存为: %s",
		"en-US": "Saved as: %s",
		"zh-TW": "已另存為：%s",
		"ja":    "名前を付けて保存しました: %s",
		"ko":    "다른 이름으로 저장했습니다: %s",
	}
)
