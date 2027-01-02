<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Google Antigravity 的原生增強伴侶與本機模型閘道 — 涵蓋 App、IDE、CLI 與 VS Code。**

原生用戶端直接接入 DeepSeek / Claude / Ollama 且不遺失上下文 · 即時輸入框 HUD、雙模式主題與像素精靈 · 單帳號直接使用，多帳號調度預設可選 · 純本機執行，無中繼伺服器。

[简体中文](../README.md) · [English](README.en.md) · **繁體中文** · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![版本](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![下載次數](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![授權條款](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![平台](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![主題廣場](https://img.shields.io/badge/%E4%B8%BB%E9%A1%8C%E5%BB%A3%E5%A0%B4-antigravity--themes-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[核心亮點](#features) · [快速安裝](#download) · [AI 一鍵安裝](#ai-setup) · [主題廣場](https://yuzhiqiang1993.github.io/antigravity-themes/) · [使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/) · [快速上手](#usage) · [功能示範](#demo-video) · [常見問題](#faq) · [更新紀錄](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="原生輸入框即時 HUD 與像素精靈狀態聯動" width="100%"><br/>
      <sub><b>原生輸入框 HUD &amp; 互動像素精靈</b> · 思考、呼叫工具、飆速輸出即時反應，同畫面查看餘額、快取命中、速率與上下文占比</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="派發子代理時 1:1 出現迷你像素精靈小隊" width="100%"><br/>
      <sub><b>1:1 子代理像素小隊</b> · 派發子代理時自動冒出迷你分身巡邏，支援零 JS 宣告式自製外觀</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/zh/provider_presets.png" alt="34 個內建模型供應商預設（BYOK）" width="100%"><br/>
      <sub><b>34+ 模型預設直入原生清單（BYOK）</b> · DeepSeek / Claude / Vertex AI / Ollama 原地切換模型不遺失上下文</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/zh/customize_themes.png" alt="社群雙模式主題廣場與像素精靈" width="100%"><br/>
      <sub><b>社群雙模式主題 &amp; 取色工坊</b> · 21+ 日夜雙模式主題一鍵安裝，支援 <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">線上廣場試玩</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/zh/overview-dark.png">
        <img src="../img/zh/overview.png" alt="Antigravity Studio 四端統一原生中樞" width="100%">
      </picture><br/>
      <sub><b>四端統一原生桌面中樞</b> · 純 Go + MyGo（無 WebView2），一頁接管 App / IDE / CLI / VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/zh/usage_statistics.png" alt="本機用量統計、快取節省與花費追蹤" width="100%"><br/>
      <sub><b>本機用量與花費統計</b> · Token 拆解、快取命中率、估算費用與分端占比</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## 核心亮點

- **把外部與本機模型直接接進原生 Antigravity（BYOK）**：內建 34 個常見預設 + 自訂入口（DeepSeek、OpenAI、Anthropic、Gemini、Vertex AI、OpenRouter、SiliconFlow、百煉、Kimi、智譜，以及本機 Ollama / LM Studio / vLLM），直接出現在原生模型下拉選單；同一段對話隨時原地切換模型，完整保留上下文與原生工具，並支援將子代理與 PolicyGuardian 分流給便宜或本機模型。
- **即時輸入框 HUD、社群主題與互動像素精靈**：在輸入框上方掛載輕量狀態列，即時查看目前路由、5 小時／每週餘額、首字與輸出速率、快取命中與上下文拆解，內建一鍵潤飾提示詞與下一句預測（App）；內建 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 雙模式主題廣場、照片取色工坊與零 JS 像素精靈，並可管理 App 實驗開關。
- **單帳號零負擔，多帳號按需開啟**：只有一個 Google 帳號？關閉帳號池即可照常使用 BYOK、HUD、主題、會話與用量統計；管理多帳號時，提供本機密碼本（密碼、即時 2FA、冷靜期）、一帳號一隔離瀏覽器（獨立代理、區域、指紋）與可選的四種調度策略（故障轉移、重置優先、黏性會話、負載均衡）。
- **四端統一、端對端加密同步與 AI 控制面**：純 Go + MyGo 原生桌面應用（低記憶體無 WebView2，支援 10 種語言），涵蓋 App、IDE、CLI 與 VS Code 擴充套件；跨端搜尋與接力會話、支援 Argon2id + XChaCha20-Poly1305 加密同步，並可一鍵安裝 `studioctl` + `SKILL.md` / MCP 交給本機 AI 助手代為設定與排錯。

<a name="download"></a>

## 快速安裝

### 方式一：套件管理員一行安裝（推薦）

**macOS（Homebrew）**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows（WinGet）**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### 方式二：發一句話讓 AI 幫你裝

將下面這段直接傳給任意支援終端機的 AI 助手（Antigravity、Claude Code、Codex、Cursor 等），完整執行步驟見 [docs/AI_INSTALL.md](../docs/AI_INSTALL.md)：

```text
請幫我安裝並設定本機的 Antigravity Studio（https://github.com/yuzhiqiang1993/antigravity-studio）。
先閱讀儲存庫內的 docs/AI_INSTALL.md，優先透過 Homebrew / WinGet 安裝（無法使用時核對官方 SHA-256 直裝），全程用白話告訴我進度。
涉及 sudo 或系統權限視窗前先詢問我，不要在對話中向我索取密碼、Token 或 API Key。
```

### 方式三：手動下載安裝檔

前往 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下載對應系統的安裝檔（`<version>` 請換成實際版本號）：

| 平台 | 安裝檔 | 說明 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | 開啟 DMG，拖入「應用程式」 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 開啟 DMG，拖入「應用程式」 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 雙擊安裝，無需 WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`，其餘發行版用 `.tar.gz` |

<details>
<summary><b>手動安裝首次放行、Linux 系統匣與覆蓋升級說明</b></summary>

個人免費建置未購商業簽章，建議優先使用 Homebrew / WinGet，或核對 Release 頁 SHA-256 後放行：

- **macOS 提示「已損毀」或「無法開啟」**：核對 SHA-256 並移入「應用程式」後，僅針對該應用移除隔離旗標：
  ```bash
  sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
  ```
- **Windows SmartScreen / Defender 提示**：先驗證雜湊，SmartScreen 點「其他資訊 → 仍要執行」；如遭誤隔離，僅將 `%LOCALAPPDATA%\Programs\Antigravity Studio` 加入排除項目：
  ```powershell
  Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
  ```
- **Linux 系統匣**：GNOME 桌面請安裝 AppIndicator / StatusNotifier 擴充套件。
- **手動覆蓋升級前請先退出舊版**：請從系統匣選單退出舊版後再安裝；應用內更新會自動驗證 Ed25519 簽章與 SHA-256。

</details>

<a name="usage"></a>

## 快速上手

> 完整圖文說明請見 [線上使用指南](https://yuzhiqiang1993.github.io/antigravity-studio/)（本機版：[docs/README.md](../docs/README.md)）。

1. **按需準備一項**：到「模型服務」選用預設填入 API Key / 本機位址啟用模型，或在「應用定制」挑選主題與像素精靈；單帳號可直接關閉多號池調度。
2. **接入用戶端**：在「調度中樞」點選對應客戶端的「接入」（CLI 複製啟動命令執行 `agy-studio`）。
3. **切回用戶端開始對話**：在原生下拉清單選取模型，即可於輸入框 HUD 與調度中樞即時檢視路由與消耗。

<a name="demo-video"></a>

## 功能示範

https://github.com/user-attachments/assets/56421265-6e84-4f2f-b978-e81ce126fbb6

<details>
<summary>27 秒英文無聲快覽（Composer HUD、社群主題精靈、34+ BYOK 預設與用量統計）</summary>

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

</details>

<a name="screenshots"></a>

## 更多介面截圖

<details>
<summary>展開檢視全部功能截圖（HUD 拆解、模型分流、帳號密碼本、隔離瀏覽器、會話與同步）</summary>

![Composer HUD](../img/zh/composer_hud.png)
![模型管理](../img/zh/model_management.png)
![子代理分流](../img/zh/settings_subagent.png)
![帳號額度](../img/zh/account_quota.png)
![帳號密碼本](../img/zh/account_vault.png)
![隔離瀏覽器](../img/zh/browser_profiles.png)
![跨端會話](../img/zh/session_management.png)
![呼叫日誌](../img/zh/activity_logs.png)
![加密同步](../img/zh/backup_sync.png)

</details>

<a name="faq"></a>

## 常見問題

<details>
<summary>只有一個 Google 帳號，也能只用 BYOK、HUD 和主題精靈嗎？</summary>

可以。多帳號池調度預設完全可選，關閉後用戶端直用目前登入帳號，其餘所有功能均正常運作。

</details>

<details>
<summary>資料存在哪裡？哪些內容會離開本機？</summary>

帳號憑證、密碼本、設定與日誌全部保留在本機，沒有中繼伺服器。離開本機的僅限模型請求、你主動觸發的 AI 標題／提示詞潤飾，以及輕量更新檢查、主題統計與匿名裝機計數（不含憑證與聊天內容）。

</details>

## 貢獻者

感謝所有透過問題回報、原始碼排查與建議協助打磨 Antigravity Studio 的朋友。主題創作者請見 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)。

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
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 個 Issue (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 個 Issue (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 個 Issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 個 Issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 個 Issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 個 Issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 個 Issue (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 個 Issue (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 個 Issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 個 Issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 個 Issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## 支援與授權

- 覺得好用，歡迎點一顆 Star；主題投稿請見 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)，問題回饋請至 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)。
- **授權條款**：[MIT License](../LICENSE)。獨立第三方工具，與 Google 或 Antigravity 官方無關，請遵守各供應商使用條款。
