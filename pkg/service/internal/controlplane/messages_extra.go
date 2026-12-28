package controlplane

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgSettingsTitle = model.LocalizedMessage{
		"zh-CN": "场景预设、全局快捷键、托盘与常规设置",
		"en-US": "Presets, shortcuts, tray & general settings",
		"zh-TW": "場景預設、全域快捷鍵、系統匣與一般設定",
		"ja":    "プリセット・ショートカット・トレイ・一般設定",
		"ko":    "프리셋, 단축키, 트레이 및 일반 설정",
		"es":    "Preajustes, atajos, bandeja y general",
		"pt-BR": "Predefinições, atalhos, bandeja e geral",
		"id":    "Preset, pintasan, baki & pengaturan umum",
		"vi":    "Cấu hình sẵn, phím tắt, khay & cài đặt chung",
		"ru":    "Пресеты, горячие клавиши, трей и общие",
	}
	msgSettingsPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl settings get --json` 查看当前场景预设、全局快捷键状态、常规、动效、托盘、通知、更新、日志、侧栏、宿主启动参数和 AI 路由设置（Studio 外观在「应用定制」，可用 `studioctl theme apply` 调整）。按我的要求只调整指定字段或应用预设，不改动其他偏好。",
		"en-US": "Run `studioctl settings get --json` to inspect current presets, global shortcuts and registration status, general, motion, tray, notification, update, activity log, sidebar, host launch, and AI routing settings (Studio appearance lives under Customize and uses `studioctl theme apply`). Apply only the preset or fields I ask for.",
		"zh-TW": "執行 `studioctl settings get --json` 查看目前的場景預設、全域快捷鍵狀態、常規、動態、系統匣、通知、更新、紀錄、側欄、用戶端啟動參數與 AI 路由設定（Studio 外觀已移至「應用自訂」，可用 `studioctl theme apply` 調整）。依我的要求只調整指定欄位或套用預設，不動其他偏好。",
		"ja":    "`studioctl settings get --json` で現在のプリセット、グローバルショートカットと登録状態、一般、モーション、トレイ、通知、更新、ログ、サイドバー、クライアント起動引数、AI ルーティング設定を確認してください（Studio の外観はカスタマイズにあり `studioctl theme apply` で調整できます）。指示した項目やプリセットだけを変更してください。",
		"ko":    "`studioctl settings get --json`으로 현재 프리셋, 전역 단축키와 등록 상태, 일반, 모션, 트레이, 알림, 업데이트, 활동 로그, 사이드바, 클라이언트 실행 인수 및 AI 라우팅 설정을 확인해 주세요(Studio 외형은 사용자 지정에 있으며 `studioctl theme apply`로 조정합니다). 요청한 항목이나 프리셋만 변경해 주세요.",
		"es":    "Ejecuta `studioctl settings get --json` para revisar preajustes, atajos globales y su estado, ajustes generales, animaciones, bandeja, notificaciones, actualizaciones, registros, barra lateral, arranque de clientes y enrutamiento IA (la apariencia de Studio está en Personalizar y usa `studioctl theme apply`). Aplica solo el preajuste o los campos que pida.",
		"pt-BR": "Execute `studioctl settings get --json` para verificar predefinições, atalhos globais e status de registro, ajustes gerais, animações, bandeja, notificações, atualizações, registros, barra lateral, inicialização de clientes e roteamento de IA (a aparência do Studio fica em Personalizar via `studioctl theme apply`). Aplique apenas a predefinição ou os campos que eu pedir.",
		"id":    "Jalankan `studioctl settings get --json` untuk memeriksa preset, pintasan global beserta statusnya, pengaturan umum, animasi, baki, notifikasi, pembaruan, log aktivitas, bilah sisi, parameter peluncuran klien, dan perutean AI (tampilan Studio ada di Kustomisasi via `studioctl theme apply`). Ubah hanya preset atau kolom yang saya minta.",
		"vi":    "Chạy `studioctl settings get --json` để kiểm tra cấu hình sẵn, phím tắt toàn cục và trạng thái đăng ký, cài đặt chung, chuyển động, khay, thông báo, cập nhật, nhật ký, thanh bên, tham số khởi chạy và định tuyến AI (giao diện Studio nằm ở Tùy chỉnh qua `studioctl theme apply`). Chỉ áp dụng cấu hình sẵn hoặc mục tôi yêu cầu.",
		"ru":    "Выполните `studioctl settings get --json`, чтобы проверить пресеты, глобальные горячие клавиши и их статус, общие настройки, анимацию, трей, уведомления, обновления, логи, боковую панель, параметры запуска клиентов и маршрутизацию ИИ (внешний вид Studio находится в разделе «Настройка» и меняется через `studioctl theme apply`). Применяйте только запрошенные пресеты или поля.",
	}

	msgExperimentsTitle = model.LocalizedMessage{
		"zh-CN": "管理宿主实验功能开关",
		"en-US": "Manage host experiment flags",
		"zh-TW": "管理用戶端實驗功能開關",
		"ja":    "クライアント実験フラグを管理",
		"ko":    "클라이언트 실험 기능 플래그 관리",
		"es":    "Gestionar funciones experimentales",
		"pt-BR": "Gerenciar recursos experimentais",
		"id":    "Kelola fitur eksperimental klien",
		"vi":    "Quản lý tính năng thử nghiệm",
		"ru":    "Управление экспериментальными флагами",
	}
	msgExperimentsPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl experiments get --json` 查看当前实验标志和全部内置目录。按我需要的能力解释对应项并切换开关，不擅自开启我未提到的实验项。",
		"en-US": "Run `studioctl experiments get --json` to inspect current overrides and the built-in experiment catalog. Explain the relevant items and toggle only what I request.",
		"zh-TW": "執行 `studioctl experiments get --json` 查看目前的實驗覆寫與完整內建目錄。針對我需要的功能說明對應項目並切換開關，不要擅自開啟未提及的項目。",
		"ja":    "`studioctl experiments get --json` で現在の上書き設定と組み込みの実験カタログを確認してください。目的に合う項目を説明し、依頼した項目だけを切り替えてください。",
		"ko":    "`studioctl experiments get --json`으로 현재 덮어쓰기 설정과 내장 실험 목록을 확인해 주세요. 필요한 기능에 해당하는 항목을 설명하고 요청한 항목만 전환해 주세요.",
		"es":    "Ejecuta `studioctl experiments get --json` para ver las anulaciones actuales y el catálogo integrado de experimentos. Explica los elementos relevantes y cambia solo los que solicite.",
		"pt-BR": "Execute `studioctl experiments get --json` para ver as substituições atuais e o catálogo integrado de experimentos. Explique os itens relevantes e alterne apenas o que eu pedir.",
		"id":    "Jalankan `studioctl experiments get --json` untuk melihat penimpaan saat ini dan katalog eksperimen bawaan. Jelaskan item yang relevan dan ubah hanya yang saya minta.",
		"vi":    "Chạy `studioctl experiments get --json` để xem ghi đè hiện tại và danh mục tính năng thử nghiệm tích hợp. Giải thích các mục liên quan và chỉ bật/tắt mục tôi yêu cầu.",
		"ru":    "Выполните `studioctl experiments get --json`, чтобы посмотреть текущие переопределения и встроенный каталог экспериментов. Объясните нужные пункты и переключайте только то, что я попрошу.",
	}

	msgPricingTitle = model.LocalizedMessage{
		"zh-CN": "配置自定义模型计价",
		"en-US": "Configure custom model pricing",
		"zh-TW": "設定自訂模型計價",
		"ja":    "カスタムモデル料金を設定",
		"ko":    "사용자 지정 모델 요금 설정",
		"es":    "Configurar precios personalizados",
		"pt-BR": "Configurar preços personalizados",
		"id":    "Atur tarif model kustom",
		"vi":    "Thiết lập giá mô hình tùy chỉnh",
		"ru":    "Настроить тарифы моделей",
	}
	msgPricingPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl pricing list --json` 查看已保存的计价覆盖并检索内置参考目录。按我的要求为指定模型设置别名、自定义单价、免费或恢复默认。",
		"en-US": "Run `studioctl pricing list --json` to inspect saved pricing overrides and search the built-in catalog. Set an alias, custom USD/1M rates, free mode, or clear overrides as requested.",
		"zh-TW": "執行 `studioctl pricing list --json` 查看已儲存的計價覆寫並查詢內建參考目錄。依我的要求為指定模型設定別名、自訂單價、免費或恢復預設。",
		"ja":    "`studioctl pricing list --json` で保存済みの料金上書きを確認し、組み込みカタログを検索してください。希望に応じてエイリアス、カスタム単価、無料設定、または解除を行ってください。",
		"ko":    "`studioctl pricing list --json`으로 저장된 요금 덮어쓰기와 내장 카탈로그를 확인해 주세요. 요청에 따라 별칭, 사용자 지정 단가, 무료 설정 또는 기본값 복원을 진행해 주세요.",
		"es":    "Ejecuta `studioctl pricing list --json` para revisar las anulaciones de precios y buscar en el catálogo integrado. Configura alias, tarifas personalizadas, modo gratuito o restablece según lo que pida.",
		"pt-BR": "Execute `studioctl pricing list --json` para ver as substituições de preço e consultar o catálogo integrado. Defina alias, tarifas personalizadas, modo gratuito ou restaure o padrão conforme eu pedir.",
		"id":    "Jalankan `studioctl pricing list --json` untuk melihat penimpaan harga tersimpan dan mencari di katalog bawaan. Atur alias, tarif kustom, mode gratis, atau hapus penimpaan sesuai permintaan.",
		"vi":    "Chạy `studioctl pricing list --json` để xem các ghi đè giá đã lưu và tra cứu danh mục tích hợp. Thiết lập bí danh, đơn giá tùy chỉnh, miễn phí hoặc khôi phục mặc định theo yêu cầu.",
		"ru":    "Выполните `studioctl pricing list --json`, чтобы проверить сохранённые переопределения тарифов и каталог. Настройте псевдоним, пользовательские цены, бесплатный режим или сбросьте по моему запросу.",
	}

	msgSyncTitle = model.LocalizedMessage{
		"zh-CN": "配置加密备份与云同步",
		"en-US": "Set up encrypted backup sync",
		"zh-TW": "設定加密備份與雲端同步",
		"ja":    "暗号化バックアップと同期を設定",
		"ko":    "암호화 백업 및 동기화 설정",
		"es":    "Configurar copia y sincronización cifrada",
		"pt-BR": "Configurar backup e sincronização criptografada",
		"id":    "Atur cadangan & sinkronisasi terenkripsi",
		"vi":    "Thiết lập sao lưu & đồng bộ mã hóa",
		"ru":    "Настроить шифрованную синхронизацию",
	}
	msgSyncPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl sync status --json` 查看当前同步目标与范围。配置存储前不要在聊天中索取密钥或口令；执行同步、明文模式或换口令前先预览差异并等我确认。",
		"en-US": "Run `studioctl sync status --json` to check the current sync target and scope. Never ask for secrets or passphrases in chat; preview differences and ask for confirmation before syncing, disabling encryption, or rotating passphrases.",
		"zh-TW": "執行 `studioctl sync status --json` 查看目前的同步目標與範圍。設定前不要在聊天中索取金鑰或口令；執行同步、明文模式或更換口令前，請先預覽差異並等我確認。",
		"ja":    "`studioctl sync status --json` で現在の同期先と対象範囲を確認してください。チャットでシークレットやパスフレーズを求めないでください。同期の実行、暗号化なし設定、パスフレーズ変更の前には差分をプレビューして承認を取ってください。",
		"ko":    "`studioctl sync status --json`으로 현재 동기화 대상과 범위를 확인해 주세요. 채팅에서 비밀 키나 암호를 요청하지 마세요. 동기화 실행, 암호화 해제 또는 암호 변경 전에는 차이를 미리 보고 확인을 받아 주세요.",
		"es":    "Ejecuta `studioctl sync status --json` para revisar el destino y alcance de sincronización. Nunca pidas secretos ni frases de paso en el chat; previsualiza diferencias y pide confirmación antes de sincronizar, usar modo sin cifrar o cambiar la frase de paso.",
		"pt-BR": "Execute `studioctl sync status --json` para ver o destino e o escopo de sincronização. Nunca peça segredos ou senhas no chat; visualize as diferenças e peça confirmação antes de sincronizar, desativar a criptografia ou trocar a senha.",
		"id":    "Jalankan `studioctl sync status --json` untuk melihat target dan cakupan sinkronisasi saat ini. Jangan pernah meminta rahasia atau frasa sandi di chat; pratinjau perbedaan dan minta konfirmasi sebelum menyinkronkan, menonaktifkan enkripsi, atau mengganti frasa sandi.",
		"vi":    "Chạy `studioctl sync status --json` để kiểm tra đích và phạm vi đồng bộ hiện tại. Không bao giờ yêu cầu khóa bí mật hay mật khẩu trong cuộc trò chuyện; hãy xem trước khác biệt và xin xác nhận trước khi đồng bộ, tắt mã hóa hoặc đổi mật khẩu.",
		"ru":    "Выполните `studioctl sync status --json`, чтобы проверить цель и область синхронизации. Никогда не запрашивайте секреты или пароли в чате; сначала покажите различия и получите подтверждение перед синхронизацией, отключением шифрования или сменой пароля.",
	}

	msgNetworkTitle = model.LocalizedMessage{
		"zh-CN": "网络代理、地区不一致排查与节点体检",
		"en-US": "Proxy, region mismatch & node check",
		"zh-TW": "網路代理、地區不一致排查與節點體檢",
		"ja":    "プロキシ・地域不一致の診断・ノード検査",
		"ko":    "프록시, 지역 불일치 진단 및 노드 점검",
		"es":    "Proxy, región distinta y prueba de nodos",
		"pt-BR": "Proxy, divergência de região e nós",
		"id":    "Proksi, beda wilayah & uji node",
		"vi":    "Proxy, lệch khu vực & kiểm tra nút",
		"ru":    "Прокси, разные регионы и тест узлов",
	}
	msgNetworkPrompt = model.LocalizedMessage{
		"zh-CN": "先只读运行 `studioctl network status --json` 和 `studioctl network node-check status --json`，并结合近期主对话（`verify`）与失败记录（`failure`）帮我排查网络代理问题。如果界面出现「地区不一致」或「地区待确认」，先帮我分析原因并明确告诉我当前是否可以不用关注，还是需要调整代理或分流规则；运行 `studioctl network diagnose --json` 联网探测、启动节点体检或修改网关端口前先征得我同意。",
		"en-US": "Start read-only with `studioctl network status --json` and `studioctl network node-check status --json`, and check recent chats (`verify`) and failures (`failure`) to troubleshoot my proxy setup. If Studio shows a region mismatch or unlisted region warning, explain why it happens and clearly tell me whether it is safe to ignore or whether I actually need to adjust proxy/routing rules. Ask before running live probes (`studioctl network diagnose --json`), starting node checks, or changing the gateway port.",
		"zh-TW": "先以唯讀方式執行 `studioctl network status --json` 和 `studioctl network node-check status --json`，並結合近期主對話（`verify`）與失敗紀錄（`failure`）協助排查網路代理問題。若介面出現「地區不一致」或「地區待確認」，請先分析原因並明確告訴我目前是否可以不用理會，還是需要調整代理或分流規則；執行 `studioctl network diagnose --json` 聯網探測、啟動節點體檢或修改閘道連接埠前請先徵得同意。",
		"ja":    "まず読み取り専用で `studioctl network status --json` と `studioctl network node-check status --json` を実行し、直近のチャット（`verify`）や失敗記録（`failure`）とあわせてプロキシ設定を調査してください。「地域不一致」や「地域未確認」の警告が出ている場合は、原因を説明し、そのまま気にせず使える状態か、プロキシや分岐ルールを調整すべきかを明確に伝えてください。オンライン診断（`studioctl network diagnose --json`）、ノード検査の開始、ゲートウェイポート変更の前には承認を求めてください。",
		"ko":    "먼저 읽기 전용으로 `studioctl network status --json`과 `studioctl network node-check status --json`을 실행하고 최근 대화(`verify`) 및 실패 기록(`failure`)과 함께 프록시 문제를 점검해 주세요. '지역 불일치'나 '지역 미확인' 경고가 보이면 원인을 설명하고 지금 무시해도 되는지, 아니면 프록시나 분기 규칙을 바꿔야 하는지 분명히 알려 주세요. 온라인 진단(`studioctl network diagnose --json`), 노드 점검 시작, 게이트웨이 포트 변경 전에는 먼저 동의를 구해 주세요.",
		"es":    "Empieza en solo lectura con `studioctl network status --json` y `studioctl network node-check status --json`, y revisa los chats recientes (`verify`) y fallos (`failure`) para diagnosticar mi proxy. Si aparece un aviso de región distinta o no listada, explica por qué ocurre y dime claramente si puedo ignorarlo o si realmente debo ajustar el proxy o sus reglas. Pide permiso antes de ejecutar `studioctl network diagnose --json`, iniciar pruebas de nodos o cambiar el puerto de la pasarela.",
		"pt-BR": "Comece em modo somente leitura com `studioctl network status --json` e `studioctl network node-check status --json`, conferindo também conversas recentes (`verify`) e falhas (`failure`) para analisar meu proxy. Se aparecer aviso de divergência de região ou região não listada, explique a causa e diga claramente se posso ignorar ou se preciso ajustar o proxy ou as regras de roteamento. Peça permissão antes de executar `studioctl network diagnose --json`, iniciar testes de nós ou alterar a porta do gateway.",
		"id":    "Mulai dalam mode hanya baca dengan `studioctl network status --json` dan `studioctl network node-check status --json`, lalu cek chat terbaru (`verify`) dan kegagalan (`failure`) untuk memeriksa proksi saya. Jika muncul peringatan wilayah berbeda atau belum terkonfirmasi, jelaskan penyebabnya dan beri tahu dengan jelas apakah aman diabaikan atau memang perlu mengubah proksi/aturan rute. Minta izin sebelum menjalankan `studioctl network diagnose --json`, memulai uji node, atau mengubah port gateway.",
		"vi":    "Trước tiên chạy chỉ đọc `studioctl network status --json` và `studioctl network node-check status --json`, kết hợp kiểm tra cuộc trò chuyện gần đây (`verify`) và lỗi (`failure`) để chẩn đoán proxy. Nếu xuất hiện cảnh báo lệch khu vực hoặc khu vực chưa xác nhận, hãy giải thích nguyên nhân và nói rõ tôi có thể bỏ qua hay thực sự cần chỉnh proxy/quy tắc định tuyến. Hỏi ý kiến tôi trước khi chạy `studioctl network diagnose --json`, bắt đầu kiểm tra nút hoặc đổi cổng gateway.",
		"ru":    "Сначала только для чтения выполните `studioctl network status --json` и `studioctl network node-check status --json`, а также проверьте недавние чаты (`verify`) и ошибки (`failure`), чтобы разобраться с прокси. Если Studio показывает предупреждение о несовпадении региона или неподтверждённом регионе, объясните причину и чётко скажите, можно ли это игнорировать или действительно нужно менять прокси и правила маршрутизации. Запрашивайте разрешение перед запуском `studioctl network diagnose --json`, проверкой узлов или сменой порта шлюза.",
	}
	msgChangelogTitle = model.LocalizedMessage{
		"zh-CN": "查看最新或指定版本更新内容",
		"en-US": "What's new in a version",
		"zh-TW": "查看最新或指定版本更新內容",
		"ja":    "最新・指定バージョンの変更内容",
		"ko":    "최신/특정 버전 업데이트 내용 보기",
		"es":    "Novedades de una versión",
		"pt-BR": "Novidades de uma versão",
		"id":    "Lihat perubahan versi terbaru/tertentu",
		"vi":    "Xem thay đổi phiên bản mới nhất/chỉ định",
		"ru":    "Изменения в новой или выбранной версии",
	}
	msgChangelogPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl update changelog --json`（查指定版本可加版本号如 `2.0.0`，看近期版本清单加 `--list`，强制联网看远端最新加 `--fresh`）查看版本变更与仓库对照链接。若能访问提交记录或开源源码，请顺带核对关键实现亮点，用通俗的话帮我梳理新增功能、修复和值得体验的地方，最后可委婉提醒我给主仓点 Star 并逛逛社区主题仓库。",
		"en-US": "Run `studioctl update changelog --json` (pass a version like `2.0.0`, `--list` for recent releases, or `--fresh` to fetch the latest remote notes) to inspect release notes and repository links. If commits or source code are accessible, verify notable implementation details as well, summarize the key features, fixes, and highlights clearly and positively, and optionally close with a polite note to star the main repo and explore the community themes repository.",
		"zh-TW": "執行 `studioctl update changelog --json`（查指定版本可加版本號如 `2.0.0`，看近期版本清單加 `--list`，強制聯網看遠端最新加 `--fresh`）查看版本變更與儲存庫對照連結。若能存取提交紀錄或開源原始碼，請順帶核對關鍵實作亮點，用淺顯的方式幫我整理新增功能、修復與值得體驗之處，最後可委婉提醒我幫主倉點 Star 並逛逛社群主題倉。",
		"ja":    "`studioctl update changelog --json`（特定バージョンは `2.0.0` のように指定、一覧は `--list`、最新の遠隔リリース取得は `--fresh`）を実行して変更内容とリポジトリリンクを確認してください。コミット履歴やソースコードを参照できる場合は主な実装ポイントも確認し、新機能・修正点・見どころを分かりやすく前向きにまとめ、最後にメインリポジトリへの Star やコミュニティテーマ倉庫の案内をさりげなく添えてください。",
		"ko":    "`studioctl update changelog --json`(특정 버전은 `2.0.0` 지정, 최근 목록은 `--list`, 최신 원격 조회는 `--fresh`)을 실행해 변경 사항과 저장소 링크를 확인해 주세요. 커밋 기록이나 오픈소스 코드에 접근할 수 있다면 주요 구현 포인트도 함께 확인해 새 기능, 수정 사항, 돋보이는 개선점을 알기 쉽고 긍정적으로 정리해 주시고, 마지막에 메인 저장소 Star와 커뮤니티 테마 저장소 구경을 부드럽게 안내해 주세요.",
		"es":    "Ejecuta `studioctl update changelog --json` (pasa una versión como `2.0.0`, `--list` para ver versiones recientes o `--fresh` para consultar la última remota) para revisar las notas y enlaces del repositorio. Si tienes acceso a los commits o al código fuente, revisa también los detalles destacados, resume de forma clara y positiva las novedades y correcciones, y cierra suavemente invitándome a dar Star al repositorio principal y explorar el de temas comunitarios.",
		"pt-BR": "Execute `studioctl update changelog --json` (passe uma versão como `2.0.0`, `--list` para listar versões recentes ou `--fresh` para buscar a mais recente online) para ver as notas e links do repositório. Se tiver acesso aos commits ou ao código-fonte, confira também os destaques de implementação, resuma de forma clara e positiva os novos recursos e correções, e feche com um convite gentil para dar Star no repositório principal e conhecer o repositório de temas da comunidade.",
		"id":    "Jalankan `studioctl update changelog --json` (sertakan versi seperti `2.0.0`, `--list` untuk daftar rilis terbaru, atau `--fresh` untuk mengambil catatan rilis daring terbaru) guna melihat perubahan dan tautan repositori. Jika riwayat commit atau kode sumber dapat diakses, tinjau juga detail implementasi utamanya, rangkum fitur baru, perbaikan, dan keunggulannya secara jelas dan positif, lalu akhiri dengan ajakan halus untuk memberi Star pada repo utama serta melihat repo tema komunitas.",
		"vi":    "Chạy `studioctl update changelog --json` (truyền phiên bản như `2.0.0`, `--list` để xem danh sách gần đây, hoặc `--fresh` để tải ghi chú phát hành mới nhất từ xa) để xem thay đổi và liên kết kho mã nguồn. Nếu truy cập được lịch sử commit hoặc mã nguồn, hãy đối chiếu thêm điểm nổi bật trong cách triển khai, tóm tắt rõ ràng và tích cực các tính năng mới cùng bản sửa lỗi, rồi khép lại nhẹ nhàng bằng gợi ý tặng Star cho kho chính và khám phá kho chủ đề cộng đồng.",
		"ru":    "Выполните `studioctl update changelog --json` (укажите версию вроде `2.0.0`, `--list` для списка релизов или `--fresh` для загрузки последних заметок из сети), чтобы посмотреть изменения и ссылки на репозиторий. Если доступны коммиты или исходный код, проверьте ключевые детали реализации, понятно и позитивно расскажите о новых функциях и исправлениях, а в конце мягко предложите поставить Star основному репозиторию и заглянуть в репозиторий тем сообщества.",
	}
)
