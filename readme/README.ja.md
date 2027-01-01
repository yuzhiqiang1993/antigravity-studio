<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Antigravity 向けのデスクトップ用マルチアカウントルーティング・ローカルモデルプロキシです。ローカルで動作し、第三者の中継サーバーを使いません。

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · **日本語** · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![リリース](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![ダウンロード](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![ライセンス](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[AI かんたん導入](#ai-setup) · [デモ動画](#demo-video) · [機能](#features) · [テーマギャラリー](https://yuzhiqiang1993.github.io/antigravity-themes/) · [ダウンロード](#download) · [使い方](#usage) · [利用ガイド（英語）](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [スクリーンショット](#screenshots) · [よくある質問](#faq) · [変更履歴](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Antigravity Studio のルーティングハブ画面" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## インストール方法がわからない？下のプロンプトを AI に貼るだけ

以下のプロンプトを端末操作やデスクトップ操作に対応した AI アシスタント（Antigravity、Claude Code、Codex、Cursor など）にそのまま送るだけで、OS と CPU の自動判定、最新版 Antigravity Studio の検証・インストール、AI 制御モジュール（`studioctl`・`SKILL.md`・MCP）の導入、そして初期設定まで案内してくれます：

```text
このパソコンに Antigravity Studio（公式リポジトリ: https://github.com/yuzhiqiang1993/antigravity-studio ）をゼロからダウンロード・インストール・初期設定するのを手伝ってください。自分で配布ページを探さなくて済むよう、各手順をわかりやすく説明してください。

1. OS と CPU アーキテクチャ（macOS Apple Silicon/Intel、Windows x64、Linux x64/ARM64）を確認し、旧バージョンが起動中なら先にトレイから終了するよう案内してください。
2. 利用可能な場合はパッケージマネージャーで最新版を導入・起動してください（sudo、tap の信頼、セキュリティ操作の前には必ず確認を取り、検証の省略や Gatekeeper / Defender の全体無効化は行わないこと）：
   - macOS：Homebrew（`brew`）があれば `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`（Homebrew 導入済みなら `brew upgrade --cask --no-quarantine antigravity-studio`）を優先。利用できない場合は手順 3 へ；
   - Windows：`winget` が利用でき `yuzhiqiang1993.AntigravityStudio` が見つかる場合は `winget install --id yuzhiqiang1993.AntigravityStudio -e` を優先（ハッシュは自動検証されます）。未登録または失敗時は手順 3 へ；
   - Linux（または macOS / Windows のフォールバック）：手順 3 へ。
3. 公式 Release からの直接導入（フォールバック）：公式メタデータ https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json（取得できない場合は https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest ）からインストーラー URL と公式 SHA-256 を確認し、ダウンロード後にローカル SHA-256 を照合（不一致なら即中止）：
   - macOS：DMG をマウントして `/Applications/Antigravity Studio.app` へコピーし、検証と承認後にこのアプリだけ `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"` を実行；
   - Windows：`.exe` インストーラーを実行し、SmartScreen や Defender の警告が出た場合は SHA-256 照合後の安全な許可手順を案内；
   - Linux：Debian/Ubuntu は `.deb`、その他は `.tar.gz` を展開。
4. Studio の AI 制御モジュールをセットアップしてください：
   - 起動した Studio のウェルカム画面（または左サイドバーの「AI アシスタントとガイド」）で「ワンクリック設定」をクリックするよう案内し、`studioctl` と検出済み AI アシスタント（Antigravity / ~/.agents / Claude Code / Codex / Cursor）向け `SKILL.md` を導入してください。MCP 接続が必要な場合は、同じ画面から MCP JSON をコピーして設定する方法を教えてください。
   - 準備できたら `studioctl status --json`（PATH 未反映なら本体バイナリで `ctl status --json`）で接続を確認し、`studioctl update changelog --json` で現在バージョンの主な見どころを簡潔に教えてください。
5. すべて整ったら、次にやるとよいこと（クライアント接続、Google アカウントログインとプール有効化、BYOK モデルの追加、複数アカウント向け独立ブラウザとプロキシ、コミュニティテーマやスプライトの導入など）を一覧で示し、どれから始めるか尋ねて進めてください。パスワード・トークン・API キー・バックアップ用パスフレーズはチャットで求めないでください。無事に完了したら、お気に入り登録用にメインリポジトリとテーマ倉庫 https://github.com/yuzhiqiang1993/antigravity-themes のリンクも添えてください。
```

<a name="demo-video"></a>

## デモ動画

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> 中国語音声による 2 分 18 秒のデモです。4 種のクライアント接続、複数アカウントの自動切り替え、アカウント別プロキシと Google の便利なリンク、DeepSeek / Ollama の BYOK 接続、Composer HUD、クライアント横断のセッション管理、ローカル使用量を紹介します。

<a name="features"></a>

## 機能

- **10 種の表示言語に対応**。簡体字中国語、繁体字中国語、英語、日本語、韓国語、スペイン語、ブラジルポルトガル語、インドネシア語、ベトナム語、ロシア語から選べます。**設定 → 一般設定 → 表示言語**で切り替えると、メインウィンドウ、トレイ、Composer HUD にまとめて反映されます。この設定はモデルの回答言語を変更しません。お知らせは配信者が用意した翻訳を使い、該当する翻訳がない場合は別の言語にフォールバックします。
- **4 種のクライアントに接続**。Antigravity App、Antigravity IDE、Antigravity CLI、VS Code 拡張機能を自動検出し、ローカルプロキシ経由と公式サービスへの直接接続をワンクリックで切り替えます。デスクトップクライアントでは追加の起動引数を設定でき、起動前にノードとモデル一覧を簡易チェックします。
- **レート制限に備えるアカウントプール**。複数の Google アカウントを一元管理し、Gemini と Claude の各プールの 5 時間・週間クォータを確認できます。ルーティング方式は、主アカウント優先のフェイルオーバー、リセットが近いアカウントから使うリセット優先、プロンプトキャッシュを維持するスティッキーセッション、重みに応じて振り分ける負荷分散の 4 種です。切り替えのしきい値は 5 時間・週間の両方に対応します。アカウントごとに HTTP/SOCKS5 送信プロキシを設定でき、一括ウェイクアップと Google の便利なリンク 18 件も使えます。
- **自分の API Key で外部・ローカルモデルを使う BYOK**。30 種以上のプリセットを内蔵しています。OpenAI、Anthropic、Gemini、Vertex AI、DeepSeek、OpenRouter、SiliconFlow、DashScope、Volcengine Ark、Kimi、Zhipu に加え、ローカルの Ollama、LM Studio、vLLM に対応します。Vertex AI ではサービスアカウントの JSON をドロップしてプロジェクトのクレジットを利用できます。応答遅延のテスト、モデルの機能設定、コンテキスト圧縮の準備しきい値調整も可能です。しきい値はクライアントの圧縮タイミングに関わる設定で、モデル自体の上限は増えません。
- **リアルタイムの接続図と Composer HUD**。クライアントのリクエストがどのアカウントに送られたか、その選択理由、実際に応答した上流モデルをルーティングハブで確認できます。ヘッダーのプライバシー保護を使えば、機密情報を隠してスクリーンショットを共有できます。対応クライアントでは入力欄の上にコンパクトなバーを表示し、使用中のアカウント、残りクォータ、出力速度、コンテキスト使用量を確認したり、プロンプトをワンクリックで改善したりできます。
- **クライアントのテーマとインタラクティブなマスコット**。コミュニティの [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) をアプリ内で閲覧できます。ライト／ダーク対応テーマのワンクリックインストール、更新通知、配色・壁紙のリアルタイム調整、`.agtheme` 書き出しに対応します。Composer HUD を有効にすると、テーマに含まれるマスコットが入力欄の上を動き、思考、ツール呼び出し、出力速度に反応します。[オンラインギャラリー](https://yuzhiqiang1993.github.io/antigravity-themes/)で試せます。[投稿ガイド](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md)に沿って AI と制作し、PR で共有することもできます。
- **サブエージェントの振り分けで主力モデルのクォータを節約**。調査、ブラウジング、レビューのすべてを高額なモデルで実行する必要はありません。全体のフォールバック方針を決めたうえで、役割や正確なエージェント種別ごとに、公式の既定モデル、メインセッションと同じモデル、別の固定モデルを指定できます。
- **クライアント横断のセッション管理と AI タイトル生成**。4 種のクライアントの会話を検索できる一覧にまとめ、プロジェクト、取得元、コンテキスト使用量、整理ルールで絞り込めます。親セッションとサブエージェントのツリーを展開し、コストも比較できます。既定のタイトルで内容が分かりにくい場合は、選択したモデルに短い候補を生成させられます。
- **ローカル使用量、ログ、ネットワーク診断**。入力、キャッシュ読み取り、本文出力、推論の Token 数、キャッシュヒット率、推定費用、モデル別の速度を集計します。カスタムモデルや中継モデルの単価も設定できます。リクエストに問題がある場合は「呼び出しログ」で全ペイロードとアカウント選択の判断を確認し、「ネットワーク診断」で DNS、直接 TLS 接続、ローカルゲートウェイのどこに問題があるか調べられます。
- **複数端末のバックアップと任意のエンドツーエンド暗号化同期**。Google アカウントプールと BYOK のルーティング方針を、ローカル同期フォルダー（iCloud / OneDrive / Syncthing）、GitHub または Gitee の非公開リポジトリ、S3 互換ストレージ（R2 / OSS / COS / MinIO）、WebDAV で同期できます。オフラインの `.agysync` アーカイブにも対応し、マージ前には復元用スナップショットを自動作成します。
- **軽快なバックグラウンド動作と署名付き更新**。macOS、Windows、Linux のトレイメニューに対応します。軽量モードを有効にすると、メインウィンドウのリソースを解放し、macOS では Dock アイコンも非表示にします。プロキシとルーティングは引き続き動作します。アプリ内更新では Ed25519 署名と SHA-256 ダイジェストを両方検証し、署名のないバイナリへの切り替えは行いません。

<a name="download"></a>

## ダウンロード

**macOS（Homebrew）**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

または [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) から OS に合うインストーラーを入手してください。`<version>` はリリースタグに置き換えます。

| プラットフォーム | インストーラー | 補足 |
| :--- | :--- | :--- |
| macOS 13+（Apple Silicon） | `Antigravity-Studio-<version>-macos-arm64.dmg` | DMG を開き、アプリケーションフォルダーへドラッグします |
| macOS 13+（Intel） | `Antigravity-Studio-<version>-macos-x64.dmg` | DMG を開き、アプリケーションフォルダーへドラッグします |
| Windows（x64） | `Antigravity-Studio-<version>-windows-x64.exe` | 通常のインストーラーです。ネイティブ版に WebView2 は不要です |
| Linux（x64 / ARM64） · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian/Ubuntu では `.deb`（例 `linux-x64.deb`）、その他では `.tar.gz` を使います |

**macOS で初めて起動する場合**

商用の Apple Developer 証明書による公証を受けていないため、初回起動時に「壊れている」や「開けません」と表示される場合があります。GitHub Releases のファイルに添えられた SHA-256 ダイジェストを照合し、アプリをアプリケーションフォルダーに移してから、このアプリだけの隔離属性を解除してください。Gatekeeper 全体を無効にする必要はありません。

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Windows のセキュリティ警告**

有料のコード署名証明書を使っていない無料の個人プロジェクトのため、次の警告が表示される場合があります。

- **SmartScreen の「Windows によって PC が保護されました」**。リリースのチェックサムと一致することを確認してから、**詳細情報 → 実行**を選びます。
- **Windows Defender による隔離**。先に PowerShell で SHA-256 を確認します。一致した場合は、`%LOCALAPPDATA%\Programs\Antigravity Studio` とインストーラー専用の保存フォルダーを、**Windows セキュリティ → ウイルスと脅威の防止 → 設定の管理 → 除外**に追加します。汎用の ThreatID を全体で許可しないでください。

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Linux のインストールとトレイ**

`x64` と `arm64` 向けに `.deb` と `.tar.gz` を提供しています。トレイはデスクトップのネイティブメニューを使います。GNOME では AppIndicator / StatusNotifier 拡張機能を有効にし、トレイアイコンを表示できる状態にしてください。

**更新前に旧バージョンを終了する**

トレイが利用できる場合、メインウィンドウを閉じても Studio はバックグラウンドで動作します。上書きインストールの前にトレイメニューから終了し、重要なデータをバックアップしてください。トレイアイコンの作成に失敗した場合は、メインウィンドウを閉じると Studio が終了します。

<a name="usage"></a>

## 使い方

> アカウントプール、BYOK、サブエージェントの振り分け、ネットワーク診断、トラブル解決の詳しい手順は、オンラインの[利用ガイド（英語）](https://yuzhiqiang1993.github.io/antigravity-studio/en/)をご覧ください。リポジトリ内の [docs/en/README.md](../docs/en/README.md) でも読めます。

**3 ステップで開始**

1. **アカウントかモデルを追加する**。「アカウント」で Google アカウントにログインするかインポートし、自動切り替えを使う場合はアカウントプールを有効にして方式を選びます。または「モデル」でプリセットを選び、API Key を入力して必要なモデルを有効にします。
2. **クライアントを接続する**。「ルーティングハブ」で対象クライアントのプロキシ接続を有効にします。Antigravity CLI は起動コマンドをコピーし、ターミナルで `agy-studio` を実行します。
3. **メッセージを送って確認する**。クライアントでモデルを選んで送信し、「ルーティングハブ」または「呼び出しログ」で経路を確認します。再起動を求められた場合は、開いているファイルを先に保存してください。

**仕組み**

```text
Antigravity クライアント（App / IDE / CLI / VS Code 拡張機能）
                       │
                       ▼  ローカルリクエストを 127.0.0.1:8321 へ
                       │  （ループバックのみで待ち受け、ポート変更可）
            Antigravity Studio ローカルゲートウェイ
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
     公式モデルの呼び出し          カスタムモデルの呼び出し（BYOK）
          │                         │
          ▼                         ▼  ローカルでのプロトコル変換とストリーミング
   アカウントプールのルーティング   OpenAI / Anthropic / Gemini /
  （障害時切替/リセット優先/固定/分散） DeepSeek / Vertex AI / Ollama ...
          │
          ▼  アカウント別の HTTP / SOCKS5 プロキシ（任意）
     Google 公式 API
```

<a name="screenshots"></a>

## スクリーンショット

<details>
<summary>ルーティングハブ、Composer HUD、システムトレイのポップオーバー</summary>

![クライアントの Composer HUD](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="システムトレイのポップオーバーと軽量モード" width="388">
</p>

</details>

<details>
<summary>アカウントのクォータ、プール設定、クライアントのログインアカウント切り替え</summary>

![アカウントのクォータとルーティング](../img/en/account_quota.png)
![アカウントプール設定](../img/en/account_pool_relay.png)
![クライアントのログインアカウント切り替え](../img/en/account_switch.png)

</details>

<details>
<summary>モデル管理、プロバイダーのプリセット、サブエージェントの振り分け</summary>

![モデル管理](../img/en/model_management.png)
![プロバイダーのプリセット](../img/en/provider_presets.png)
![サブエージェントの役割別ルーティング](../img/en/settings_subagent.png)

</details>

<details>
<summary>クライアント横断のセッション管理と AI タイトル生成</summary>

![クライアント横断のセッション管理](../img/en/session_management.png)
![AI タイトル生成](../img/en/session_rename_ai.png)

</details>

<details>
<summary>使用量統計、呼び出しログ、ネットワーク診断、設定</summary>

![使用量統計](../img/en/usage_statistics.png)
![呼び出しログ](../img/en/activity_logs.png)
![ネットワーク診断](../img/en/health_doctor.png)
![一般設定](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## よくある質問

<details>
<summary>ポート 8321 がすでに使われている場合は？</summary>

Studio はクライアント設定との食い違いを避けるため、別のポートへ自動変更しません。**設定 → ネットワーク**で空いているポートを選び、案内に従ってクライアント側にも反映してください。旧ポートのままのクライアントは接続できません。

</details>

<details>
<summary>アカウントプールのルーティングと、クライアントのログインアカウント切り替えはどう違いますか？</summary>

- **アカウントプールのルーティング**。クライアントのログイン状態を変えず、各リクエストをどのアカウントで処理するか選びます。レート制限やエラー時には条件を満たす別のアカウントを試しますが、再試行によって中断を必ず避けられるとは限りません。
- **クライアントのログインアカウント切り替え**。クライアントのローカル認証情報を更新します。再起動を選択した場合は Antigravity App、IDE、または VS Code のウィンドウ全体を再起動します。CLI は手動で再起動してください。先に作業内容を保存する必要があります。

</details>

<details>
<summary>プロキシを有効にした後、モデルが見つからない、またはリクエストが失敗する場合は？</summary>

次の順に確認してください。

1. 「モデル」で対象モデルが有効になっていることを確認します。
2. 「ルーティングハブ」でローカルプロキシが動作し、クライアントが現在のポートに接続していることを確認します。
3. アカウントの実際のモデルアクセス権、残りクォータ、プロバイダーの接続テスト結果を確認します。
4. 「ネットワーク診断」と「呼び出しログ」で具体的なエラーを調べます。必要な場合は作業を保存してからクライアントを完全に再起動してください。

</details>

<details>
<summary>データはどこに保存され、何が外部へ送信されますか？</summary>

認証情報、設定、使用履歴、ログは端末内に保存され、中継サーバーは使いません。外部へ送信されるのは、クライアントのモデルリクエスト、手動で AI タイトル生成やプロンプト改善を実行した際のテキスト、更新確認・お知らせ・テーマ統計・匿名のアクティブインストール数集計のための軽量なリクエストです。モデルリクエストは、設定した送信プロキシを経由して Google または指定したプロバイダーへ直接送られます。これらの軽量なリクエストに認証情報や会話内容は含まれません。ログやスクリーンショットを共有する前に Token、API Key、個人情報を除去するか、**ルーティングハブ**上部のプライバシー保護を有効にしてください。

Antigravity App の Composer HUD では次のメッセージの予測が既定で有効です。回答後、現在の会話から直近最大 3 往復分の抜粋を選択したモデルに自動送信し、利用枠を消費する場合があります。HUD の設定で無効にするか、ローカルモデルを選べます。

</details>

<a name="contributors"></a>

## コントリビューター

不具合報告、ソースコードレベルの調査、機能提案、コミュニティ支援で Antigravity Studio の改善に協力いただいた皆さまに感謝します（貢献数と内容を総合して並べています）。テーマ作者は [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators) で紹介しています。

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
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">Issue 1件 (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">Issue 1件 (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">Issue 1件 (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">Issue 1件 (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">Issue 1件 (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">Issue 1件 (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">Issue 1件 (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">Issue 1件 (#97)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">Issue 1件 (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">Issue 1件 (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">Issue 1件 (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

<a name="support"></a>

## サポート

役立ったら、Star で応援していただけるとうれしいです。

- **コミュニティのテーマ**。[インタラクティブなテーマギャラリー](https://yuzhiqiang1993.github.io/antigravity-themes/)を閲覧するか、[antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) に PR を送り、ライト／ダーク対応テーマやマスコットを公開できます。マージされたテーマは Studio の「テーマギャラリー」とクリエイターランキングに自動反映されます。
- **不具合や提案**。[GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) にアプリのバージョン、OS のバージョン、再現手順、機密情報を除いたエラーを添えて投稿してください。Token、API Key、非公開の会話内容は投稿しないでください。
- **質問・ディスカッション**。設定の相談や使い方の共有は [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions) へどうぞ。

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Star の推移" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## ライセンスと免責事項

- **ライセンス**。[MIT License](../LICENSE) を適用します。
- **免責事項**。Google または Antigravity の公式とは無関係な、独立した第三者のツールです。各プロバイダーの利用規約を守ってください。アカウントプールやアカウント別プロキシで、プロバイダーのアクセス権、クォータ、不正利用対策を回避することはできません。アカウント停止を防ぐこと、継続的に利用できること、リクエストが中断しないことは保証しません。重要なアカウントとデータはリスクを判断したうえでバックアップしてください。
