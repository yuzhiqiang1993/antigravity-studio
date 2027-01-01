<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Настольное приложение для маршрутизации запросов между аккаунтами и локального доступа к моделям Antigravity. Работает на вашем компьютере без стороннего сервера-посредника.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · **Русский**

[![Версия](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Скачивания](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Лицензия](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Установка с ИИ](#ai-setup) · [Демонстрация](#demo-video) · [Возможности](#features) · [Галерея тем](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Скачать](#download) · [Начало работы](#usage) · [Руководство (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Скриншоты](#screenshots) · [Частые вопросы](#faq) · [История изменений](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Главное окно Antigravity Studio с маршрутизацией запросов" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## Не знаете, как скачать и установить? Просто скопируйте этот запрос своему ИИ

Отправьте текст ниже любому ИИ-помощнику с доступом к терминалу или системе (Antigravity, Claude Code, Codex, Cursor и др.). Он сам определит ОС и архитектуру процессора, проверит и установит свежий Antigravity Studio, настроит модуль управления ИИ (`studioctl`, `SKILL.md` / MCP) и проведёт по дальнейшим шагам:

```text
Помоги мне с нуля скачать, установить и настроить Antigravity Studio на этом компьютере (репозиторий: https://github.com/yuzhiqiang1993/antigravity-studio). Объясняй каждый шаг простыми словами, чтобы мне не пришлось вручную искать нужный установщик:

1. Определи мою ОС и архитектуру процессора (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64); если старая версия уже запущена, напомни сначала закрыть её из системного трея.
2. По возможности установи и запусти последнюю официальную версию через пакетный менеджер (запрашивай подтверждение перед sudo, добавлением доверия к tap и изменением настроек безопасности; не пропускай проверку контрольных сумм и не отключай Gatekeeper/Defender глобально):
   - macOS: если установлен Homebrew (`brew`), предпочти `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (или `brew upgrade --cask --no-quarantine antigravity-studio`, если уже ставили через Homebrew); если Homebrew недоступен или не сработал — перейди к шагу 3;
   - Windows: если доступен `winget` и находится пакет `yuzhiqiang1993.AntigravityStudio`, предпочти `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet проверяет хеш автоматически); если пакет ещё не опубликован или недоступен — перейди к шагу 3;
   - Linux (или резервный путь для macOS/Windows): перейди к шагу 3.
3. Резервная прямая установка с GitHub Releases: открой https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (или https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest), найди нужный файл и официальный хеш SHA-256, скачай и сверь локальный SHA-256 (при несовпадении немедленно остановись):
   - macOS: смонтируй DMG, скопируй `Antigravity Studio.app` в `/Applications`, а после проверки хеша и моего согласия сними карантин только с этого приложения командой `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: запусти `.exe`-установщик; при предупреждении SmartScreen или Defender подскажи, как безопасно разрешить запуск после проверки SHA-256;
   - Linux: установи `.deb` на Debian/Ubuntu или распакуй `.tar.gz` в других дистрибутивах.
4. Настрой ресурсы ИИ-модуля Studio:
   - Подскажи мне нажать кнопку быстрой настройки на стартовом экране Studio (или в боковом меню «ИИ-помощник и руководство»), чтобы установить `studioctl` и руководство `SKILL.md` для найденных локальных помощников (Antigravity / ~/.agents / Claude Code / Codex / Cursor); если ты подключаешься через MCP, объясни, как скопировать MCP JSON с того же экрана и применить его;
   - После установки выполни `studioctl status --json` (или `<путь-к-программе> ctl status --json`, если `studioctl` ещё не в PATH), чтобы подтвердить подключение локального управления, и `studioctl update changelog --json`, чтобы кратко рассказать о главных новинках текущей версии.
5. В конце перечисли, что ещё не настроено, и спроси, с чего мне начать (подключить клиенты Antigravity, войти в аккаунты Google и включить пул, добавить модели BYOK/локальные, настроить отдельные браузеры и прокси для аккаунтов или посмотреть темы и маскотов сообщества), и помоги шаг за шагом. Никогда не запрашивай в чате пароли, токены, API-ключи или пароли резервных копий. Когда всё заработает, можешь оставить ссылки на основной репозиторий и репозиторий тем https://github.com/yuzhiqiang1993/antigravity-themes, чтобы я мог добавить их в закладки или поставить Star.
```

<a name="demo-video"></a>

## Демонстрация

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> Видео с комментариями на китайском, `02:18`. Подключение четырёх клиентов, автоматическая смена аккаунтов, отдельные прокси и ссылки Google, модели DeepSeek / Ollama через BYOK, Composer HUD, общая история сеансов и локальная статистика использования.

<a name="features"></a>

## Возможности

- **10 языков интерфейса.** Упрощённый и традиционный китайский, английский, японский, корейский, испанский, португальский (Бразилия), индонезийский, вьетнамский и русский. Выберите язык в **Настройки → Основные → Язык**. Он одновременно меняется в главном окне, трее и Composer HUD. Настройка не влияет на язык ответов модели. Для объявлений используются переводы, предоставленные автором публикации. Если нужного перевода нет, показывается доступный вариант.
- **Подключение всех четырёх клиентов.** Studio автоматически обнаруживает Antigravity App, Antigravity IDE, Antigravity CLI и расширение VS Code. Одним нажатием можно включить локальный прокси или вернуть прямое подключение к официальному сервису. Для настольных клиентов доступны дополнительные аргументы запуска и предварительная проверка узла и каталога моделей.
- **Пул аккаунтов с автоматической сменой при ограничениях.** Управляйте аккаунтами Google и следите за 5-часовыми и недельными квотами пулов Gemini и Claude. Доступны четыре стратегии. «Резерв» предпочитает основной аккаунт и переключается при сбое. «По сбросу» сначала расходует квоту, которая раньше восстановится. «Привязка» закрепляет аккаунт за сеансом ради кэша промптов. «Баланс» распределяет нагрузку с учётом веса. Порог переключения учитывает оба периода квоты. Для каждого аккаунта можно задать отдельный HTTP/SOCKS5-прокси. Есть групповая активация аккаунтов и 18 полезных ссылок Google.
- **Собственные API-ключи и локальные модели через BYOK.** Более 30 готовых настроек для OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu, а также локальных Ollama, LM Studio и vLLM. Для Vertex AI можно перетащить JSON сервисного аккаунта и использовать кредиты проекта. Доступны проверка задержки, настройка возможностей моделей и порога сжатия контекста. Порог позволяет раньше запускать сжатие в клиенте и не увеличивает физический лимит модели.
- **Живая схема маршрутизации и Composer HUD.** Видно, какой клиент использовал какой аккаунт, почему он выбран и какая модель фактически ответила. Режим приватности в верхней панели скрывает чувствительные данные перед снимком экрана. В поддерживаемых клиентах над полем ввода появляется компактная панель с аккаунтом обработки, оставшейся квотой, скоростью вывода и заполнением контекста. Там же можно улучшить промпт одним нажатием.
- **Галерея тем и интерактивные маскоты.** Встроенный каталог сообщества [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) позволяет устанавливать темы со светлым и тёмным режимами, проверять обновления, менять цвета и обои с предпросмотром и экспортировать `.agtheme`. При включённом Composer HUD маскоты из темы двигаются над полем ввода и реагируют на размышления, вызовы инструментов и скорость ответа. Посмотрите [онлайн-галерею](https://yuzhiqiang1993.github.io/antigravity-themes/) или создайте свою тему с ИИ и отправьте PR по [руководству для участников](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md).
- **Отдельная маршрутизация субагентов.** Исследование, работа с браузером и ревью могут выполняться на более лёгких моделях, экономя квоту основной. Задайте общую политику или отдельные правила для ролей и точных типов субагентов. Можно оставить официальные настройки, наследовать модель основного сеанса или выбрать другую.
- **Общая история сеансов и названия от ИИ.** Переписка из четырёх клиентов собрана в одном списке с поиском и фильтрами по проекту, источнику, заполнению контекста и правилам очистки. Дерево основного сеанса и субагентов показывает их вызовы и расходы. Если стандартный заголовок не помогает узнать диалог, выбранная модель предложит несколько коротких названий.
- **Локальная статистика, журнал и диагностика сети.** Просматривайте расход Token по категориям ввода, чтения кэша, вывода и рассуждений, долю попаданий в кэш, оценку стоимости и сравнение скорости моделей. Для своих моделей и посредников можно задать тарифы. В журнале доступны полные данные запросов и решения о выборе аккаунта. Диагностика сети помогает найти проблему в DNS, прямом TLS-подключении или локальном шлюзе.
- **Резервные копии и синхронизация между устройствами с необязательным E2EE.** Синхронизируйте пул аккаунтов Google и политики BYOK через локальную папку iCloud / OneDrive / Syncthing, закрытый репозиторий GitHub или Gitee, S3-совместимое хранилище R2 / OSS / COS / MinIO либо WebDAV. Поддерживаются и локальные архивы `.agysync`. Перед объединением данных автоматически создаётся копия для отката.
- **Экономия памяти в фоне и проверка обновлений.** Трей работает в macOS, Windows и Linux. В лёгком режиме Studio освобождает ресурсы главного окна, а в macOS также скрывает значок в Dock. Прокси и маршрутизация продолжают работать. При обновлении из приложения обязательны проверка подписи Ed25519 и сверка SHA-256. Если проверка не пройдена, установка обновления блокируется.

<a name="download"></a>

## Скачать

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

Или выберите установщик для своей системы в [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). В именах ниже замените `<version>` на номер нужного выпуска.

| Платформа | Установщик | Установка |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Откройте DMG и перенесите приложение в «Программы» |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Откройте DMG и перенесите приложение в «Программы» |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Обычный установщик. Нативной версии не требуется WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Для Debian/Ubuntu используйте `.deb`, например `linux-x64.deb`. Для остальных дистрибутивов доступен `.tar.gz` |

**Первый запуск в macOS**

У сборок нет нотариального заверения через платную учётную запись Apple Developer. Поэтому macOS при первом запуске может сообщить, что приложение «повреждено» или «не может быть открыто». Сверьте SHA-256 с данными рядом с файлом в GitHub Releases и перенесите приложение в «Программы». Затем снимите карантин только с этого приложения. Не отключайте Gatekeeper для всей системы.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Предупреждения безопасности в Windows**

У бесплатного личного проекта нет платного сертификата подписи кода. Windows может показать два вида предупреждений.

- **SmartScreen с сообщением «Система Windows защитила ваш компьютер».** Проверьте источник файла и контрольную сумму на странице Releases, затем нажмите **Подробнее → Выполнить в любом случае**.
- **Карантин Windows Defender.** Сначала проверьте SHA-256 в PowerShell. При совпадении добавьте `%LOCALAPPDATA%\Programs\Antigravity Studio` и отдельную папку с установщиком в **Безопасность Windows → Защита от вирусов и угроз → Управление настройками → Исключения**. Не разрешайте ThreatID глобально.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Установка и трей в Linux**

Для `x64` и `arm64` доступны `.deb` и `.tar.gz`. Меню трея используют возможности рабочего окружения. В GNOME для значка трея нужно активное расширение AppIndicator / StatusNotifier.

**Перед установкой обновления выйдите из старой версии**

Если системный трей доступен, после закрытия главного окна Studio продолжает работать в фоновом режиме. Перед ручным обновлением выйдите из приложения через меню в трее и сохраните резервную копию важных данных. Если Studio не удалось создать значок в трее, закрытие главного окна завершит работу приложения.

<a name="usage"></a>

## Начало работы

> Подробное описание пула аккаунтов, BYOK, маршрутизации субагентов, диагностики сети и устранения неполадок есть в [онлайн-руководстве (на английском)](https://yuzhiqiang1993.github.io/antigravity-studio/en/). Его также можно прочитать в [docs/en/README.md](../docs/en/README.md) прямо в репозитории.

**Три шага до первого запроса**

1. **Добавьте аккаунты или модели.** На странице **Аккаунты** войдите в Google или импортируйте аккаунты и включите пул для автоматической смены. Либо выберите готовые настройки на странице **Модели**, введите API Key и включите нужные модели.
2. **Подключите клиенты.** На странице **Маршрутизация** включите прокси для нужных клиентов. Для Antigravity CLI скопируйте команду запуска и выполните `agy-studio` в терминале.
3. **Отправьте тестовое сообщение.** Выберите модель в клиенте и проверьте запрос на странице **Маршрутизация** или **Журнал вызовов**. Если потребуется перезапуск клиента, сначала сохраните открытые файлы.

**Как это работает**

```text
Клиенты Antigravity (App / IDE / CLI / расширение VS Code)
                       │
                       ▼  Локальные запросы к 127.0.0.1:8321
                          Слушает только loopback, порт можно изменить
            Локальный шлюз Antigravity Studio
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
 Запросы официальных моделей   Запросы своих моделей (BYOK)
          │                         │
          ▼                         ▼  Локальное преобразование протокола
 Маршрутизация пула аккаунтов           и потоковая передача
 (Резерв / По сбросу /           OpenAI / Anthropic / Gemini /
  Привязка / Баланс)             DeepSeek / Vertex AI / Ollama ...
          │
          ▼  Отдельный HTTP / SOCKS5-прокси аккаунта по выбору
    Официальный API Google
```

<a name="screenshots"></a>

## Скриншоты

<details>
<summary>Маршрутизация, Composer HUD и панель трея</summary>

![Composer HUD в клиенте](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="Панель трея и лёгкий режим" width="388">
</p>

</details>

<details>
<summary>Квоты аккаунтов, настройки пула и смена аккаунта клиента</summary>

![Квоты аккаунтов и стратегии маршрутизации](../img/en/account_quota.png)
![Настройки пула аккаунтов](../img/en/account_pool_relay.png)
![Смена аккаунта входа в клиенте](../img/en/account_switch.png)

</details>

<details>
<summary>Управление моделями, готовые настройки провайдеров и маршрутизация субагентов</summary>

![Управление моделями](../img/en/model_management.png)
![Готовые настройки провайдеров](../img/en/provider_presets.png)
![Маршрутизация субагентов по ролям](../img/en/settings_subagent.png)

</details>

<details>
<summary>Общая история сеансов и названия от ИИ</summary>

![Управление сеансами разных клиентов](../img/en/session_management.png)
![Создание названий сеансов с помощью ИИ](../img/en/session_rename_ai.png)

</details>

<details>
<summary>Статистика использования, журнал вызовов, диагностика сети и основные настройки</summary>

![Статистика использования](../img/en/usage_statistics.png)
![Журнал вызовов](../img/en/activity_logs.png)
![Диагностика сети](../img/en/health_doctor.png)
![Основные настройки](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## Частые вопросы

<details>
<summary>Что делать, если порт 8321 занят?</summary>

Studio сохраняет выбранный порт, чтобы настройки подключённых клиентов оставались действительными. Выберите свободный порт в **Настройки → Сеть** и по подсказке обновите настройки прокси клиентов. Клиенты со старым портом подключиться не смогут.

</details>

<details>
<summary>Чем маршрутизация пула отличается от смены аккаунта входа в клиенте?</summary>

- **Маршрутизация пула** выбирает аккаунт для каждого исходящего запроса, сохраняя текущий вход в клиенте. При ограничениях или ошибках Studio пробует другой подходящий аккаунт. Повторная попытка может завершиться ошибкой или прерыванием.
- **Смена аккаунта входа** обновляет локальные учётные данные клиента. Если вы выбрали перезапуск, будут перезапущены Antigravity App, IDE или всё окно VS Code. CLI нужно перезапустить вручную в терминале. Сначала сохраните работу.

</details>

<details>
<summary>Почему после включения прокси пропали модели или не отправляются запросы?</summary>

Проверьте следующее по порядку.

1. Нужная модель включена на странице **Модели**.
2. Локальный прокси запущен, а клиент подключён к текущему порту на странице **Маршрутизация**.
3. У аккаунта есть права на модель и доступная квота. Проверка подключения к провайдеру проходит успешно.
4. Конкретную ошибку можно найти в **Диагностике сети** и **Журнале вызовов**. При необходимости сохраните работу и полностью перезапустите клиент.

</details>

<details>
<summary>Где хранятся данные и что отправляется с компьютера?</summary>

Учётные данные, настройки, история использования и журнал хранятся локально, без сервера-посредника. С компьютера отправляются запросы моделей из клиентов к Google или настроенному провайдеру через выбранный исходящий прокси, а также текст при ручном запуске создания названий или улучшения промптов. Отдельные небольшие запросы нужны для проверки обновлений, получения объявлений, статистики тем и анонимного подсчёта активных установок. Они не содержат учётных данных или переписки. Перед публикацией журналов или скриншотов удаляйте Token, API-ключи и личные сведения. Режим приватности доступен в верхней части страницы **Маршрутизация**.

В Antigravity App подсказки следующего сообщения включены в Composer HUD по умолчанию. После ответа фрагменты последних трёх пар сообщений текущего диалога могут автоматически отправляться выбранной модели и расходовать квоту. В настройках HUD можно отключить подсказки или выбрать локальную модель.

</details>

<a name="contributors"></a>

## Участники

Спасибо всем, кто помогал развивать Antigravity Studio сообщениями об ошибках, разбором причин на уровне кода, идеями функций и поддержкой сообщества (отсортировано по объёму и глубине вклада). Авторы тем представлены в [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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
    <td align="center" width="150"><a href="https://github.com/baichuan335"><img src="https://avatars.githubusercontent.com/baichuan335?s=128" width="52" height="52" alt="@baichuan335"/><br/><sub><b>@baichuan335</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/41">1 issue (#41)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/fiyangtahvn"><img src="https://avatars.githubusercontent.com/fiyangtahvn?s=128" width="52" height="52" alt="@fiyangtahvn"/><br/><sub><b>@fiyangtahvn</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/28">1 issue (#28)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/wuqianxing"><img src="https://avatars.githubusercontent.com/wuqianxing?s=128" width="52" height="52" alt="@wuqianxing"/><br/><sub><b>@wuqianxing</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/46">1 issue (#46)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/vulcanford"><img src="https://avatars.githubusercontent.com/vulcanford?s=128" width="52" height="52" alt="@vulcanford"/><br/><sub><b>@vulcanford</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/45">1 issue (#45)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/ctmgz123-commits"><img src="https://avatars.githubusercontent.com/ctmgz123-commits?s=128" width="52" height="52" alt="@ctmgz123-commits"/><br/><sub><b>@ctmgz123-commits</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/26">1 issue (#26)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/xmsz-stu"><img src="https://avatars.githubusercontent.com/xmsz-stu?s=128" width="52" height="52" alt="@xmsz-stu"/><br/><sub><b>@xmsz-stu</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/5">1 issue (#5)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/gzqjy"><img src="https://avatars.githubusercontent.com/gzqjy?s=128" width="52" height="52" alt="@gzqjy"/><br/><sub><b>@gzqjy</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/14">1 issue (#14)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/cowcfj"><img src="https://avatars.githubusercontent.com/cowcfj?s=128" width="52" height="52" alt="@cowcfj"/><br/><sub><b>@cowcfj</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/97">1 issue (#97)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/mrfingerblack-eng"><img src="https://avatars.githubusercontent.com/mrfingerblack-eng?s=128" width="52" height="52" alt="@mrfingerblack-eng"/><br/><sub><b>@mrfingerblack-eng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/31">1 issue (#31)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/1371030"><img src="https://avatars.githubusercontent.com/1371030?s=128" width="52" height="52" alt="@1371030"/><br/><sub><b>@1371030</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/8">1 issue (#8)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/houko"><img src="https://avatars.githubusercontent.com/houko?s=128" width="52" height="52" alt="@houko"/><br/><sub><b>@houko</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/66">1 issue (#66)</a></sub></td>
  </tr>
</table>
<!-- AUTO:CONTRIBUTORS:END -->

<a name="support"></a>

## Поддержка

Если приложение экономит вам время, поддержите проект звездой на GitHub.

- **Темы сообщества.** Посетите [интерактивную галерею](https://yuzhiqiang1993.github.io/antigravity-themes/) или отправьте PR в [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) со своей темой для светлого и тёмного режимов и маскотом. После принятия тема появится во вкладке «Галерея» Studio и будет учтена в рейтинге авторов.
- **Ошибки и идеи.** Создайте [GitHub Issue](https://github.com/yuzhiqiang1993/antigravity-studio/issues), укажите версию приложения и ОС, шаги воспроизведения и сообщение об ошибке без секретных данных. Не публикуйте Token, API-ключи или личную переписку.
- **Вопросы и обсуждения.** Вопросы по настройке и обмен опытом — в [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="История звёзд проекта на GitHub" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## Лицензия и отказ от гарантий

- **Лицензия.** [MIT](../LICENSE).
- **Отказ от гарантий.** Независимый сторонний инструмент, не связанный с Google или официальной командой Antigravity. Соблюдайте условия провайдеров. Пул аккаунтов и отдельные прокси не обходят ограничения доступа, квоты или системы контроля провайдера. Работа без блокировок, простоев и прерываний не гарантируется. Оцените риски для важных аккаунтов и сохраняйте резервные копии данных.
