<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Google Antigravity 네이티브 데스크톱 컴패니언 &amp; 로컬 BYOK 게이트웨이 — App · IDE · CLI · VS Code 지원.**

컨텍스트 손실 없이 DeepSeek · Claude · 로컬 Ollama 를 네이티브 클라이언트에 직접 연결 · 실시간 Composer HUD, 듀얼 모드 테마 &amp; 픽셀 스프라이트 · 단일 계정 바로 사용 가능(다중 계정 풀은 선택) · 100% 로컬, 중계 서버 없음.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · **한국어**<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![릴리스](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![다운로드](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![라이선스](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![플랫폼](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[핵심 기능](#features) · [설치](#download) · [AI 간편 설치](#ai-setup) · [테마 갤러리](https://yuzhiqiang1993.github.io/antigravity-themes/) · [가이드 (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [빠른 시작](#usage) · [데모 영상](#demo-video) · [FAQ](#faq) · [변경 이력](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="실시간 Composer HUD 및 인터랙티브 픽셀 스프라이트" width="100%"><br/>
      <sub><b>실시간 Composer HUD &amp; 픽셀 스프라이트</b> · 사고/도구 호출/출력 속도에 반응하며 잔여 쿼터·캐시율·TTFT/TPS·컨텍스트 내역 표시</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="서브에이전트 실행 시 1:1 미니 스프라이트 스쿼드" width="100%"><br/>
      <sub><b>1:1 서브에이전트 스프라이트 스쿼드</b> · 서브에이전트 실행에 맞춰 미니 클론 등장, JavaScript 없는 선언형 스킨 지원</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34개 이상의 내장 모델 프리셋 (BYOK)" width="100%"><br/>
      <sub><b>34+ 모델 프리셋 네이티브 선택기 연동 (BYOK)</b> · DeepSeek / Claude / Vertex AI / Ollama 를 대화 중간에 컨텍스트 유지하며 전환</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="커뮤니티 듀얼 모드 테마 스토어" width="100%"><br/>
      <sub><b>듀얼 모드 테마 &amp; 컬러 워크숍</b> · 21+ 라이트/다크 테마 및 <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">웹 쇼케이스</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Antigravity Studio 네이티브 허브" width="100%">
      </picture><br/>
      <sub><b>4개 클라이언트 통합 네이티브 허브</b> · 순수 Go + MyGo (WebView2 불필요), App / IDE / CLI / VS Code 통합 연결</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="로컬 사용량 및 비용 분석" width="100%"><br/>
      <sub><b>로컬 사용량 &amp; 비용 분석</b> · 토큰 내역, 캐시 적중률, 예상 비용, 클라이언트별 분포</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## 핵심 기능

- **외부 및 로컬 모델을 네이티브 Antigravity 에 직접 연결 (BYOK)** — OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu 및 로컬 Ollama / LM Studio / vLLM(34 프리셋 + 커스텀)을 네이티브 모델 선택기에 바로 추가합니다. 대화 중 모델을 바꿔도 컨텍스트와 네이티브 도구가 유지되며 서브에이전트와 PolicyGuardian 을 저렴하거나 로컬인 모델로 분산할 수 있습니다.
- **실시간 Composer HUD, 커뮤니티 테마 &amp; 픽셀 스프라이트** — 입력창 위에 경량 HUD 를 붙여 라우팅, 5시간/주간 쿼터, TTFT/TPS, 캐시 적중률, 컨텍스트 분석, 프롬프트 다듬기, 다음 입력 예측(App)을 제공합니다. [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) 듀얼 모드 테마와 제로 JS 스프라이트, 실험 플래그 토글을 내장했습니다.
- **단일 계정 부담 없음, 다중 계정은 선택 사항** — 단일 계정이라면 계정 풀을 끈 채로 BYOK·HUD·테마·세션·통계를 모두 사용할 수 있습니다. 다중 계정 관리 시 로컬 Vault(비밀번호·실시간 2FA), 계정별 격리 브라우저(프록시·지역·지문) 및 4가지 자동 스케줄링을 지원합니다.
- **4개 클라이언트 통합, E2EE 동기화 &amp; AI 제어면** — 순수 Go + MyGo 네이티브 앱(저메모리, 10개 언어). 4개 클라이언트 세션 검색·핸드오프, Argon2id + XChaCha20-Poly1305 암호화 동기화, `studioctl` + `SKILL.md` / stdio MCP 원클릭 설치를 지원합니다.

<a name="download"></a>

## 설치

### 방법 1: 패키지 매니저 (권장)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### 방법 2: AI 어시스턴트에게 설치 맡기기

터미널 실행이 가능한 AI 어시스턴트(Antigravity, Claude Code, Codex, Cursor 등)에 아래 짧은 프롬프트를 보내세요([상세 가이드](../docs/en/AI_INSTALL.md)):

```text
이 컴퓨터에 Antigravity Studio(https://github.com/yuzhiqiang1993/antigravity-studio)를 설치하고 초기 설정해 주세요.
먼저 docs/en/AI_INSTALL.md 를 읽고 Homebrew / WinGet 을 우선 사용(불가 시 공식 Release SHA-256 검증 설치)하며 각 단계를 쉽게 설명해 주세요.
sudo 나 보안 권한 팝업 전에는 먼저 물어보고, 채팅에서 비밀번호·토큰·API 키를 요구하지 마세요.
```

### 방법 3: 수동 다운로드

[GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)에서 OS 에 맞는 설치 파일을 내려받으세요(`<version>` 을 실제 버전으로 교체):

| 플랫폼 | 설치 파일 | 비고 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | DMG 열기 후 Applications 로 이동 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | 동일 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | WebView2 불필요 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian/Ubuntu 는 `.deb`, 기타는 `.tar.gz` |

<details>
<summary><b>수동 설치 시 보안 경고, Linux 트레이 및 덮어쓰기 업그레이드 안내</b></summary>

개인 무료 미서명 빌드이므로 Homebrew / WinGet 을 권장합니다. 수동 설치 전 Release 의 SHA-256 을 확인하세요:

- **macOS**: 검증 후 이 앱에만 격리 해제: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256` 검증 후 SmartScreen **추가 정보 → 실행** 또는 `%LOCALAPPDATA%\Programs\Antigravity Studio` 만 예외 추가.
- **Linux**: GNOME 에서는 AppIndicator 확장을 활성화하세요. 수동 재설치 전 트레이 메뉴에서 기존 앱을 종료하세요.

</details>

<a name="usage"></a>

## 빠른 시작

> 전체 가이드: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **원하는 항목 준비**: **Models** 에서 모델 프리셋 추가, 또는 **Customize** 에서 테마·스프라이트 선택(단일 계정이면 계정 풀 꺼두기).
2. **클라이언트 연결**: **Gateway Hub** 에서 사용할 클라이언트를 **Connect**(CLI 는 `agy-studio` 실행).
3. **바로 사용**: 네이티브 클라이언트 모델 선택기에서 모델을 고르고 HUD 및 로그에서 실시간 확인.

<a name="demo-video"></a>

## 데모 영상

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## 추가 스크린샷

<details>
<summary>전체 스크린샷 펼치기 (HUD, 모델, Vault, 격리 브라우저, 세션, 암호화 동기화)</summary>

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

## 자주 묻는 질문

<details>
<summary>Google 계정이 하나뿐이어도 BYOK, HUD, 테마를 쓸 수 있나요?</summary>

네. 다중 계정 풀은 선택 기능입니다. 풀을 끄면 현재 로그인 계정을 그대로 유지하면서 BYOK, Composer HUD, 테마·스프라이트, 세션 관리와 로컬 통계를 모두 사용할 수 있습니다.

</details>

<details>
<summary>데이터는 어디에 저장되나요?</summary>

인증 정보, 설정, 사용 기록과 로그는 모두 로컬 컴퓨터에 저장되며 중계 서버를 거치지 않습니다.

</details>

## 기여자

버그 제보, 원인 분석 및 아이디어를 나누어 주신 모든 분들께 감사드립니다. 테마 제작자는 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)에서 확인하세요.

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">이슈 31건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">이슈 17건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">이슈 5건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">이슈 3건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">이슈 3건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">이슈 2건</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">이슈 2건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">이슈 3건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">이슈 2건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">이슈 2건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">이슈 4건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">이슈 1건 (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">이슈 3건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">이슈 1건 (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">이슈 1건 (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">이슈 1건 (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">이슈 2건</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">이슈 1건 (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">이슈 1건 (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">이슈 1건 (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">이슈 1건 (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">이슈 1건 (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">이슈 1건 (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">이슈 1건 (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">이슈 1건 (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">이슈 1건 (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">이슈 1건 (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">이슈 1건 (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## 지원 및 라이선스

- 도움이 되셨다면 Star 를 눌러 주세요. 테마 제출은 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), 버그 제보는 [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) 를 이용해 주세요.
- **라이선스**: [MIT License](../LICENSE). Google 및 Antigravity 공식과 무관한 독립 서드파티 도구입니다.
