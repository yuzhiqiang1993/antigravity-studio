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
		"zh-CN": "备份、恢复与云同步迁移",
		"en-US": "Backup, restore & cloud sync",
		"zh-TW": "備份、還原與雲端同步遷移",
		"ja":    "バックアップ・復元・クラウド同期",
		"ko":    "백업, 복원 및 클라우드 동기화",
		"es":    "Copia, restauración y sincronización",
		"pt-BR": "Backup, restauração e sincronização",
		"id":    "Cadangan, pemulihan & sinkronisasi",
		"vi":    "Sao lưu, khôi phục & đồng bộ đám mây",
		"ru":    "Резервное копирование, восстановление и синхронизация",
	}
	msgSyncPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl sync status --json` 查看当前备份同步目标、范围及本机资产（账号、密码本、独立浏览器配置与 BYOK）。帮我完成云同步或通过 `.agysync` 备份文件（`studioctl sync export` / `inspect` / `import`）导出与恢复换机：账号池可勾选是否包含 RT 与代理，密码本可勾选是否包含登录密码与 2FA，浏览器配置支持全量恢复。执行恢复、同步或明文导出前，先预览差异并等我确认，口令优先复用本机已存口令或 `STUDIO_SYNC_*` 环境变量。",
		"en-US": "Run `studioctl sync status --json` to inspect the current sync target, scope, and local assets (accounts, password book, standalone browser profiles, and BYOK). Help me sync or export/restore via `.agysync` backup files (`studioctl sync export` / `inspect` / `import`) for easy device switching: accounts can optionally include Refresh Tokens (RT) and proxies, the password book can optionally include login passwords and 2FA secrets, and browser profiles restore in full. Always preview differences and ask for confirmation before importing, syncing, or exporting plaintext, and pass passphrases via saved vault settings or `STUDIO_SYNC_*` env vars.",
		"zh-TW": "執行 `studioctl sync status --json` 查看目前的備份同步目標、範圍與本機資產（帳號、密碼本、獨立瀏覽器設定與 BYOK）。幫我透過雲端同步或 `.agysync` 備份檔（`studioctl sync export` / `inspect` / `import`）完成備份與換機還原：帳號池可勾選是否包含 RT 與代理，密碼本可勾選是否包含登入密碼與 2FA，瀏覽器設定支援完整還原。執行還原、同步或明文匯出前，請先預覽差異並等我確認，口令優先沿用本機已存口令或 `STUDIO_SYNC_*` 環境變數。",
		"ja":    "`studioctl sync status --json` で同期先・対象範囲・ローカル資産（アカウント、パスワード帳、独立ブラウザ設定、BYOK）を確認してください。クラウド同期または `.agysync` バックアップファイル（`studioctl sync export` / `inspect` / `import`）によるバックアップと端末移行の復元を手伝ってください。アカウントは RT とプロキシの有無を選択でき、パスワード帳はログインパスワードと 2FA の有無を選択でき、ブラウザ設定は一括復元できます。復元・同期・平文出力の前は差分プレビューと承認を必須とし、パスフレーズは保存済み設定または `STUDIO_SYNC_*` 環境変数を使ってください。",
		"ko":    "`studioctl sync status --json`으로 현재 동기화 대상, 범위 및 로컬 자산(계정, 비밀번호 수첩, 독립 브라우저 설정, BYOK)을 확인해 주세요. 클라우드 동기화나 `.agysync` 백업 파일(`studioctl sync export` / `inspect` / `import`)로 백업 및 기기 이전 복원을 도와주세요. 계정은 RT와 프록시 포함 여부를 선택할 수 있고, 비밀번호 수첩은 로그인 비밀번호와 2FA 포함 여부를 선택할 수 있으며 브라우저 설정은 전체 복원이 가능합니다. 복원, 동기화, 평문 내보내기 전에는 반드시 차이를 미리 보고 확인을 받아 주세요. 암호는 저장된 볼트 설정이나 `STUDIO_SYNC_*` 환경 변수를 사용해 주세요.",
		"es":    "Ejecuta `studioctl sync status --json` para ver el destino de sincronización, el alcance y los activos locales (cuentas, libreta de contraseñas, perfiles de navegador y BYOK). Ayúdame a sincronizar o exportar/restaurar mediante archivos `.agysync` (`studioctl sync export` / `inspect` / `import`) para cambiar de equipo: las cuentas permiten elegir si incluir RT y proxies, la libreta permite elegir si incluir contraseñas y 2FA, y los perfiles de navegador se restauran completos. Previsualiza diferencias y pide confirmación antes de importar, sincronizar o exportar sin cifrar, usando la frase guardada o variables `STUDIO_SYNC_*`.",
		"pt-BR": "Execute `studioctl sync status --json` para ver o destino, o escopo e os ativos locais (contas, cofre de senhas, perfis de navegador e BYOK). Ajude-me a sincronizar ou exportar/restaurar via arquivos `.agysync` (`studioctl sync export` / `inspect` / `import`) na troca de dispositivo: contas permitem escolher se incluem RT e proxies, o cofre permite escolher se inclui senhas e 2FA, e os perfis de navegador são restaurados por completo. Visualize diferenças e peça confirmação antes de importar, sincronizar ou exportar em texto claro, usando a senha salva ou variáveis `STUDIO_SYNC_*`.",
		"id":    "Jalankan `studioctl sync status --json` untuk melihat target sinkronisasi, cakupan, dan aset lokal (akun, buku sandi, profil browser terisolasi, dan BYOK). Bantu saya menyinkronkan atau mengekspor/memulihkan lewat berkas `.agysync` (`studioctl sync export` / `inspect` / `import`) untuk pindah perangkat: akun dapat memilih menyertakan RT & proksi, buku sandi dapat memilih menyertakan kata sandi & 2FA, dan profil browser dipulihkan penuh. Selalu pratinjau perbedaan dan minta konfirmasi sebelum memulihkan, menyinkronkan, atau mengekspor tanpa enkripsi, lalu gunakan frasa sandi tersimpan atau variabel `STUDIO_SYNC_*`.",
		"vi":    "Chạy `studioctl sync status --json` để xem đích đồng bộ, phạm vi và dữ liệu trên máy (tài khoản, sổ mật khẩu, cấu hình trình duyệt độc lập và BYOK). Giúp tôi đồng bộ hoặc xuất/khôi phục qua tệp `.agysync` (`studioctl sync export` / `inspect` / `import`) để chuyển máy nhanh: tài khoản có thể chọn kèm RT và proxy, sổ mật khẩu có thể chọn kèm mật khẩu và 2FA, còn cấu hình trình duyệt hỗ trợ khôi phục đầy đủ. Luôn xem trước khác biệt và xin xác nhận trước khi khôi phục, đồng bộ hoặc xuất không mã hóa, dùng mật khẩu đã lưu hoặc biến môi trường `STUDIO_SYNC_*`.",
		"ru":    "Выполните `studioctl sync status --json`, чтобы проверить цель синхронизации, область и локальные данные (аккаунты, книгу паролей, профили браузеров и BYOK). Помогите выполнить синхронизацию или экспорт/восстановление через файлы `.agysync` (`studioctl sync export` / `inspect` / `import`) для переноса на другое устройство: для аккаунтов можно выбирать RT и прокси, для книги паролей — пароли и 2FA, а профили браузеров восстанавливаются целиком. Всегда показывайте предпросмотр и запрашивайте подтверждение перед импортом, синхронизацией или экспортом без шифрования, передавая пароли через сохранённое хранилище или переменные `STUDIO_SYNC_*`.",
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
