<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Compañero de escritorio nativo y puerta de enlace BYOK local para Google Antigravity — App, IDE, CLI y VS Code.**

Conecta DeepSeek, Claude u Ollama local directo al selector nativo de Antigravity sin perder contexto · Composer HUD en vivo, temas claros/oscuros y sprites de píxeles · Funciona con una sola cuenta, pool multicuenta opcional · 100 % local, sin servidor intermediario.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
**Español** · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Versión](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Descargas](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Licencia](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Plataformas](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Destacados](#features) · [Instalar](#download) · [Instalación con IA](#ai-setup) · [Temas](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Guía (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Inicio rápido](#usage) · [Demo](#demo-video) · [FAQ](#faq) · [Cambios](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Composer HUD en vivo y sprite de píxeles reactivo" width="100%"><br/>
      <sub><b>Composer HUD &amp; Sprites en vivo</b> · reacciona al pensamiento, herramientas y velocidad junto a cuotas, caché, TTFT/TPS y contexto</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="Escuadrón 1:1 de mini sprites para subagentes" width="100%"><br/>
      <sub><b>Escuadrón 1:1 de subagentes</b> · genera mini clones al lanzar subagentes; skins declarativas sin JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34+ proveedores preconfigurados (BYOK)" width="100%"><br/>
      <sub><b>34+ modelos en el selector nativo (BYOK)</b> · cambia entre DeepSeek, Claude, Vertex AI y Ollama en medio del chat sin perder contexto</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Tienda comunitaria de temas claro/oscuro" width="100%"><br/>
      <sub><b>Temas duales y taller de color</b> · 21+ temas claro/oscuro y <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">galería interactiva</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Panel nativo unificado de Antigravity Studio" width="100%">
      </picture><br/>
      <sub><b>Panel nativo para los 4 clientes</b> · Go + MyGo (sin WebView2), conecta App, IDE, CLI y VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Estadísticas locales de uso y ahorro de caché" width="100%"><br/>
      <sub><b>Analítica local de uso y gasto</b> · desglose de tokens, aciertos de caché, coste estimado y reparto por cliente</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Destacados

- **Modelos externos y locales dentro del Antigravity nativo (BYOK)** — Conecta OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu u Ollama / LM Studio / vLLM locales (34 preajustes + personalizado) directo al selector nativo. Cambia de modelo a mitad de conversación manteniendo contexto y herramientas, y delega subagentes o PolicyGuardian a modelos locales o económicos.
- **Composer HUD, temas comunitarios y sprites de píxeles** — Barra ligera sobre el editor con ruta activa, cuota de 5 h/semanal, TTFT/TPS, caché, desglose de contexto, mejora de prompts y predicción del siguiente mensaje (App). Incluye la galería [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) con sprites sin JS y banderas experimentales.
- **Sin fricción con una cuenta, multicuenta opcional** — Con una sola cuenta basta dejar apagado el pool para usar BYOK, HUD, temas, sesiones y analítica. Si gestionas varias cuentas, incluye bóveda local (contraseñas y 2FA en vivo), navegadores aislados por cuenta y 4 estrategias opcionales de rotación.
- **4 clientes, sincronización E2EE y plano de control IA** — App nativa en Go + MyGo (sin WebView2, 10 idiomas), búsqueda de sesiones entre clientes, sincronización cifrada Argon2id + XChaCha20-Poly1305 e instalación en un clic de `studioctl` + `SKILL.md` / MCP.

<a name="download"></a>

## Instalación

### Opción 1: Gestor de paquetes (recomendado)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Opción 2: Deja que tu asistente de IA lo instale

Envía este mensaje corto a cualquier asistente con terminal (Antigravity, Claude Code, Codex, Cursor). Guía detallada: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Ayúdame a instalar y configurar Antigravity Studio en este equipo (https://github.com/yuzhiqiang1993/antigravity-studio).
Lee primero docs/en/AI_INSTALL.md, prioriza Homebrew / WinGet (o verifica el SHA-256 del Release oficial como respaldo) y explícame cada paso en lenguaje claro.
Pregúntame antes de usar sudo o aceptar avisos de seguridad y nunca pidas contraseñas, tokens ni API keys en el chat.
```

### Opción 3: Descarga manual

Descarga el instalador desde [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (sustituye `<version>` por la etiqueta):

| Plataforma | Instalador | Notas |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Abrir DMG y arrastrar a Aplicaciones |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Igual |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Sin WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` en Debian/Ubuntu, `.tar.gz` en el resto |

<details>
<summary><b>Notas de primer inicio (macOS, Windows, Linux y actualización manual)</b></summary>

Compilaciones personales sin firma comercial; usa Homebrew / WinGet o verifica el SHA-256 antes de ejecutar:

- **macOS**: tras verificar el hash, quita cuarentena solo a esta app: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: verifica con `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256`, luego **Más información → Ejecutar de todas formas** (o excluye solo `%LOCALAPPDATA%\Programs\Antigravity Studio`).
- **Linux**: en GNOME activa una extensión AppIndicator. Cierra la app desde la bandeja antes de reinstalar manualmente.

</details>

<a name="usage"></a>

## Inicio rápido

> Guía completa: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **Configura lo que necesites**: añade un proveedor en **Models**, elige un tema/sprite en **Customize**, o deja el pool desactivado para usar tu cuenta actual.
2. **Conecta tus clientes**: haz clic en **Connect** en **Gateway Hub** (en CLI ejecuta `agy-studio`).
3. **Chatea normalmente**: selecciona el modelo en tu cliente nativo y revisa métricas en el HUD y los registros.

<a name="demo-video"></a>

## Demostración

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## Más capturas

<details>
<summary>Ver todas las capturas (HUD, modelos, bóveda, navegadores aislados, sesiones y sincronización)</summary>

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

## Preguntas frecuentes

<details>
<summary>¿Puedo usar Antigravity Studio con una sola cuenta de Google?</summary>

Sí. El pool multicuenta es opcional; al dejarlo desactivado conservas BYOK, Composer HUD, temas y sprites, sesiones y analítica local sin tocar tu cuenta.

</details>

<details>
<summary>¿Dónde se guardan mis datos?</summary>

Credenciales, configuración, estadísticas y registros permanecen en tu equipo, sin servidor intermediario.

</details>

## Colaboradores

Gracias a todos los que ayudan a mejorar Antigravity Studio con reportes, diagnósticos e ideas. Creadores de temas en [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Soporte y licencia

- Si te ahorra tiempo, una Star ayuda mucho. Temas en [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) y reportes en [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues).
- **Licencia**: [MIT License](../LICENSE). Herramienta independiente de terceros sin afiliación con Google ni Antigravity.
