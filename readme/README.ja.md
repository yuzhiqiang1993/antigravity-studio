<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Google Antigravity 向けネイティブデスクトップコンパニオン＆ローカル BYOK ゲートウェイ — App・IDE・CLI・VS Code 対応。**

DeepSeek・Claude・ローカル Ollama をコンテキストを保ったままネイティブクライアントへ接続 · ライブ Composer HUD・デュアルモードテーマ＆ドット絵スプライト · 単一アカウントでそのまま利用可能（複数アカウント切替は任意） · 完全ローカル・中継サーバーなし。

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · **日本語** · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![リリース](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![ダウンロード](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![ライセンス](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![対応 OS](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[主な特徴](#features) · [インストール](#download) · [AI かんたん導入](#ai-setup) · [テーマギャラリー](https://yuzhiqiang1993.github.io/antigravity-themes/) · [ガイド (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [クイックスタート](#usage) · [デモ動画](#demo-video) · [よくある質問](#faq) · [変更履歴](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="ライブ Composer HUD とリアクティブなドット絵スプライト" width="100%"><br/>
      <sub><b>ライブ Composer HUD &amp; ドット絵スプライト</b> · 思考・ツール呼び出し・生成速度に連動し、残枠・キャッシュ率・TTFT/TPS・コンテキスト内訳を表示</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="サブエージェント実行時に 1:1 で現れるミニスプライト部隊" width="100%"><br/>
      <sub><b>1:1 サブエージェント部隊</b> · サブエージェント稼働に合わせてミニ分身が巡回、JavaScript ゼロでカスタムスキン対応</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34 種類以上の内蔵プロバイダープリセット (BYOK)" width="100%"><br/>
      <sub><b>34+ モデルプリセットをネイティブ選択欄へ (BYOK)</b> · DeepSeek / Claude / Vertex AI / Ollama を会話途中でそのまま切替</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="コミュニティ製デュアルモードテーマストア" width="100%"><br/>
      <sub><b>デュアルモードテーマ &amp; 配色工房</b> · 21+ のライト／ダーク対応テーマと <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">Web ギャラリー</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Antigravity Studio ネイティブハブ画面" width="100%">
      </picture><br/>
      <sub><b>4 クライアント統合ネイティブハブ</b> · Go + MyGo（WebView2 不要）で App / IDE / CLI / VS Code を一括接続</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="ローカル使用量・キャッシュ節約・コスト分析" width="100%"><br/>
      <sub><b>ローカル使用量 &amp; コスト分析</b> · トークン内訳・キャッシュヒット率・推定コスト・クライアント別集計</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## 主な特徴

- **外部・ローカルモデルをネイティブ Antigravity へ直結 (BYOK)** — OpenAI、Anthropic、Gemini、Vertex AI、DeepSeek、OpenRouter、SiliconFlow、Kimi、Zhipu、ローカルの Ollama / LM Studio / vLLM（34 プリセット＋カスタム）をそのまま標準のモデル選択メニューに追加。会話履歴やネイティブツールを失わずに途中でモデルを切り替えられ、サブエージェントや PolicyGuardian を安価／ローカルモデルへ逃がせます。
- **ライブ Composer HUD・コミュニティテーマ・ドット絵スプライト** — 入力欄の上部に軽量バーを常駐させ、ルート・5時間/週間残枠・TTFT/TPS・キャッシュ率・コンテキスト内訳を可視化。ワンクリックプロンプト改善や次メッセージ予測（App）、[antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) のライト／ダークテーマ＆ゼロ JS スプライト、実験フラグ管理も内蔵。
- **単一アカウントでも軽快、複数アカウント運用は任意** — 1 アカウント運用ならプール機能をオフにするだけで全機能を利用可能。複数アカウント時はローカル Vault（パスワード・2FA・メモ）、アカウント別隔離ブラウザ（プロキシ・地域・指紋）、4 種の自動スケジューリングを任意で利用できます。
- **4 クライアント統一・E2EE 同期・ローカル AI 制御面** — Pure Go + MyGo ネイティブアプリ（低メモリ・10 言語対応）。4 端横断のセッション検索・引き継ぎ、Argon2id + XChaCha20-Poly1305 暗号化同期、`studioctl` CLI + `SKILL.md` / stdio MCP による AI 自律セットアップ＆診断に対応。

<a name="download"></a>

## インストール

### 方法 1: パッケージマネージャー（推奨）

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### 方法 2: AI アシスタントに任せる

端末操作できる AI（Antigravity / Claude Code / Codex / Cursor など）に以下を送るだけです（詳細手順: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md)）：

```text
このパソコンに Antigravity Studio（https://github.com/yuzhiqiang1993/antigravity-studio）をインストールして初期設定してください。
先に docs/en/AI_INSTALL.md を読み、Homebrew / WinGet を優先し（使えない場合は公式 Release の SHA-256 を検証して導入）、各ステップをわかりやすく説明してください。
sudo や権限確認の前には必ず確認を取り、パスワード・トークン・API キーはチャットで聞かないでください。
```

### 方法 3: 手動ダウンロード

[GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) から環境に合ったパッケージを取得してください（`<version>` は対象バージョンに置換）：

| OS | ファイル | 備考 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | DMG を開き Applications へ移動 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 同上 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | WebView2 不要 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian/Ubuntu は `.deb`、その他は `.tar.gz` |

<details>
<summary><b>手動導入時の初回セキュリティ警告・Linux トレイ・上書き更新について</b></summary>

個人開発の未署名ビルドのため Homebrew / WinGet を推奨します。手動導入時は SHA-256 を検証してください：

- **macOS**：検証後にこのアプリのみ隔離属性を解除：`sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**：`Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256` で検証後、SmartScreen の「詳細情報 → 実行」または `%LOCALAPPDATA%\Programs\Antigravity Studio` のみ除外設定。
- **Linux**：GNOME では AppIndicator 拡張を有効にしてください。手動上書き前にはトレイから旧版を終了してください。

</details>

<a name="usage"></a>

## クイックスタート

> 詳細ガイド: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **必要な機能だけ設定**：**Models** で外部/ローカルモデルを追加するか、**Customize** でテーマ＆スプライトを選択（1 アカウント時はアカウントプールをオフのまま利用可能）。
2. **クライアントを接続**：**Gateway Hub** から対象クライアントを **Connect**（CLI は `agy-studio` を実行）。
3. **通常通りチャット**：ネイティブ選択欄でモデルを選び、HUD やアクティビティログで動作を確認。

<a name="demo-video"></a>

## デモ動画

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## その他のスクリーンショット

<details>
<summary>すべての画面プレビューを開く（HUD・モデル・Vault・隔離ブラウザ・セッション・暗号化同期）</summary>

![Composer HUD](../img/en/composer_hud.png)
![Model management](../img/en/model_management.png)
![Subagent routing](../img/en/settings_subagent.png)
![Account quotas](../img/en/account_quota.png)
![Account Vault](../img/en/account_vault.png)
![Browser profiles](../img/en/browser_profiles.png)
![Sessions](../img/en/session_management.png)
![Activity logs](../img/en/activity_logs.png)
![Backup & Sync](../img/en/backup_sync.png)

</details>

<a name="faq"></a>

## よくある質問

<details>
<summary>Google アカウントが 1 つだけでも BYOK・HUD・テーマを使えますか？</summary>

はい。アカウントプールは任意機能です。オフにすればサインイン済みアカウントをそのまま使いつつ、BYOK・Composer HUD・テーマ＆スプライト・セッション管理・ローカル統計をすべて利用できます。

</details>

<details>
<summary>データはどこに保存されますか？</summary>

認証情報・設定・使用履歴・ログはすべてローカルに保存され、中継サーバーは経由しません。

</details>

## コントリビューター

バグ報告・診断・機能提案で Antigravity Studio を支えてくださった皆様に感謝します。テーマ作者は [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators) に掲載しています。

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">Issue 31件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">Issue 17件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">Issue 5件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">Issue 3件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">Issue 3件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">Issue 2件</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">Issue 2件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">Issue 3件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">Issue 2件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">Issue 2件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">Issue 4件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">Issue 1件 (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">Issue 3件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">Issue 1件 (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">Issue 1件 (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">Issue 1件 (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">Issue 2件</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">Issue 1件 (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">Issue 1件 (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">Issue 1件 (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">Issue 1件 (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">Issue 1件 (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">Issue 1件 (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">Issue 1件 (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">Issue 1件 (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">Issue 1件 (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">Issue 1件 (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">Issue 1件 (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## サポート &amp; ライセンス

- お役に立ったら Star をお願いします。テーマ投稿は [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)、不具合報告は [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) へ。
- **ライセンス**：[MIT License](../LICENSE)。Google および Antigravity 公式とは無関係の独立したサードパーティ製ツールです。
