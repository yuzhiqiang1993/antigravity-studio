<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Antigravity용 데스크톱 다중 계정 라우팅 및 로컬 모델 프록시 도구입니다. 중계 서버 없이 내 컴퓨터에서 실행됩니다.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · **한국어**<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![최신 버전](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![다운로드](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![라이선스](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[AI 원클릭 설치](#ai-setup) · [기능 영상](#demo-video) · [주요 기능](#features) · [테마 갤러리](https://yuzhiqiang1993.github.io/antigravity-themes/) · [다운로드](#download) · [사용법](#usage) · [사용 설명서(영어)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [스크린샷](#screenshots) · [자주 묻는 질문](#faq) · [변경 내역](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Antigravity Studio 라우팅 허브 미리보기" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## 다운로드·설치가 막막하신가요? 아래 프롬프트를 AI에게 붙여 넣으세요

아래 프롬프트를 터미널이나 데스크톱 제어가 가능한 AI 도우미(Antigravity, Claude Code, Codex, Cursor 등)에 그대로 보내면 OS·CPU 자동 확인부터 최신 Antigravity Studio 검증 및 설치, AI 제어 모듈(`studioctl`, `SKILL.md`/MCP) 준비, 초기 설정 안내까지 한 번에 도와줍니다.

```text
이 컴퓨터에 Antigravity Studio(공식 저장소: https://github.com/yuzhiqiang1993/antigravity-studio )를 처음부터 다운로드·설치·설정할 수 있도록 도와주세요. 제가 직접 릴리스 페이지를 찾지 않도록 각 단계를 쉽게 설명해 주세요.

1. 제 운영체제와 CPU 아키텍처(macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64)를 확인하고, 이전 버전이 실행 중이면 트레이에서 먼저 종료하도록 안내해 주세요.
2. 가능하면 패키지 관리자로 최신 공식 버전을 설치·실행해 주세요(sudo, tap 신뢰, 보안 권한 변경 전에는 반드시 제 동의를 구하고, 해시 검증 생략이나 Gatekeeper / Defender 전체 해제는 금지):
   - macOS: Homebrew(`brew`)가 설치되어 있으면 `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio`(이미 Homebrew로 설치했다면 `brew upgrade --cask --no-quarantine antigravity-studio`)를 우선 사용; 없거나 실패하면 3단계로 이동;
   - Windows: `winget`이 사용 가능하고 `yuzhiqiang1993.AntigravityStudio`가 검색되면 `winget install --id yuzhiqiang1993.AntigravityStudio -e`를 우선 사용(해시 자동 검증); 아직 등록되지 않았거나 실패하면 3단계로 이동;
   - Linux(또는 macOS / Windows 대체 경로): 3단계로 이동.
3. 공식 Release 직접 설치(대체 경로): 공식 메타데이터 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json(접속 불가 시 https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest )에서 설치 파일 주소와 공식 SHA-256 해시를 확인해 다운로드하고 로컬 SHA-256을 대조하세요(불일치 시 즉시 중단):
   - macOS: DMG를 마운트해 `/Applications/Antigravity Studio.app`으로 복사하고, 해시 확인과 제 동의 후 이 앱에만 `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"` 실행;
   - Windows: `.exe` 설치 프로그램 실행, SmartScreen 또는 Defender 경고가 뜨면 공식 SHA-256 확인 후 안전하게 허용하는 방법 안내;
   - Linux: Debian/Ubuntu는 `.deb` 설치, 그 외 배포판은 `.tar.gz` 압축 해제.
4. Studio의 AI 제어 모듈 리소스를 설치·연결해 주세요:
   - 실행된 Studio의 환영 화면(또는 왼쪽 사이드바의 「AI 도우미 및 가이드」)에서 원클릭 설정을 눌러 `studioctl`과 감지된 로컬 AI 도우미(Antigravity / ~/.agents / Claude Code / Codex / Cursor)용 `SKILL.md`를 설치하도록 안내해 주세요. MCP 연동이 필요하면 같은 화면에서 MCP JSON을 복사해 적용하는 방법도 알려 주세요.
   - 완료 후 `studioctl status --json`(PATH에 없으면 설치된 앱 바이너리로 `ctl status --json`)을 실행해 로컬 제어면 연결을 확인하고, `studioctl update changelog --json`으로 현재 버전의 핵심 변경 사항을 짧게 요약해 주세요.
5. 준비가 끝나면 현재 상태에 따라 다음으로 할 만한 작업(클라이언트 연결, Google 계정 로그인 및 풀 활성화, BYOK 모델 추가, 다중 계정 독립 브라우저/프록시 설정, 커뮤니티 테마와 스프라이트 구경 등)을 안내하고 무엇부터 할지 물어본 뒤 함께 진행해 주세요. 채팅에서 비밀번호, 토큰, API 키, 백업 암호를 요구하지 마세요. 설치와 설정이 잘 끝나면 즐겨찾기할 수 있게 메인 저장소와 커뮤니티 테마 저장소 https://github.com/yuzhiqiang1993/antigravity-themes 링크도 함께 알려 주세요.
```

<a name="demo-video"></a>

## 기능 영상

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> 2분 18초 분량의 중국어 설명 영상입니다. 네 가지 클라이언트 연결, 다중 계정 자동 전환, 계정별 프록시와 Google 바로가기, DeepSeek / Ollama BYOK 연동, Composer HUD, 클라이언트 통합 세션과 로컬 사용량을 소개합니다.

<a name="features"></a>

## 주요 기능

- **10가지 UI 언어** 중국어 간체, 중국어 번체, 영어, 일본어, 한국어, 스페인어, 브라질 포르투갈어, 인도네시아어, 베트남어, 러시아어를 지원합니다. **설정 → 일반 설정 → 표시 언어**에서 언어를 바꾸면 메인 창, 트레이, Composer HUD에 함께 적용됩니다. 이 설정은 모델의 응답 언어를 변경하지 않습니다. 공지 사항은 게시자가 제공한 번역을 사용하며, 해당 언어가 없으면 제공된 다른 언어로 표시될 수 있습니다.
- **네 가지 클라이언트 연결** Antigravity App, Antigravity IDE, Antigravity CLI, VS Code 확장 프로그램을 자동으로 감지합니다. 한 번의 클릭으로 로컬 프록시에 연결하거나 공식 서비스 직접 연결로 복원할 수 있습니다. 데스크톱 클라이언트는 추가 실행 인수를 지원하며, 시작 전에 노드와 모델 목록을 간단히 점검합니다.
- **요청 제한에 대응하는 다중 계정 풀** 여러 Google 계정을 한곳에서 관리하고 Gemini와 Claude 풀의 5시간 및 주간 할당량을 확인합니다. 기본 계정 우선 장애 조치, 초기화가 빠른 계정을 먼저 쓰는 초기화 우선, 프롬프트 캐시를 유지하는 고정 세션, 가중치 기반 부하 분산 중에서 선택할 수 있습니다. 계정 전환 기준은 5시간 및 주간 할당량을 함께 확인합니다. 계정마다 별도의 HTTP/SOCKS5 아웃바운드 프록시를 지정할 수 있으며, 일괄 깨우기와 Google 바로가기 18개도 제공합니다.
- **직접 가져온 API 키로 모델 연결(BYOK)** OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu와 로컬 Ollama, LM Studio, vLLM을 포함해 30개 이상의 프리셋을 제공합니다. Vertex AI는 서비스 계정 JSON을 끌어 놓아 프로젝트 크레딧을 사용할 수 있습니다. 지연 시간 측정, 모델 기능 조정, 컨텍스트 압축 임계값 설정도 지원합니다. 압축 임계값은 클라이언트의 압축 시점을 앞당기며 모델의 실제 컨텍스트 한도를 늘리지는 않습니다.
- **실시간 라우팅 구조와 Composer HUD** 어떤 클라이언트가 어느 계정으로 라우팅되었는지, 선택 이유와 실제로 응답한 모델까지 라우팅 허브에서 확인합니다. 스크린샷을 공유하기 전에는 상단의 개인정보 보호 모드로 민감한 정보를 숨길 수 있습니다. 지원 클라이언트에서는 입력창 위의 작은 상태 표시줄로 현재 계정, 남은 할당량, 출력 속도, 컨텍스트 사용량을 확인하고 프롬프트를 한 번에 다듬을 수 있습니다.
- **클라이언트 테마 갤러리와 인터랙티브 마스코트** 커뮤니티 테마 저장소 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)를 앱에서 탐색합니다. 라이트·다크 테마 설치, 업데이트 확인, 색상과 배경화면 실시간 편집, `.agtheme` 내보내기를 지원합니다. Composer HUD를 켜면 테마에 포함된 마스코트가 입력창 위를 돌아다니며 생각 중 상태, 도구 호출, 출력 속도에 반응합니다. [온라인 테마 갤러리](https://yuzhiqiang1993.github.io/antigravity-themes/)에서 미리 체험하거나 [기여 가이드](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md)에 따라 PR로 테마를 제출할 수 있습니다.
- **하위 에이전트 라우팅으로 주력 모델 할당량 절약** 조사, 탐색, 검토 작업에 사용할 모델을 별도로 지정할 수 있습니다. 전역 대체 정책을 정하거나 역할 및 정확한 에이전트 유형별로 공식 기본값, 주 세션 모델, 지정 모델을 선택합니다.
- **클라이언트 통합 세션과 AI 제목 생성** 네 가지 클라이언트의 대화를 하나의 검색 가능한 목록에서 관리합니다. 프로젝트, 출처, 컨텍스트 사용량, 정리 규칙으로 필터링하고 상위 세션과 하위 에이전트 호출 트리를 펼쳐 비용을 비교합니다. 기본 제목이 모호하면 선택한 모델로 짧은 제목 후보를 생성할 수 있습니다.
- **로컬 사용량, 호출 로그, 네트워크 진단** 입력, 캐시 읽기, 출력, 추론 Token과 캐시 적중률, 예상 비용, 모델별 속도를 분석합니다. 사용자 지정 모델과 중계 모델의 요금도 직접 설정할 수 있습니다. 요청에 문제가 있으면 **호출 로그**에서 전체 요청 데이터와 계정 선택 과정을 확인하거나 **네트워크 진단**으로 DNS, 직접 TLS 연결, 로컬 게이트웨이 중 어느 단계에서 문제가 생겼는지 점검합니다.
- **기기 간 백업과 선택적 종단 간 암호화 동기화** Google 계정 풀과 BYOK 라우팅 정책을 여러 컴퓨터에서 동기화합니다. 로컬 동기화 폴더(iCloud / OneDrive / Syncthing), GitHub 또는 Gitee 비공개 저장소, S3 호환 저장소(R2 / OSS / COS / MinIO), WebDAV를 지원합니다. `.agysync` 단일 파일 오프라인 백업도 가능하며 병합 전에 로컬 파일을 롤백용으로 자동 백업합니다.
- **백그라운드 메모리 절약과 서명 검증 업데이트** macOS, Windows, Linux에서 시스템 트레이를 지원합니다. 경량 모드를 켜면 기본 창의 리소스를 해제하고 macOS에서는 Dock 아이콘도 숨깁니다. 프록시와 라우팅은 백그라운드에서 계속 실행됩니다. 앱 내 업데이트는 Ed25519 서명과 SHA-256 해시를 모두 검증하며, 검증에 실패하면 서명되지 않은 바이너리로 대체하지 않습니다.

<a name="download"></a>

## 다운로드

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

또는 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)에서 운영체제에 맞는 설치 파일을 받으세요. 아래의 `<version>`은 실제 릴리스 버전으로 바꿉니다.

| 플랫폼 | 설치 파일 | 안내 |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | DMG를 열고 응용 프로그램 폴더로 드래그합니다 |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | DMG를 열고 응용 프로그램 폴더로 드래그합니다 |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | 일반 설치 프로그램입니다. 네이티브 버전에는 WebView2가 필요하지 않습니다. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian/Ubuntu는 `.deb`(예시 `linux-x64.deb`), 나머지 배포판은 `.tar.gz`를 사용합니다 |

**macOS에서 처음 실행할 때**

상용 Apple 개발자 인증서를 이용한 공증이 없어 처음 실행하면 앱이 손상되었거나 열 수 없다는 경고가 표시될 수 있습니다. GitHub Releases의 파일 옆에 표시된 SHA-256 해시를 먼저 확인하세요. 앱을 응용 프로그램 폴더로 옮긴 뒤 아래 명령으로 해당 앱의 격리 속성만 해제합니다. Gatekeeper를 시스템 전체에서 끄지 마세요.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Windows 보안 경고**

유료 코드 서명 인증서가 없는 무료 개인 프로젝트이므로 다음 경고가 발생할 수 있습니다.

- **SmartScreen의 “Windows의 PC 보호” 경고** 공식 Release 파일이며 해시가 일치하는지 확인한 뒤 **추가 정보 → 실행**을 선택합니다.
- **Windows Defender 격리** PowerShell에서 SHA-256 해시를 먼저 확인하세요. 일치하면 **Windows 보안 → 바이러스 및 위협 방지 → 설정 관리 → 제외**에 `%LOCALAPPDATA%\Programs\Antigravity Studio`와 설치 파일을 보관하는 전용 폴더를 추가합니다. 일반적인 ThreatID를 기준으로 시스템 전체에서 허용하지 마세요.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Linux 설치와 트레이**

`x64`, `arm64`용 `.deb`와 `.tar.gz`를 제공합니다. 트레이는 데스크톱의 기본 메뉴를 사용합니다. GNOME에서는 AppIndicator / StatusNotifier 확장을 활성화해야 트레이 아이콘이 표시됩니다.

**업데이트 설치 전에 이전 버전 종료**

시스템 트레이를 사용할 수 있으면 기본 창을 닫아도 Studio가 백그라운드에서 계속 실행됩니다. 수동으로 업데이트하기 전에 트레이 메뉴에서 Studio를 종료하고 중요한 데이터를 백업하세요. 트레이 아이콘을 만들지 못한 경우에는 기본 창을 닫으면 Studio가 종료됩니다.

<a name="usage"></a>

## 사용법

> 계정 풀 라우팅, BYOK 설정, 하위 에이전트 라우팅, 네트워크 진단과 문제 해결에 관한 자세한 설명은 온라인 [사용 설명서(영어)](https://yuzhiqiang1993.github.io/antigravity-studio/en/)에서 확인할 수 있습니다. 저장소의 [docs/en/README.md](../docs/en/README.md)도 직접 읽을 수 있습니다.

**세 단계로 시작하기**

1. **계정이나 모델 추가** **계정**에서 Google 계정에 로그인하거나 가져온 뒤 자동 전환을 원하면 계정 풀을 켜고 전략을 선택합니다. 또는 **모델**에서 프리셋을 선택하고 API 키를 입력한 다음 필요한 모델을 활성화합니다.
2. **클라이언트 연결** **라우팅 허브**에서 각 클라이언트의 프록시 연결을 켭니다. Antigravity CLI는 실행 명령을 복사한 뒤 터미널에서 `agy-studio`를 실행합니다.
3. **테스트 메시지 전송** 클라이언트에서 모델을 선택하고 메시지를 보낸 뒤 **라우팅 허브**나 **호출 로그**에서 요청 경로를 확인합니다. 클라이언트를 다시 시작하라는 안내가 나오면 열린 파일을 먼저 저장하세요.

**동작 구조**

```text
Antigravity 클라이언트 (App / IDE / CLI / VS Code 확장)
                       │
                       ▼  로컬 요청 → 127.0.0.1:8321 (루프백 전용, 포트 변경 가능)
            Antigravity Studio 로컬 게이트웨이
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
    공식 모델 요청              사용자 지정 모델 요청 (BYOK)
          │                         │
          ▼                         ▼  로컬 프로토콜 변환 및 스트리밍
    계정 풀 라우팅              OpenAI / Anthropic / Gemini /
 (장애 조치/초기화 우선/고정/분산) DeepSeek / Vertex AI / Ollama ...
          │
          ▼  계정별 HTTP / SOCKS5 프록시 선택 지원
     Google 공식 API
```

<a name="screenshots"></a>

## 스크린샷

<details>
<summary>라우팅 허브, Composer HUD, 시스템 트레이 팝오버</summary>

![클라이언트 Composer HUD](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="시스템 트레이 팝오버와 경량 모드" width="388">
</p>

</details>

<details>
<summary>계정 할당량, 계정 풀 설정, 클라이언트 로그인 계정 전환</summary>

![계정 할당량과 라우팅](../img/en/account_quota.png)
![계정 풀 설정](../img/en/account_pool_relay.png)
![클라이언트 로그인 계정 전환](../img/en/account_switch.png)

</details>

<details>
<summary>모델 관리, 제공업체 프리셋, 하위 에이전트 라우팅</summary>

![모델 관리](../img/en/model_management.png)
![제공업체 프리셋](../img/en/provider_presets.png)
![역할별 하위 에이전트 라우팅](../img/en/settings_subagent.png)

</details>

<details>
<summary>클라이언트 통합 세션과 AI 제목 생성</summary>

![클라이언트 통합 세션 관리](../img/en/session_management.png)
![AI 제목 생성](../img/en/session_rename_ai.png)

</details>

<details>
<summary>사용량 통계, 호출 로그, 네트워크 진단, 일반 설정</summary>

![사용량 통계](../img/en/usage_statistics.png)
![호출 로그](../img/en/activity_logs.png)
![네트워크 진단](../img/en/health_doctor.png)
![일반 설정](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## 자주 묻는 질문

<details>
<summary>8321 포트를 다른 프로그램이 사용 중이면 어떻게 하나요?</summary>

Studio는 기존 클라이언트 설정에 영향을 주지 않도록 백그라운드에서 포트를 임의로 바꾸지 않습니다. **설정 → 네트워크**에서 사용 가능한 포트를 선택한 뒤 안내에 따라 클라이언트 설정에도 반영하세요. 이전 포트를 계속 사용하는 클라이언트는 연결되지 않습니다.

</details>

<details>
<summary>계정 풀 라우팅과 클라이언트 로그인 계정 전환은 어떻게 다른가요?</summary>

- **계정 풀 라우팅** 나가는 모델 요청마다 처리할 계정을 고르며 클라이언트의 로그인 계정은 변경하지 않습니다. 요청 제한이나 오류가 발생하면 사용 가능한 다른 계정으로 재시도합니다. 재시도해도 요청이 중단될 수 있습니다.
- **클라이언트 로그인 계정 전환** 클라이언트의 로컬 인증 정보를 변경합니다. 선택한 옵션에 따라 Antigravity App, IDE 또는 VS Code 창 전체를 다시 시작합니다. CLI는 터미널에서 직접 다시 실행해야 합니다. 전환하기 전에 작업을 저장하세요.

</details>

<details>
<summary>프록시를 켠 뒤 모델이 보이지 않거나 요청이 실패하나요?</summary>

다음 순서대로 확인하세요.

1. **모델**에서 대상 모델이 활성화되어 있는지 확인합니다.
2. **라우팅 허브**에서 로컬 프록시가 실행 중이고 클라이언트가 현재 포트에 연결되었는지 확인합니다.
3. 계정의 실제 모델 접근 권한, 남은 할당량, 제공업체 연결 테스트 결과를 확인합니다.
4. **네트워크 진단**과 **호출 로그**에서 구체적인 오류를 확인합니다. 필요하면 작업을 저장한 뒤 클라이언트를 완전히 다시 시작합니다.

</details>

<details>
<summary>데이터는 어디에 저장되고 어떤 정보가 외부로 전송되나요?</summary>

인증 정보, 설정, 사용량 기록, 호출 로그는 중계 서버를 거치지 않고 내 컴퓨터에 저장됩니다. 외부로 나가는 정보는 클라이언트의 모델 요청, 직접 실행한 AI 제목 생성과 프롬프트 최적화용 텍스트, 업데이트 확인·공지 사항·테마 통계·익명 설치 활성도 집계용 경량 요청입니다. 모델 요청은 설정한 아웃바운드 프록시를 통해 Google 또는 지정한 제공업체로 전송됩니다. 경량 요청에는 인증 정보나 대화 내용이 포함되지 않습니다. 로그나 스크린샷을 공유하기 전에는 Token, API 키, 개인정보를 지우세요. **라우팅 허브** 상단에서 개인정보 보호 모드를 켤 수도 있습니다.

Antigravity App의 Composer HUD에서는 다음 메시지 예측이 기본으로 켜져 있습니다. 답변이 끝나면 현재 대화에서 최근 최대 3회 주고받은 내용의 일부가 선택한 모델에 자동 전송되며 할당량이 소모될 수 있습니다. HUD 설정에서 끄거나 로컬 모델로 바꿀 수 있습니다.

</details>

<a name="contributors"></a>

## 기여자

버그 제보, 소스 수준 원인 분석, 기능 제안 및 커뮤니티 지원으로 Antigravity Studio를 함께 만들어 주신 모든 분들께 감사드립니다(기여 수와 깊이를 종합해 정렬했습니다). 테마 제작자는 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators)에서 소개합니다.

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
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">이슈 1건 (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">이슈 1건 (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">이슈 1건 (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">이슈 1건 (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">이슈 1건 (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">이슈 1건 (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">이슈 1건 (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">이슈 1건 (#97)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">이슈 1건 (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">이슈 1건 (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">이슈 1건 (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

<a name="support"></a>

## 지원

도움이 되었다면 저장소에 Star를 남겨 주세요.

- **커뮤니티 테마** [온라인 테마 갤러리](https://yuzhiqiang1993.github.io/antigravity-themes/)를 둘러보거나 [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes)에 PR로 라이트·다크 테마와 인터랙티브 마스코트를 제출하세요. 병합된 테마는 Studio의 테마 갤러리에 자동으로 등록되고 제작자 순위에도 반영됩니다.
- **오류와 제안** [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues)에 앱 버전, 운영체제 버전, 재현 단계, 민감한 정보를 제거한 오류 내용을 첨부하세요. Token, API 키, 비공개 대화를 게시하지 마세요.
- **질문 및 토론** — 설정 문의나 사용 팁은 [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions)에서 나눌 수 있습니다.

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="GitHub Star 추이" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## 라이선스와 면책 사항

- **라이선스** [MIT License](../LICENSE)를 따릅니다.
- **면책 사항** Google 또는 Antigravity와 공식적인 관계가 없는 독립적인 타사 도구입니다. 각 제공업체의 이용약관을 준수하세요. 계정 풀과 계정별 프록시는 제공업체의 접근 규칙, 할당량, 위험 관리 정책을 우회하지 못합니다. 계정 정지 방지, 지속적인 가용성, 요청의 무중단 처리를 보장하지 않습니다. 중요한 계정과 데이터는 위험을 검토하고 백업하세요.
