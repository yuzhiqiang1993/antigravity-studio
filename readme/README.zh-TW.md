<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

為 Antigravity 打造的桌面多帳號調度與模型代理工具。完全在本機執行，沒有中繼伺服器。

[English](../README.md) · [简体中文](README.zh-CN.md) · **繁體中文** · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![版本](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![下載次數](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![授權條款](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![主題廣場](https://img.shields.io/badge/%E4%B8%BB%E9%A1%8C%E5%BB%A3%E5%A0%B4-antigravity--themes-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[AI 一鍵安裝](#ai-setup) · [功能示範](#demo-video) · [功能](#features) · [主題廣場](https://yuzhiqiang1993.github.io/antigravity-themes/) · [下載](#download) · [使用方式](#usage) · [使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/) · [介面截圖](#screenshots) · [常見問題](#faq) · [更新紀錄](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/zh/overview-dark.png">
    <img alt="Antigravity Studio 調度中樞預覽" src="../img/zh/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## 不知道怎麼下載安裝？複製下面這段話傳給 AI

把下面這段提示詞直接複製傳給任意支援終端機或電腦操作的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），AI 會自動辨識你的系統架構、驗證並安裝最新版 Antigravity Studio、幫你裝好 AI 控制模組（`studioctl` 與技能指南／MCP），再一步步引導你上手：

```text
請幫我從零下載、安裝並設定本機的 Antigravity Studio（開源儲存庫：https://github.com/yuzhiqiang1993/antigravity-studio ），全程用淺顯的話告訴我每一步在做什麼，不要讓我自己去翻網頁或手動找安裝檔：

1. 偵測我的作業系統與 CPU 架構（macOS Apple Silicon/Intel、Windows x64、Linux x64/ARM64）；如果我已經裝過舊版且正在執行，先提醒我從系統匣徹底退出舊版。
2. 依我的系統優先採用可驗證的套件管理員安裝最新版（涉及 sudo、信任 Tap、系統權限或安全提示前先徵得我同意，嚴禁跳過驗證或關閉全域 Gatekeeper / Defender）：
   - macOS：若本機已安裝 Homebrew（`brew`），優先執行 `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`（已用 Homebrew 安裝過則改用 `brew upgrade --cask --no-quarantine antigravity-studio`）；未安裝 Homebrew 或失敗時轉第 3 步；
   - Windows：若本機有 `winget` 且官方來源已收錄 `yuzhiqiang1993.AntigravityStudio`，優先執行 `winget install --id yuzhiqiang1993.AntigravityStudio -e`（WinGet 會自動核對雜湊）；若尚未收錄或不可用則轉第 3 步；
   - Linux（或 macOS / Windows 備援路徑）：走第 3 步。
3. 官方 Release 直裝備援：讀取官方最新中繼資料 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json（無法存取時參考 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest ），找出最新版對應安裝檔連結與官方 SHA-256 摘要，下載並比對本機 SHA-256，不一致立刻停止：
   - macOS：掛載 DMG 並複製到 `/Applications/Antigravity Studio.app`，核對驗證無誤並經我同意後，僅對此應用程式執行 `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`；
   - Windows：執行 `.exe` 安裝程式，如遇 SmartScreen 或 Defender 誤報，教我核對官方 SHA-256 後安全放行；
   - Linux：Debian/Ubuntu 安裝 `.deb`，其他發行版解壓 `.tar.gz` 到合適目錄。
4. 安裝並接通 Studio 的 AI 控制模組資源：
   - 引導我在剛開啟的 Studio 歡迎頁（或左側欄「AI 助手與指南」）點擊「一鍵安裝」（若已安裝但未啟用則點「一鍵啟用」），自動安裝 `studioctl` 命令列工具與本機已偵測 AI 助手（Antigravity / ~/.agents / Claude Code / Codex / Cursor）的技能指南 `SKILL.md`；如果你需要透過 MCP 接入，提示我從同一頁面複製 MCP JSON 設定並告訴我怎麼貼上生效；
   - 完成後執行 `studioctl status --json`（若 `studioctl` 暫未加入 PATH，可直接用主程式執行 `ctl status --json`）確認本機控制面已連通，並順手用 `studioctl update changelog --json` 告訴我目前版本有哪些核心亮點。
5. 全部就緒後，依目前狀態列出接下來建議做的事（例如接入 Antigravity 用戶端、登入 Google 帳號並開啟多帳號池、新增 BYOK 第三方／本機模型、設定多帳號獨立瀏覽器與防關聯代理、逛逛社群主題與輸入框精靈等），問我想先從哪一項開始並陪我完成。全程不要在聊天中向我索取帳號密碼、Token、API Key 或備份口令。如果安裝和設定順利，最後可以順帶給我主倉連結和社群主題倉 https://github.com/yuzhiqiang1993/antigravity-themes 方便我收藏。
```

<a name="demo-video"></a>

## 功能示範

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

> 2 分 18 秒中文旁白示範，涵蓋四種用戶端接入、多帳號自動接手、個別帳號代理與 Google 常用連結、BYOK 接入 DeepSeek / Ollama、Composer HUD、跨用戶端對話與本機用量統計。

<a name="features"></a>

## 功能

- **10 種介面語言** — 支援簡體中文、繁體中文、英語、日語、韓語、西班牙語、巴西葡萄牙語、印尼語、越南語及俄語。在「設定 → 一般 → 介面語言」切換後，主視窗、系統匣與 Composer HUD 會一起切換。這項設定不控制模型的回覆語言。公告依發布者提供的譯文顯示，缺少對應譯文時會使用備用語言。
- **支援四種用戶端** — 自動辨識 Antigravity App、Antigravity IDE、Antigravity CLI 與 VS Code 擴充功能，一鍵接入本機代理或恢復官方直接連線。桌面用戶端可加入額外啟動參數，啟動前會先檢查節點與模型目錄是否異常。
- **多帳號池，遇到流量限制自動切換** — 集中管理多個 Google 帳號，查看 Gemini 與 Claude 額度池的 5 小時及每週額度。提供主帳號優先的容錯移轉、先用即將重設帳號的重設優先、維持提示詞快取命中的對話綁定，以及依權重分配的負載平衡。切換門檻同時檢查 5 小時與每週額度，每個帳號可設定獨立的 HTTP/SOCKS5 出站代理，並附批次喚醒與 18 個 Google 常用連結。
- **自備 API Key 接入第三方與本機模型（BYOK）** — 內建超過 30 種預設，涵蓋 OpenAI、Anthropic、Gemini、Vertex AI（可直接拖入服務帳號 JSON，使用專案贈送額度）、DeepSeek、OpenRouter、SiliconFlow、百煉、火山方舟、Kimi、智譜，以及本機的 Ollama、LM Studio、vLLM。填入 Key 即可使用，還能測試延遲、調整模型能力與上下文壓縮門檻。門檻控制用戶端何時提前壓縮提示詞，不會提高模型本身的上下文上限。
- **即時拓樸與輸入框狀態列（Composer HUD）** — 在調度中樞查看每段對話使用哪個帳號、選用原因，以及上游實際回覆的模型。分享截圖前，可用頂端的隱私模式隱藏敏感資訊。支援的用戶端也能在輸入框上方顯示輕量狀態列，查看目前路由帳號、剩餘額度、輸出速率與上下文用量，並一鍵最佳化提示詞。
- **用戶端主題廣場與輸入框互動精靈** — 內建社群主題庫 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)，支援一鍵安裝日夜雙模式主題、更新檢查、視覺化微調配色與桌布，以及匯出 `.agtheme`。開啟 Composer HUD 後，主題附帶的互動精靈會在輸入框上緣隨思考、工具呼叫與輸出速率即時互動。可以先逛 [線上主題廣場](https://yuzhiqiang1993.github.io/antigravity-themes/)，或按 [貢獻指南](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.md) 請 AI 協助製作主題並提交 PR。
- **子代理分流，節省主要模型額度** — 調研、瀏覽與審查等子代理任務可改用成本較低的模型。在設定中先指定全域備援策略，也能依角色或精確類型，分別選擇官方預設、沿用主對話模型或指定其他模型。
- **跨用戶端對話整合與 AI 命名** — 將四種用戶端的聊天紀錄整合到同一份可搜尋清單，依專案、來源、上下文用量或清理規則篩選，展開主對話與子代理的呼叫樹並比較開銷。預設標題不夠清楚時，可讓指定模型產生幾個簡短標題供選擇。
- **本機用量、記錄與網路診斷** — 依時段統計 Token 細項，包括一般輸入、快取讀取、回覆輸出與思考推理，並查看快取命中率、預估費用及模型速度比較。自訂或中繼模型也能設定計費單價。請求異常時，可在「呼叫記錄」查看完整請求內容與帳號選擇依據，或執行「網路診斷」，確認問題出在 DNS、直接 TLS 連線還是本機閘道。
- **跨裝置備份與選用的端對端加密同步** — 一鍵同步 Google 帳號池與 BYOK 路由策略，支援本機同步資料夾（iCloud / OneDrive / Syncthing）、GitHub / Gitee 私人儲存庫、S3 相容物件儲存（R2 / OSS / COS / MinIO）及 WebDAV。也能匯出 `.agysync` 單一檔案作為離線備份，合併前會自動保留本機還原副本。
- **背景執行省記憶體，更新驗證簽章** — macOS、Windows、Linux 均支援系統匣選單。開啟輕量模式後，Studio 會釋放主視窗資源，並在 macOS 上隱藏 Dock 圖示。代理與調度仍在背景運作。應用程式內更新會強制驗證 Ed25519 簽章與 SHA-256 摘要，驗證失敗時不會改用未簽章的檔案。

<a name="download"></a>

## 下載

**macOS（Homebrew 一行安裝）**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

或前往 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下載適用於作業系統的安裝檔，並將下列 `<version>` 換成實際版本號。

| 平台 | 安裝檔 | 說明 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | 開啟 DMG，拖入「應用程式」 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 開啟 DMG，拖入「應用程式」 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 按兩下安裝，原生版無需 WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 使用 `.deb`（例如 `linux-x64.deb`），其他發行版使用 `.tar.gz` |

**macOS 首次開啟**

目前版本未經付費 Apple 開發者帳號公證，首次開啟時，macOS 可能顯示「已損毀」或「無法打開」。請先比對 GitHub Releases 安裝檔旁的 SHA-256 摘要，確認檔案完整，將程式拖入「應用程式」後，再於終端機執行下列指令，僅解除這個應用程式的隔離。請勿全域停用 Gatekeeper。

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Windows 安全性提示**

這是免費的個人專案，未購買商用程式碼簽章憑證，Windows 可能顯示下列提示。

- **SmartScreen 顯示「Windows 已保護您的電腦」** — 確認安裝檔來自官方 Release 且摘要相符後，點選「其他資訊」→「仍要執行」。
- **Windows Defender 誤判並隔離** — 先在 PowerShell 執行 `Get-FileHash` 比對 SHA-256，確認相符後，將 `%LOCALAPPDATA%\Programs\Antigravity Studio` 與存放安裝檔的專用下載資料夾，加入 **Windows 安全性 → 病毒與威脅防護 → 管理設定 → 排除項目**。請勿依 ThreatID 全域允許執行。

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Linux 安裝與系統匣**

提供 `x64` 與 `arm64` 的 `.deb` 及 `.tar.gz`。系統匣使用原生桌面選單，GNOME 需啟用 AppIndicator / StatusNotifier 擴充功能才能顯示圖示。

**覆蓋升級前先結束舊版**

系統匣可用時，關閉主視窗後 Studio 仍會在背景執行。手動覆蓋安裝前，請從系統匣選單結束程式並備份重要資料。若系統匣圖示建立失敗，關閉主視窗會直接結束 Studio。

<a name="usage"></a>

## 使用方式

> 帳號池調度、BYOK 模型接入、子代理分流、網路診斷與疑難排解的完整步驟，請參閱線上 [《Antigravity Studio 使用指南》](https://yuzhiqiang1993.github.io/antigravity-studio/)，也可直接閱讀儲存庫中的 [docs/README.md](../docs/README.md)。

**三個步驟開始使用**

1. **加入帳號或模型** — 在「帳號額度」登入或匯入 Google 帳號，啟用帳號池並選擇調度策略。也可在「模型服務」選擇預設，填入 API Key 並啟用需要的模型。
2. **讓用戶端接入代理** — 在「調度中樞」點選對應用戶端的「接入」。使用 Antigravity CLI 時，先複製「啟動命令」，再於終端機執行 `agy-studio`。
3. **傳送訊息確認連線** — 回到用戶端選擇模型並傳送一則訊息，再到「調度中樞」或「呼叫記錄」確認請求是否正常。若提示需要重新啟動用戶端，請先儲存程式碼。

**運作方式**

```text
Antigravity 用戶端 (App / IDE / CLI / VS Code 擴充功能)
                       │
                       ▼  本機請求送往 127.0.0.1:8321（僅監聽環回介面，連接埠可調整）
            Antigravity Studio 本機閘道
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
    官方模型請求                自訂模型請求 (BYOK)
          │                         │
          ▼                         ▼  本機協定轉換與串流觀測
    帳號池調度策略              OpenAI / Anthropic / Gemini /
 (容錯移轉/重設優先/對話綁定/平衡)    DeepSeek / Vertex AI / Ollama ...
          │
          ▼  支援個別帳號的獨立 HTTP / SOCKS5 代理
     Google 官方服務
```

<a name="screenshots"></a>

## 介面截圖

<details>
<summary>調度中樞、Composer HUD 狀態列與系統匣</summary>

![用戶端介面增強功能（Composer HUD）](../img/zh/composer_hud.png)

<p align="center">
  <img src="../img/zh/tray_popover.png" alt="系統匣彈出視窗與輕量模式" width="388">
</p>

</details>

<details>
<summary>帳號額度、調度設定與用戶端帳號切換</summary>

![帳號額度與調度策略](../img/zh/account_quota.png)
![帳號池調度設定](../img/zh/account_pool_relay.png)
![切換用戶端登入帳號](../img/zh/account_switch.png)

</details>

<details>
<summary>模型管理、服務商預設與子代理路由</summary>

![模型管理](../img/zh/model_management.png)
![服務商預設](../img/zh/provider_presets.png)
![依角色設定子代理路由](../img/zh/settings_subagent.png)

</details>

<details>
<summary>跨用戶端對話與 AI 產生標題</summary>

![跨用戶端對話管理](../img/zh/session_management.png)
![AI 產生標題](../img/zh/session_rename_ai.png)

</details>

<details>
<summary>用量統計、呼叫記錄、網路診斷與一般設定</summary>

![用量統計](../img/zh/usage_statistics.png)
![呼叫記錄](../img/zh/activity_logs.png)
![網路診斷](../img/zh/health_doctor.png)
![一般設定](../img/zh/settings_general.png)

</details>

<a name="faq"></a>

## 常見問題

<details>
<summary>預設連接埠 8321 已被占用，該怎麼辦？</summary>

Studio 不會自動更換連接埠，以免影響現有的用戶端設定。請到「設定 → 網路代理」選擇空閒連接埠，再依提示同步更新用戶端的代理設定。仍指向舊連接埠的用戶端將無法連線。

</details>

<details>
<summary>帳號池自動調度與「切換用戶端登入帳號」有什麼差別？</summary>

- **帳號池調度** — 在模型請求送出時選擇帳號，不會變更用戶端目前登入的帳號。遇到流量限制或錯誤時，會嘗試改用池中其他符合條件的帳號，但無法保證每次重試都成功或不中斷。
- **切換用戶端登入帳號** — 直接更新用戶端的本機憑證，並依勾選項目重新啟動 Antigravity App、IDE 或整個 VS Code。CLI 需自行在終端機重開，切換前請先儲存工作。

</details>

<details>
<summary>啟用代理後，為什麼找不到模型或無法傳送請求？</summary>

請依序檢查下列四項。

1. 在「模型服務」確認目標模型已啟用。
2. 在「調度中樞」確認本機代理正在執行，且用戶端已接入目前的連接埠。
3. 確認帳號擁有對應模型的存取權、仍有額度，並查看第三方服務商的連線測試結果。
4. 在「網路診斷」與「呼叫記錄」查看具體錯誤，必要時先儲存工作，再完全重新啟動用戶端。

</details>

<details>
<summary>資料存在哪裡？哪些內容會傳出電腦？</summary>

帳號憑證、設定、用量紀錄與呼叫記錄皆保存在本機，不會經過中繼伺服器。傳出的流量主要包括用戶端的模型請求，透過所選出站代理直接送往 Google 或自行設定的服務商，以及手動觸發 AI 命名或提示詞最佳化時送出的文字。另有版本更新檢查、公告取得、社群主題統計及匿名安裝活躍計數等基本請求，不含帳號憑證或對話內容。分享截圖或匯出的記錄前，請先移除 Token、API Key 與私人資訊，也可直接在「調度中樞」頂端開啟隱私模式。

Antigravity App 的 Composer HUD 預設開啟「下一句預測」。回覆結束後，會自動將目前對話最近最多 3 輪的問答摘錄傳給所選模型，可能消耗額度。可在 HUD 偏好設定中關閉或改用本機模型。

</details>

<a name="contributors"></a>

## 貢獻者

感謝所有透過問題回報、原始碼層級排查、功能建議與社群支持一起打磨 Antigravity Studio 的朋友（依貢獻數量與深度綜合排序）。主題創作者請見 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)。

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">31 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">17 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 個 Issue</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">2 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 個 Issue (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 個 Issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 個 Issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 個 Issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 個 Issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 個 Issue (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 個 Issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 個 Issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 個 Issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 個 Issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 個 Issue (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 個 Issue (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 個 Issue (#97)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 個 Issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 個 Issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 個 Issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

<a name="support"></a>

## 支援

覺得實用的話，歡迎給個 Star。

- **社群主題與投稿** — 瀏覽 [線上主題廣場](https://yuzhiqiang1993.github.io/antigravity-themes/)，或到 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 提交 PR，分享日夜雙模式主題與互動精靈。合併後會自動上架 Studio 主題廣場，並計入社群創作者排行榜。
- **問題回報與建議** — 請在 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) 附上應用程式版本、作業系統版本、重現步驟與移除敏感資訊後的錯誤訊息。請勿公開 Token、API Key 或私人對話。
- **問答與討論** — 公開問答與使用經驗交流請見 [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions)。
- **日常交流** — QQ 群組 `613214996`，提供使用協助與版本通知。

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="GitHub Star 歷史紀錄" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## 授權條款與免責聲明

- **授權條款** — [MIT License](../LICENSE)。
- **免責聲明** — 本工具由獨立第三方開發，與 Google 或 Antigravity 官方無關。請遵守各服務商的使用條款。多帳號調度與獨立出站代理無法繞過服務商的權限、額度及風險控管，也不保證帳號不被停權、服務持續可用或請求不中斷。請自行評估重要帳號與資料的使用風險，並做好備份。
