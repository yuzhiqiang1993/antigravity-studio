package controlplane

import "github.com/yuzhiqiang1993/antigravity-studio/pkg/model"

var (
	msgSettingsTitle = model.LocalizedMessage{
		"zh-CN": "常规、托盘、日志与侧栏设置",
		"en-US": "General, tray, logs & sidebar",
		"zh-TW": "一般、系統匣、紀錄與側欄設定",
		"ja":    "一般・トレイ・ログ・サイドバー設定",
		"ko":    "일반, 트레이, 로그 및 사이드바 설정",
		"es":    "General, bandeja, registros y barra lateral",
		"pt-BR": "Geral, bandeja, registros e barra lateral",
		"id":    "Pengaturan umum, baki, log & bilah sisi",
		"vi":    "Cài đặt chung, khay, nhật ký & thanh bên",
		"ru":    "Общие настройки, трей, логи и панель",
	}
	msgSettingsPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl settings get --json` 查看当前常规、动效、托盘、通知、更新、日志、侧栏、宿主启动参数和 AI 路由设置。按我的要求只调整指定字段，不改动其他偏好。",
		"en-US": "Run `studioctl settings get --json` to inspect current general, motion, tray, notification, update, activity log, sidebar, host launch, and AI routing settings. Change only the fields I ask for.",
		"zh-TW": "執行 `studioctl settings get --json` 查看目前的常規、動態、系統匣、通知、更新、紀錄、側欄、用戶端啟動參數與 AI 路由設定。依我的要求只調整指定欄位，不動其他偏好。",
		"ja":    "`studioctl settings get --json` で現在の一般、モーション、トレイ、通知、更新、アクティビティログ、サイドバー、クライアント起動引数、AI ルーティング設定を確認してください。指示した項目だけを変更してください。",
		"ko":    "`studioctl settings get --json`으로 현재 일반, 모션, 트레이, 알림, 업데이트, 활동 로그, 사이드바, 클라이언트 실행 인수 및 AI 라우팅 설정을 확인해 주세요. 요청한 항목만 변경해 주세요.",
		"es":    "Ejecuta `studioctl settings get --json` para revisar la configuración general, animaciones, bandeja, notificaciones, actualizaciones, registros, barra lateral, arranque de clientes y enrutamiento IA. Cambia solo los campos que pida.",
		"pt-BR": "Execute `studioctl settings get --json` para verificar as configurações gerais, animações, bandeja, notificações, atualizações, registros, barra lateral, inicialização de clientes e roteamento de IA. Altere apenas os campos que eu pedir.",
		"id":    "Jalankan `studioctl settings get --json` untuk memeriksa pengaturan umum, animasi, baki, notifikasi, pembaruan, log aktivitas, bilah sisi, parameter peluncuran klien, dan perutean AI. Ubah hanya kolom yang saya minta.",
		"vi":    "Chạy `studioctl settings get --json` để kiểm tra cài đặt chung, chuyển động, khay, thông báo, cập nhật, nhật ký, thanh bên, tham số khởi chạy và định tuyến AI. Chỉ thay đổi các mục tôi yêu cầu.",
		"ru":    "Выполните `studioctl settings get --json`, чтобы проверить общие настройки, анимацию, трей, уведомления, обновления, логи, боковую панель, параметры запуска клиентов и маршрутизацию ИИ. Изменяйте только указанные мной поля.",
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
		"zh-CN": "网关端口、地区与节点体检",
		"en-US": "Gateway port, regions & node check",
		"zh-TW": "閘道連接埠、地區與節點體檢",
		"ja":    "ゲートウェイ・地域・ノード診断",
		"ko":    "게이트웨이 포트, 지역 및 노드 점검",
		"es":    "Puerto de pasarela, regiones y nodos",
		"pt-BR": "Porta do gateway, regiões e nós",
		"id":    "Port gateway, wilayah & uji node",
		"vi":    "Cổng gateway, khu vực & kiểm tra nút",
		"ru":    "Порт шлюза, регионы и проверка узлов",
	}
	msgNetworkPrompt = model.LocalizedMessage{
		"zh-CN": "运行 `studioctl network status --json` 和 `studioctl network node-check status --json` 查看当前网关、代理路由和本机可测来源。联网探测、启动批量节点体检或修改网关端口前先征得我同意。",
		"en-US": "Run `studioctl network status --json` and `studioctl network node-check status --json` to inspect the gateway, proxy routing, and discovered node sources. Ask before running live probes, starting node checks, or changing the gateway port.",
		"zh-TW": "執行 `studioctl network status --json` 和 `studioctl network node-check status --json` 查看目前的閘道、代理路由與可測節點來源。進行聯網探測、啟動節點體檢或修改閘道連接埠前請先徵得同意。",
		"ja":    "`studioctl network status --json` と `studioctl network node-check status --json` でゲートウェイ、プロキシ経路、検出済みノードを確認してください。オンライン調査、ノード診断の開始、ゲートウェイポートの変更前には承認を求めてください。",
		"ko":    "`studioctl network status --json`과 `studioctl network node-check status --json`으로 게이트웨이, 프록시 경로 및 감지된 노드를 확인해 주세요. 네트워크 점검, 노드 테스트 시작 또는 게이트웨이 포트 변경 전에는 동의를 구해 주세요.",
		"es":    "Ejecuta `studioctl network status --json` y `studioctl network node-check status --json` para revisar la pasarela, el enrutamiento de proxy y las fuentes de nodos. Pide permiso antes de hacer pruebas en vivo, iniciar chequeos de nodos o cambiar el puerto de la pasarela.",
		"pt-BR": "Execute `studioctl network status --json` e `studioctl network node-check status --json` para verificar o gateway, o roteamento de proxy e as fontes de nós. Peça permissão antes de executar testes online, iniciar a verificação de nós ou alterar a porta do gateway.",
		"id":    "Jalankan `studioctl network status --json` dan `studioctl network node-check status --json` untuk memeriksa gateway, rute proksi, dan sumber node. Minta izin sebelum melakukan pemeriksaan jaringan langsung, memulai uji node, atau mengubah port gateway.",
		"vi":    "Chạy `studioctl network status --json` và `studioctl network node-check status --json` để kiểm tra gateway, định tuyến proxy và nguồn nút mạng. Hỏi ý kiến tôi trước khi thăm dò trực tiếp, bắt đầu kiểm tra nút hoặc đổi cổng gateway.",
		"ru":    "Выполните `studioctl network status --json` и `studioctl network node-check status --json`, чтобы проверить шлюз, маршрутизацию прокси и найденные источники узлов. Спросите разрешение перед сетевыми проверками, запуском теста узлов или сменой порта шлюза.",
	}
)
