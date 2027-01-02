<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Нативный десктопный компаньон и локальный BYOK-шлюз для Google Antigravity — App, IDE, CLI и VS Code.**

Подключайте DeepSeek, Claude или локальный Ollama прямо в нативный список моделей Antigravity без потери контекста · Живой Composer HUD, светлые/тёмные темы и пиксельные спрайты · Работает с одним аккаунтом, пул аккаунтов по желанию · 100% локально, без сторонних ретрансляторов.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · **Русский**

[![Релиз](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Загрузки](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Лицензия](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Платформы](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Возможности](#features) · [Установка](#download) · [Установка через ИИ](#ai-setup) · [Темы](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Руководство (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Быстрый старт](#usage) · [Демо](#demo-video) · [FAQ](#faq) · [История изменений](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Живой Composer HUD и интерактивный пиксельный спрайт" width="100%"><br/>
      <sub><b>Живой Composer HUD и пиксельные спрайты</b> · реагируют на размышления, инструменты и скорость вместе с квотами, кэшем, TTFT/TPS и контекстом</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="Отряд мини-спрайтов 1:1 для субагентов" width="100%"><br/>
      <sub><b>Отряд субагентов 1:1</b> · появляются мини-клоны при работе субагентов; декларативные скины без JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34+ встроенных пресета провайдеров (BYOK)" width="100%"><br/>
      <sub><b>34+ пресета моделей в нативном выборе (BYOK)</b> · переключайтесь между DeepSeek, Claude, Vertex AI и Ollama в одном чате без потери контекста</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Каталог светлых/тёмных тем сообщества" width="100%"><br/>
      <sub><b>Двухрежимные темы и мастерская цветов</b> · 21+ тема и <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">интерактивная галерея</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Единый нативный хаб Antigravity Studio" width="100%">
      </picture><br/>
      <sub><b>Единый нативный хаб для 4 клиентов</b> · чистый Go + MyGo (без WebView2), подключение App, IDE, CLI и VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Локальная статистика использования и экономия кэша" width="100%"><br/>
      <sub><b>Локальная аналитика и расходы</b> · разбивка токенов, попадания в кэш, оценка затрат и доля по клиентам</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Возможности

- **Внешние и локальные модели прямо в нативном Antigravity (BYOK)** — Подключайте OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu или локальные Ollama / LM Studio / vLLM (34 пресета + свой вариант) прямо в системный выбор моделей. Меняйте модель по ходу диалога с сохранением контекста и инструментов, а субагентов или PolicyGuardian выносите на недорогие или локальные модели.
- **Composer HUD, темы сообщества и пиксельные спрайты** — Лёгкая панель над полем ввода: активный маршрут, квота 5 ч / недели, TTFT/TPS, кэш, структура контекста, улучшение промпта и прогноз следующей фразы (App). Встроены темы [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) со спрайтами без JS и экспериментальные флаги.
- **Без лишнего для одного аккаунта, мультиаккаунт по желанию** — С одним Google-аккаунтом просто оставьте пул выключенным и пользуйтесь BYOK, HUD, темами, сессиями и аналитикой. Для нескольких аккаунтов доступны локальный сейф (пароли и 2FA), изолированные профили браузера на каждый аккаунт и 4 стратегии маршрутизации.
- **4 клиента, E2EE-синхронизация и локальный контроль через ИИ** — Нативное приложение на Go + MyGo (без WebView2, 10 языков), поиск и перенос сессий между клиентами, шифрованная синхронизация Argon2id + XChaCha20-Poly1305 и установка в один клик `studioctl` + `SKILL.md` / MCP.

<a name="download"></a>

## Установка

### Вариант 1: Менеджер пакетов (рекомендуется)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Вариант 2: Поручите установку ИИ-ассистенту

Отправьте этот короткий промпт любому ассистенту с доступом к терминалу (Antigravity, Claude Code, Codex, Cursor). Полная инструкция: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Помоги установить и настроить Antigravity Studio на этом компьютере (https://github.com/yuzhiqiang1993/antigravity-studio).
Сначала прочитай docs/en/AI_INSTALL.md, используй Homebrew / WinGet (или проверь SHA-256 официального Release при ручной установке) и кратко поясняй каждый шаг.
Спрашивай разрешение перед sudo или окнами безопасности и никогда не запрашивай пароли, токены или API-ключи в чате.
```

### Вариант 3: Ручная загрузка

Скачайте установщик на [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (замените `<version>` на тег релиза):

| Платформа | Файл | Примечание |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Откройте DMG и перетащите в Программы |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | То же самое |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Без WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` для Debian/Ubuntu, `.tar.gz` для остальных |

<details>
<summary><b>Заметки по первому запуску (macOS, Windows, Linux и ручное обновление)</b></summary>

Личные бесплатные сборки не имеют коммерческой подписи; используйте Homebrew / WinGet или проверьте SHA-256 перед запуском:

- **macOS**: после сверки SHA-256 снимите карантин только с этого приложения: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: проверьте через `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256`, затем **Подробнее → Выполнить в любом случае** (или добавьте в исключения только `%LOCALAPPDATA%\Programs\Antigravity Studio`).
- **Linux**: в GNOME установите расширение AppIndicator. Перед ручной переустановкой выйдите из приложения через трей.

</details>

<a name="usage"></a>

## Быстрый старт

> Подробное руководство: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **Настройте нужное**: добавьте пресет модели в **Models**, выберите тему/спрайт в **Customize** или оставьте пул выключенным для работы с текущим аккаунтом.
2. **Подключите клиенты**: нажмите **Connect** в **Gateway Hub** (для CLI выполните `agy-studio`).
3. **Работайте как обычно**: выберите модель в нативном клиенте и наблюдайте метрики в HUD и логах.

<a name="demo-video"></a>

## Демонстрация

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## Ещё скриншоты

<details>
<summary>Показать все скриншоты (HUD, модели, сейф, изолированные браузеры, сессии и синхронизация)</summary>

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

## Частые вопросы

<details>
<summary>Можно ли использовать Antigravity Studio с одним Google-аккаунтом?</summary>

Да. Пул аккаунтов необязателен — отключите его, и BYOK, Composer HUD, темы со спрайтами, управление сессиями и локальная аналитика будут работать напрямую с вашим аккаунтом.

</details>

<details>
<summary>Где хранятся мои данные?</summary>

Учётные данные, настройки, статистика и журналы хранятся только на вашем компьютере без промежуточных серверов.

</details>

## Участники

Спасибо всем, кто помогает развивать Antigravity Studio отчётами об ошибках, диагностикой и идеями. Авторы тем — на [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">31 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">17 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 issues</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 issue (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 issues</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 issue (#97)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 issue (#41)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 issue (#5)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 issue (#14)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

## Поддержка и лицензия

- Если проект экономит вам время, поставьте Star. Темы — в [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), вопросы и баги — в [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues).
- **Лицензия**: [MIT License](../LICENSE). Независимый сторонний инструмент, не связанный с Google или Antigravity.
