package hud

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgFileActionsDisabled = model.LocalizedMessage{
		"zh-CN": "聊天文件快捷菜单已关闭",
		"en-US": "Chat file actions are disabled",
		"zh-TW": "聊天檔案快捷選單已關閉",
		"ja":    "チャットのファイル操作は無効です",
		"ko":    "채팅 파일 작업이 비활성화되어 있습니다",
		"es":    "Las acciones de archivos del chat están desactivadas",
		"pt-BR": "As ações de arquivos da conversa estão desativadas",
		"id":    "Tindakan file chat dinonaktifkan",
		"vi":    "Thao tác tệp trong trò chuyện đã tắt",
	}
	msgInvalidFilePath = model.LocalizedMessage{
		"zh-CN": "无效的本地文件路径",
		"en-US": "Invalid local file path",
		"zh-TW": "無效的本機檔案路徑",
		"ja":    "ローカルファイルのパスが無効です",
		"ko":    "로컬 파일 경로가 올바르지 않습니다",
		"es":    "Ruta de archivo local no válida",
		"pt-BR": "Caminho de arquivo local inválido",
		"id":    "Jalur file lokal tidak valid",
		"vi":    "Đường dẫn tệp cục bộ không hợp lệ",
	}
	msgFolder = model.LocalizedMessage{
		"zh-CN": "文件夹",
		"en-US": "Folder",
		"zh-TW": "資料夾",
		"ja":    "フォルダー",
		"ko":    "폴더",
		"es":    "Carpeta",
		"pt-BR": "Pasta",
		"id":    "Folder",
		"vi":    "Thư mục",
	}
	msgFileExplorer = model.LocalizedMessage{
		"zh-CN": "文件资源管理器",
		"en-US": "File Explorer",
		"zh-TW": "檔案總管",
		"ja":    "エクスプローラー",
		"ko":    "파일 탐색기",
		"es":    "Explorador de archivos",
		"pt-BR": "Explorador de Arquivos",
		"id":    "Penjelajah File",
		"vi":    "Trình khám phá tệp",
	}
	msgFileManager = model.LocalizedMessage{
		"zh-CN": "文件管理器",
		"en-US": "File Manager",
		"zh-TW": "檔案管理員",
		"ja":    "ファイルマネージャー",
		"ko":    "파일 관리자",
		"es":    "Gestor de archivos",
		"pt-BR": "Gerenciador de arquivos",
		"id":    "Pengelola file",
		"vi":    "Trình quản lý tệp",
	}
	msgOpenExecutableManually = model.LocalizedMessage{
		"zh-CN": "安全保护：可执行文件请通过文件管理器手动打开",
		"en-US": "Protected: open executable files manually from your file manager",
		"zh-TW": "安全保護：請透過檔案管理員手動開啟可執行檔",
		"ja":    "安全のため、実行ファイルはファイルマネージャーから手動で開いてください",
		"ko":    "보안을 위해 실행 파일은 파일 관리자에서 직접 열어 주세요",
		"es":    "Por seguridad, abre los ejecutables manualmente desde el gestor de archivos",
		"pt-BR": "Por segurança, abra os executáveis manualmente pelo gerenciador de arquivos",
		"id":    "Demi keamanan, buka file yang dapat dieksekusi secara manual lewat pengelola file",
		"vi":    "Vì lý do bảo mật, hãy mở tệp thực thi theo cách thủ công từ trình quản lý tệp",
	}
	msgNoFilesToCopy = model.LocalizedMessage{
		"zh-CN": "没有可复制的本地文件",
		"en-US": "No valid local files to copy",
		"zh-TW": "沒有可複製的本機檔案",
		"ja":    "コピーできる有効なローカルファイルがありません",
		"ko":    "복사할 수 있는 유효한 로컬 파일이 없습니다",
		"es":    "No hay archivos locales válidos para copiar",
		"pt-BR": "Não há arquivos locais válidos para copiar",
		"id":    "Tidak ada file lokal valid untuk disalin",
		"vi":    "Không có tệp cục bộ hợp lệ để sao chép",
	}
	msgCopyFilesFailed = model.LocalizedMessage{
		"zh-CN": "批量复制文件失败: %s",
		"en-US": "Failed to copy files: %s",
		"zh-TW": "批次複製檔案失敗：%s",
		"ja":    "ファイルのコピーに失敗しました: %s",
		"ko":    "파일 복사에 실패했습니다: %s",
		"es":    "No se pudieron copiar los archivos: %s",
		"pt-BR": "Não foi possível copiar os arquivos: %s",
		"id":    "Gagal menyalin file: %s",
		"vi":    "Không thể sao chép các tệp: %s",
	}
	msgFilesCopied = model.PluralMessage{
		"zh-CN": {Other: "已复制 %d 个文件，可直接粘贴"},
		"en-US": {One: "Copied %d file to clipboard", Other: "Copied %d files to clipboard"},
		"zh-TW": {Other: "已複製 %d 個檔案，可直接貼上"},
		"ja":    {Other: "%d 個のファイルをクリップボードにコピーしました"},
		"ko":    {Other: "파일 %d개를 클립보드에 복사했습니다"},
		"es":    {One: "Se copió %d archivo al portapapeles", Other: "Se copiaron %d archivos al portapapeles"},
		"pt-BR": {One: "%d arquivo copiado para a área de transferência", Other: "%d arquivos copiados para a área de transferência"},
		"id":    {Other: "%d file disalin ke papan klip"},
		"vi":    {Other: "Đã sao chép %d tệp vào bảng nhớ tạm"},
	}
	msgCopyPathFailed = model.LocalizedMessage{
		"zh-CN": "复制路径失败: %s",
		"en-US": "Failed to copy path: %s",
		"zh-TW": "複製路徑失敗：%s",
		"ja":    "パスのコピーに失敗しました: %s",
		"ko":    "경로 복사에 실패했습니다: %s",
		"es":    "No se pudo copiar la ruta: %s",
		"pt-BR": "Não foi possível copiar o caminho: %s",
		"id":    "Gagal menyalin jalur: %s",
		"vi":    "Không thể sao chép đường dẫn: %s",
	}
	msgPathCopied = model.LocalizedMessage{
		"zh-CN": "已复制路径",
		"en-US": "Copied path",
		"zh-TW": "已複製路徑",
		"ja":    "パスをコピーしました",
		"ko":    "경로를 복사했습니다",
		"es":    "Ruta copiada",
		"pt-BR": "Caminho copiado",
		"id":    "Jalur disalin",
		"vi":    "Đã sao chép đường dẫn",
	}
	msgFileNotFound = model.LocalizedMessage{
		"zh-CN": "找不到本地文件: %s",
		"en-US": "File not found: %s",
		"zh-TW": "找不到本機檔案：%s",
		"ja":    "ファイルが見つかりません: %s",
		"ko":    "파일을 찾을 수 없습니다: %s",
		"es":    "Archivo no encontrado: %s",
		"pt-BR": "Arquivo não encontrado: %s",
		"id":    "File tidak ditemukan: %s",
		"vi":    "Không tìm thấy tệp: %s",
	}
	msgUnsupportedFileAction = model.LocalizedMessage{
		"zh-CN": "不支持的文件操作: %s",
		"en-US": "Unsupported file action: %s",
		"zh-TW": "不支援的檔案操作：%s",
		"ja":    "未対応のファイル操作: %s",
		"ko":    "지원하지 않는 파일 작업: %s",
		"es":    "Acción de archivo no admitida: %s",
		"pt-BR": "Ação de arquivo não suportada: %s",
		"id":    "Tindakan file tidak didukung: %s",
		"vi":    "Thao tác tệp không được hỗ trợ: %s",
	}

	msgRevealFailed = model.LocalizedMessage{
		"zh-CN": "打开文件管理器失败: %s",
		"en-US": "Failed to reveal file: %s",
		"zh-TW": "開啟檔案管理員失敗：%s",
		"ja":    "ファイルの場所を表示できませんでした: %s",
		"ko":    "파일 위치 표시에 실패했습니다: %s",
		"es":    "No se pudo mostrar el archivo: %s",
		"pt-BR": "Não foi possível mostrar o arquivo: %s",
		"id":    "Gagal menampilkan lokasi file: %s",
		"vi":    "Không thể hiển thị vị trí tệp: %s",
	}
	msgFileRevealed = model.LocalizedMessage{
		"zh-CN": "已在%s中显示",
		"en-US": "Revealed in %s",
		"zh-TW": "已在%s中顯示",
		"ja":    "%s に表示しました",
		"ko":    "%s에서 표시했습니다",
		"es":    "Mostrado en %s",
		"pt-BR": "Mostrado em %s",
		"id":    "Ditampilkan di %s",
		"vi":    "Đã hiển thị trong %s",
	}
	msgExecutionBlocked = model.LocalizedMessage{
		"zh-CN": "出于安全考虑已拦截直接运行",
		"en-US": "Blocked direct execution for safety",
		"zh-TW": "基於安全考量，已封鎖直接執行",
		"ja":    "安全のため直接実行をブロックしました",
		"ko":    "안전을 위해 직접 실행을 차단했습니다",
		"es":    "Ejecución directa bloqueada por seguridad",
		"pt-BR": "Execução direta bloqueada por segurança",
		"id":    "Eksekusi langsung diblokir demi keamanan",
		"vi":    "Đã chặn chạy trực tiếp vì lý do bảo mật",
	}
	msgRevealedInstead = model.LocalizedMessage{
		"zh-CN": "安全保护：未直接运行，已在%s中定位",
		"en-US": "Safety guard: revealed in %s instead of executing",
		"zh-TW": "基於安全考量，未直接執行，已在%s中顯示",
		"ja":    "安全のため実行せず、%s に表示しました",
		"ko":    "보안을 위해 실행하지 않고 %s에서 표시했습니다",
		"es":    "Por seguridad, se mostró en %s sin ejecutarlo",
		"pt-BR": "Por segurança, mostrado em %s sem executar",
		"id":    "Demi keamanan, ditampilkan di %s tanpa dijalankan",
		"vi":    "Vì lý do bảo mật, đã hiển thị trong %s thay vì chạy tệp",
	}
	msgAppNotAllowed = model.LocalizedMessage{
		"zh-CN": "所选打开方式不在本机关联应用列表中",
		"en-US": "Selected app is not an authorized handler for this file",
		"zh-TW": "所選應用程式未與此檔案類型建立關聯",
		"ja":    "選択したアプリは、このファイルの関連付けアプリではありません",
		"ko":    "선택한 앱은 이 파일에 허용된 연결 프로그램이 아닙니다",
		"es":    "La aplicación seleccionada no está asociada a este archivo",
		"pt-BR": "O aplicativo selecionado não está associado a este arquivo",
		"id":    "Aplikasi terpilih tidak terdaftar untuk membuka file ini",
		"vi":    "Ứng dụng đã chọn không được phép mở tệp này",
	}
	msgOpenFailed = model.LocalizedMessage{
		"zh-CN": "打开失败: %s",
		"en-US": "Failed to open: %s",
		"zh-TW": "開啟失敗：%s",
		"ja":    "開けませんでした: %s",
		"ko":    "열기에 실패했습니다: %s",
		"es":    "No se pudo abrir: %s",
		"pt-BR": "Não foi possível abrir: %s",
		"id":    "Gagal membuka: %s",
		"vi":    "Không thể mở: %s",
	}
	msgOpenedInApp = model.LocalizedMessage{
		"zh-CN": "已在 %s 中打开",
		"en-US": "Opened in %s",
		"zh-TW": "已在 %s 中開啟",
		"ja":    "%s で開きました",
		"ko":    "%s에서 열었습니다",
		"es":    "Abierto en %s",
		"pt-BR": "Aberto em %s",
		"id":    "Dibuka di %s",
		"vi":    "Đã mở trong %s",
	}
	msgOpenFileFailed = model.LocalizedMessage{
		"zh-CN": "打开文件失败: %s",
		"en-US": "Failed to open file: %s",
		"zh-TW": "開啟檔案失敗：%s",
		"ja":    "ファイルを開けませんでした: %s",
		"ko":    "파일 열기에 실패했습니다: %s",
		"es":    "No se pudo abrir el archivo: %s",
		"pt-BR": "Não foi possível abrir o arquivo: %s",
		"id":    "Gagal membuka file: %s",
		"vi":    "Không thể mở tệp: %s",
	}
	msgFileOpened = model.LocalizedMessage{
		"zh-CN": "已打开: %s",
		"en-US": "Opened: %s",
		"zh-TW": "已開啟：%s",
		"ja":    "開きました: %s",
		"ko":    "열었습니다: %s",
		"es":    "Abierto: %s",
		"pt-BR": "Aberto: %s",
		"id":    "Dibuka: %s",
		"vi":    "Đã mở: %s",
	}
	msgCopyFileFailed = model.LocalizedMessage{
		"zh-CN": "复制文件失败: %s",
		"en-US": "Failed to copy file: %s",
		"zh-TW": "複製檔案失敗：%s",
		"ja":    "ファイルのコピーに失敗しました: %s",
		"ko":    "파일 복사에 실패했습니다: %s",
		"es":    "No se pudo copiar el archivo: %s",
		"pt-BR": "Não foi possível copiar o arquivo: %s",
		"id":    "Gagal menyalin file: %s",
		"vi":    "Không thể sao chép tệp: %s",
	}
	msgFileCopied = model.LocalizedMessage{
		"zh-CN": "已复制文件，可直接粘贴",
		"en-US": "Copied file to clipboard",
		"zh-TW": "已複製檔案，可直接貼上",
		"ja":    "ファイルをクリップボードにコピーしました",
		"ko":    "파일을 클립보드에 복사했습니다",
		"es":    "Archivo copiado al portapapeles",
		"pt-BR": "Arquivo copiado para a área de transferência",
		"id":    "File disalin ke papan klip",
		"vi":    "Đã sao chép tệp vào bảng nhớ tạm",
	}
	msgReadContentFailed = model.LocalizedMessage{
		"zh-CN": "读取文件内容失败: %s",
		"en-US": "Failed to read file: %s",
		"zh-TW": "讀取檔案內容失敗：%s",
		"ja":    "ファイルの読み取りに失敗しました: %s",
		"ko":    "파일 읽기에 실패했습니다: %s",
		"es":    "No se pudo leer el archivo: %s",
		"pt-BR": "Não foi possível ler o arquivo: %s",
		"id":    "Gagal membaca file: %s",
		"vi":    "Không thể đọc tệp: %s",
	}
	msgCopyContentFailed = model.LocalizedMessage{
		"zh-CN": "复制文件内容失败: %s",
		"en-US": "Failed to copy content: %s",
		"zh-TW": "複製檔案內容失敗：%s",
		"ja":    "内容のコピーに失敗しました: %s",
		"ko":    "내용 복사에 실패했습니다: %s",
		"es":    "No se pudo copiar el contenido: %s",
		"pt-BR": "Não foi possível copiar o conteúdo: %s",
		"id":    "Gagal menyalin isi: %s",
		"vi":    "Không thể sao chép nội dung: %s",
	}
	msgContentCopied = model.LocalizedMessage{
		"zh-CN": "已复制文件内容",
		"en-US": "Copied file content",
		"zh-TW": "已複製檔案內容",
		"ja":    "ファイルの内容をコピーしました",
		"ko":    "파일 내용을 복사했습니다",
		"es":    "Contenido del archivo copiado",
		"pt-BR": "Conteúdo do arquivo copiado",
		"id":    "Isi file disalin",
		"vi":    "Đã sao chép nội dung tệp",
	}

	msgSaveAs = model.LocalizedMessage{
		"zh-CN": "另存为...",
		"en-US": "Save As...",
		"zh-TW": "另存新檔...",
		"ja":    "名前を付けて保存...",
		"ko":    "다른 이름으로 저장...",
		"es":    "Guardar como...",
		"pt-BR": "Salvar como...",
		"id":    "Simpan sebagai...",
		"vi":    "Lưu thành...",
	}
	msgSaveAsBusy = model.LocalizedMessage{
		"zh-CN": "已有另存为窗口正在打开",
		"en-US": "A Save As dialog is already open",
		"zh-TW": "「另存新檔」視窗已開啟",
		"ja":    "「名前を付けて保存」ダイアログは既に開いています",
		"ko":    "다른 이름으로 저장 대화 상자가 이미 열려 있습니다",
		"es":    "Ya hay un diálogo Guardar como abierto",
		"pt-BR": "Já existe uma janela Salvar como aberta",
		"id":    "Dialog Simpan sebagai sudah terbuka",
		"vi":    "Hộp thoại Lưu thành đã mở",
	}
	msgSaveAsFailed = model.LocalizedMessage{
		"zh-CN": "另存为失败: %s",
		"en-US": "Save As failed: %s",
		"zh-TW": "另存新檔失敗：%s",
		"ja":    "名前を付けて保存できませんでした: %s",
		"ko":    "다른 이름으로 저장하지 못했습니다: %s",
		"es":    "No se pudo guardar como: %s",
		"pt-BR": "Falha ao salvar como: %s",
		"id":    "Gagal menyimpan sebagai: %s",
		"vi":    "Không thể lưu thành: %s",
	}
	msgSaveAsCanceled = model.LocalizedMessage{
		"zh-CN": "已取消另存为",
		"en-US": "Save As cancelled",
		"zh-TW": "已取消另存新檔",
		"ja":    "名前を付けて保存をキャンセルしました",
		"ko":    "다른 이름으로 저장을 취소했습니다",
		"es":    "Se canceló Guardar como",
		"pt-BR": "Salvar como cancelado",
		"id":    "Simpan sebagai dibatalkan",
		"vi":    "Đã hủy lưu thành",
	}
	msgSameDestination = model.LocalizedMessage{
		"zh-CN": "目标与原文件相同，无需重复保存",
		"en-US": "Destination matches source file",
		"zh-TW": "目標與原始檔案相同，無須重複儲存",
		"ja":    "保存先が元のファイルと同じです",
		"ko":    "대상이 원본 파일과 같습니다",
		"es":    "El destino coincide con el archivo original",
		"pt-BR": "O destino é igual ao arquivo original",
		"id":    "Tujuan sama dengan file asal",
		"vi":    "Đích trùng với tệp gốc",
	}
	msgSaveFileFailed = model.LocalizedMessage{
		"zh-CN": "保存文件失败: %s",
		"en-US": "Failed to save file: %s",
		"zh-TW": "儲存檔案失敗：%s",
		"ja":    "ファイルの保存に失敗しました: %s",
		"ko":    "파일 저장에 실패했습니다: %s",
		"es":    "No se pudo guardar el archivo: %s",
		"pt-BR": "Não foi possível salvar o arquivo: %s",
		"id":    "Gagal menyimpan file: %s",
		"vi":    "Không thể lưu tệp: %s",
	}
	msgSavedAs = model.LocalizedMessage{
		"zh-CN": "已另存为: %s",
		"en-US": "Saved as: %s",
		"zh-TW": "已另存為：%s",
		"ja":    "名前を付けて保存しました: %s",
		"ko":    "다른 이름으로 저장했습니다: %s",
		"es":    "Guardado como: %s",
		"pt-BR": "Salvo como: %s",
		"id":    "Disimpan sebagai: %s",
		"vi":    "Đã lưu thành: %s",
	}
)
