<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Herramienta de escritorio para gestionar varias cuentas y usar un proxy local de modelos con Antigravity. Se ejecuta en tu equipo, sin servidor intermediario.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
**Español** · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Versión](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Descargas](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Licencia](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Instalación con IA](#ai-setup) · [Demostración](#demo-video) · [Funciones](#features) · [Temas](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Descarga](#download) · [Uso](#usage) · [Guía de uso (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Capturas](#screenshots) · [Preguntas frecuentes](#faq) · [Historial de cambios](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Vista previa del panel de enrutamiento de Antigravity Studio" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## ¿No sabes cómo descargarlo e instalarlo? Copia este mensaje y envíaselo a tu IA

Pega el siguiente texto en cualquier asistente de IA con acceso a terminal o escritorio (Antigravity, Claude Code, Codex, Cursor, etc.). Detectará tu sistema y arquitectura, verificará e instalará la última versión de Antigravity Studio, configurará el módulo de control de IA (`studioctl`, `SKILL.md` / MCP) y te guiará en los siguientes pasos:

```text
Ayúdame a descargar, instalar y configurar Antigravity Studio desde cero en este equipo (repositorio: https://github.com/yuzhiqiang1993/antigravity-studio). Explícame cada paso en lenguaje sencillo para que no tenga que buscar instaladores manualmente:

1. Detecta mi sistema operativo y arquitectura de CPU (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64), y si ya hay una versión anterior en ejecución recuérdame cerrarla primero desde la bandeja del sistema.
2. Instala e inicia la última versión oficial usando un gestor de paquetes si está disponible (pídeme permiso antes de usar sudo, confiar en un tap o aceptar avisos de seguridad; nunca omitas la verificación ni desactives Gatekeeper/Defender globalmente):
   - macOS: si Homebrew (`brew`) está instalado, prioriza `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (o `brew upgrade --cask --no-quarantine antigravity-studio` si ya se instaló con Homebrew); si no está disponible o falla, pasa al paso 3;
   - Windows: si `winget` está disponible y encuentra `yuzhiqiang1993.AntigravityStudio`, prioriza `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet verifica el hash automáticamente); si aún no figura o falla, pasa al paso 3;
   - Linux (o alternativa en macOS/Windows): sigue el paso 3.
3. Instalación directa desde GitHub Releases (alternativa): consulta https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (o https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) para encontrar el instalador y su hash SHA-256 oficial; descárgalo y verifica el SHA-256 local (si no coincide, detente de inmediato):
   - macOS: monta el DMG, copia `Antigravity Studio.app` en `/Applications` y, tras verificar el hash y con mi permiso, quita la cuarentena solo a esta app con `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: ejecuta el instalador `.exe` y, si aparece SmartScreen o Defender, explícame cómo permitirlo de forma segura tras comprobar el SHA-256;
   - Linux: instala el `.deb` en Debian/Ubuntu o extrae el `.tar.gz` en otras distribuciones.
4. Instala y conecta los recursos del módulo de IA de Studio:
   - Indícame cómo pulsar la configuración en un clic en la guía inicial de Studio (o en la barra lateral, en «Asistente de IA y guía») para instalar `studioctl` y la guía `SKILL.md` en los asistentes detectados (Antigravity / ~/.agents / Claude Code / Codex / Cursor); si usas MCP, explícame cómo copiar el JSON de MCP de esa misma pantalla y activarlo;
   - Cuando esté listo, ejecuta `studioctl status --json` (o `<binario-instalado> ctl status --json` si `studioctl` aún no está en PATH) para comprobar la conexión y `studioctl update changelog --json` para resumirme las novedades clave de la versión actual.
5. Por último, dime qué falta por configurar y pregúntame por dónde quiero empezar (conectar clientes de Antigravity, iniciar sesión con cuentas de Google y activar el pool, añadir modelos BYOK/locales, configurar navegadores y proxies independientes por cuenta o explorar temas y mascotas comunitarias) y acompáñame paso a paso. Nunca pidas contraseñas, tokens, claves API ni frases de respaldo en el chat. Cuando todo funcione bien, puedes dejarme los enlaces del repositorio principal y del repositorio de temas https://github.com/yuzhiqiang1993/antigravity-themes para guardarlos o darles Star.
```

<a name="demo-video"></a>

## Video de demostración

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> Recorrido de `02:18`, narrado en chino. Muestra la conexión de los cuatro clientes, el cambio automático entre cuentas, los proxies por cuenta y los enlaces de Google, BYOK con DeepSeek / Ollama, Composer HUD, las sesiones entre clientes y las estadísticas locales.

<a name="features"></a>

## Funciones

- **Interfaz en 10 idiomas**. Chino simplificado, chino tradicional, inglés, japonés, coreano, español, portugués de Brasil, indonesio, vietnamita y ruso. Elige el idioma en **Ajustes → General → Idioma** para cambiar a la vez la ventana principal, la bandeja del sistema y Composer HUD. Este ajuste no determina el idioma de las respuestas de los modelos. Los avisos se muestran según las traducciones que proporcione su autor y usan la versión de respaldo disponible cuando falta una traducción.
- **Conexión con los cuatro clientes**. Detecta automáticamente Antigravity App, Antigravity IDE, Antigravity CLI y la extensión de VS Code. Puedes activar el proxy local o restaurar la conexión oficial directa con un clic. Los clientes de escritorio admiten argumentos de inicio personalizados y una comprobación rápida del nodo y del catálogo antes de abrirse.
- **Grupo de cuentas con cambio automático ante límites de solicitudes**. Gestiona tus cuentas de Google y consulta las cuotas de 5 horas y semanales de los grupos Gemini y Claude. Hay cuatro estrategias de enrutamiento. **Respaldo** prioriza la cuenta principal, **Renovación** usa primero la cuota que antes se restablezca, **Sesión fija** conserva la cuenta para aprovechar la caché y **Rotación** reparte las solicitudes según los pesos de las cuentas. El umbral de cambio comprueba ambas cuotas, de 5 horas y semanal. Cada cuenta puede tener su propio proxy HTTP/SOCKS5. También incluye activación de cuentas en lote y 18 enlaces útiles de Google.
- **Modelos externos y locales con tu propia API Key, BYOK**. Más de 30 preajustes para OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi y Zhipu, además de Ollama, LM Studio y vLLM en local. Con Vertex AI puedes arrastrar el JSON de una cuenta de servicio para usar los créditos del proyecto. Permite medir la latencia, adaptar las capacidades del modelo y ajustar el umbral de preparación de la compresión del contexto. Este último controla cuándo comprime el cliente, sin aumentar el límite real del modelo.
- **Topología en tiempo real y Composer HUD**. Consulta qué cliente usa cada cuenta, por qué se eligió y qué modelo respondió realmente desde el proveedor. El modo de privacidad de la cabecera oculta los datos sensibles antes de compartir capturas. Los clientes compatibles también pueden mostrar una barra sobre el cuadro de entrada con la cuenta utilizada, la cuota restante, la velocidad y el uso del contexto, además de mejorar el prompt con un clic.
- **Galería de temas y mascotas interactivas de Composer**. Integra el registro comunitario [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), con temas claros y oscuros, instalación con un clic, avisos de actualización, edición visual de colores y fondos, y exportación `.agtheme`. Al activar Composer HUD, las mascotas incluidas en los temas recorren el borde superior del cuadro de entrada y reaccionan al razonamiento, las herramientas y la velocidad de salida. Puedes [probarlas en la galería](https://yuzhiqiang1993.github.io/antigravity-themes/) o [seguir la guía de contribución](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md) para crear un tema y enviarlo mediante un PR.
- **Enrutamiento de subagentes para ahorrar cuota del modelo principal**. Asigna modelos más ligeros a las tareas de investigación, navegación o revisión. Define una política de respaldo global o reglas por rol y tipo exacto para usar el modelo oficial predeterminado, seguir el de la sesión principal o elegir otro.
- **Sesiones entre clientes y títulos con IA**. Reúne las conversaciones de los cuatro clientes en una lista con búsqueda y filtros por proyecto, origen, uso del contexto y reglas de limpieza. Despliega el árbol de sesiones principales y subagentes para comparar sus llamadas y costos. Puedes pedir al modelo que elijas varias propuestas de título cuando el original no resulte útil.
- **Uso local, registros y diagnóstico de red**. Desglosa los Token de entrada sin caché, lectura de caché, salida y razonamiento, junto con la tasa de aciertos de caché, los costos estimados y las comparaciones de velocidad. Admite precios propios para modelos personalizados o intermediados. Consulta las solicitudes completas y las decisiones de cuenta en **Registro de llamadas**, o usa **Diagnóstico de red** para detectar problemas de DNS, TLS directo o de la pasarela local.
- **Copias entre equipos y sincronización con cifrado de extremo a extremo opcional**. Sincroniza el grupo de cuentas de Google y las políticas BYOK mediante una carpeta local de sincronización, como iCloud / OneDrive / Syncthing, repositorios privados de GitHub o Gitee, almacenamiento compatible con S3, como R2 / OSS / COS / MinIO, o WebDAV. También permite exportar copias sin conexión `.agysync` y crea una copia local de reversión antes de combinar los datos.
- **Menor consumo en segundo plano y actualizaciones firmadas**. Incluye bandeja del sistema en macOS, Windows y Linux. El **Modo ligero** libera los recursos de la ventana principal y oculta el icono del Dock en macOS, mientras el proxy y el enrutamiento siguen funcionando. Las actualizaciones desde la aplicación verifican las firmas Ed25519 y los resúmenes SHA-256. Una verificación fallida no permite instalar un archivo sin firma.

<a name="download"></a>

## Descarga

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

O descarga el instalador de tu sistema desde [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). Sustituye `<version>` por la versión publicada.

| Plataforma | Instalador | Indicaciones |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Abre el DMG y arrastra la aplicación a Aplicaciones |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Abre el DMG y arrastra la aplicación a Aplicaciones |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Instalador estándar. La versión nativa no requiere WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Usa `.deb` en Debian/Ubuntu, por ejemplo `linux-x64.deb`, y `.tar.gz` en otras distribuciones |

**Primer inicio en macOS**

La aplicación no dispone de notarización mediante un certificado comercial de Apple Developer. En el primer inicio, macOS puede indicar que está dañada o que no se puede abrir. Comprueba el resumen SHA-256 que aparece junto al archivo en GitHub Releases, mueve la aplicación a Aplicaciones y ejecuta este comando para quitar la cuarentena solo a esta aplicación. Mantén Gatekeeper activado para el resto del sistema.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Avisos de seguridad de Windows**

Este proyecto personal y gratuito no tiene un certificado comercial de firma de código. Windows puede mostrar dos tipos de aviso.

- **SmartScreen, «Windows protegió su PC»**. Tras comprobar que el resumen coincide con el publicado en Releases, pulsa **Más información → Ejecutar de todas formas**.
- **Cuarentena de Windows Defender**. Verifica primero el SHA-256 en PowerShell. Si coincide, añade `%LOCALAPPDATA%\Programs\Antigravity Studio` y la carpeta dedicada que contiene el instalador en **Seguridad de Windows → Protección contra virus y amenazas → Administrar la configuración → Exclusiones**. Evita autorizar un ThreatID de forma global.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Instalación y bandeja del sistema en Linux**

Se ofrecen paquetes `.deb` y `.tar.gz` para `x64` y `arm64`. La bandeja usa menús nativos del escritorio. En GNOME, activa una extensión AppIndicator / StatusNotifier para que aparezca el icono.

**Cierra la aplicación antes de actualizar**

Si la bandeja del sistema está disponible, Studio sigue funcionando en segundo plano al cerrar la ventana principal. Antes de actualizar manualmente, sal desde el menú de la bandeja y haz una copia de seguridad de los datos importantes. Si Studio no puede crear el icono de la bandeja, cerrar la ventana principal también cierra la aplicación.

<a name="usage"></a>

## Uso

> La [guía de uso en línea (en inglés)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) explica el enrutamiento del grupo de cuentas, la configuración BYOK, los subagentes y la resolución de problemas. También puedes leer [docs/en/README.md](../docs/en/README.md) directamente en el repositorio.

**Primeros pasos**

1. **Añade cuentas o modelos**. En **Cuentas**, inicia sesión o importa tus cuentas de Google y activa el grupo si quieres cambios automáticos de cuenta. También puedes elegir un preajuste en **Modelos**, introducir una API Key y activar los modelos que necesites.
2. **Conecta los clientes**. Activa la conexión al proxy para cada cliente en **Enrutamiento**. Para Antigravity CLI, copia el comando de inicio y ejecuta `agy-studio` en la terminal.
3. **Envía un mensaje de prueba**. Elige un modelo en tu cliente y comprueba la solicitud en **Enrutamiento** o **Registro de llamadas**. Si se te pide reiniciar el cliente, guarda primero los archivos abiertos.

**Funcionamiento**

```text
Clientes Antigravity (App / IDE / CLI / extensión de VS Code)
                       │
                       ▼  Solicitudes locales a 127.0.0.1:8321
                       │  Solo escucha de bucle local, puerto configurable
            Pasarela local de Antigravity Studio
                       │
          ┌────────────┴────────────┐
          ▼                         ▼
 Solicitudes oficiales       Modelos personalizados (BYOK)
          │                         │
          ▼                         ▼  Conversión local de protocolos y streaming
 Enrutamiento de cuentas       OpenAI / Anthropic / Gemini /
 Respaldo / Renovación /       DeepSeek / Vertex AI / Ollama ...
 Sesión fija / Rotación
          │
          ▼  Proxy HTTP / SOCKS5 opcional por cuenta
       API oficial de Google
```

<a name="screenshots"></a>

## Capturas de pantalla

<details>
<summary>Enrutamiento, Composer HUD y panel de la bandeja del sistema</summary>

![Composer HUD en el cliente](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="Panel de la bandeja del sistema y Modo ligero" width="388">
</p>

</details>

<details>
<summary>Cuotas, ajustes del grupo y cambio de cuenta del cliente</summary>

![Cuotas y enrutamiento de cuentas](../img/en/account_quota.png)
![Ajustes del grupo de cuentas](../img/en/account_pool_relay.png)
![Cambio de la cuenta iniciada en el cliente](../img/en/account_switch.png)

</details>

<details>
<summary>Modelos, preajustes de proveedores y enrutamiento de subagentes</summary>

![Gestión de modelos](../img/en/model_management.png)
![Preajustes de proveedores](../img/en/provider_presets.png)
![Enrutamiento de subagentes por rol](../img/en/settings_subagent.png)

</details>

<details>
<summary>Sesiones entre clientes y títulos generados con IA</summary>

![Gestión de sesiones entre clientes](../img/en/session_management.png)
![Generación de títulos con IA](../img/en/session_rename_ai.png)

</details>

<details>
<summary>Estadísticas de uso, llamadas, diagnóstico de red y ajustes</summary>

![Estadísticas de uso](../img/en/usage_statistics.png)
![Registro de llamadas](../img/en/activity_logs.png)
![Diagnóstico de red](../img/en/health_doctor.png)
![Ajustes generales](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## Preguntas frecuentes

<details>
<summary>¿Qué hago si el puerto 8321 ya está en uso?</summary>

Studio conserva el puerto configurado para mantener la conexión con los clientes. Elige un puerto libre en **Ajustes → Red** y sigue las indicaciones para actualizar la configuración de los clientes. Los que sigan usando el puerto anterior no podrán conectarse.

</details>

<details>
<summary>¿En qué se diferencian el enrutamiento del grupo y el cambio de cuenta del cliente?</summary>

- **Enrutamiento del grupo**. Elige qué cuenta atiende cada solicitud sin cambiar la cuenta iniciada en el cliente. Ante límites de solicitudes o errores, intenta usar otra cuenta apta. Los reintentos pueden fallar y la respuesta puede interrumpirse.
- **Cambio de cuenta del cliente**. Actualiza sus credenciales locales y, si lo seleccionas, reinicia Antigravity App, el IDE o toda la ventana de VS Code. La CLI se reinicia manualmente. Guarda tu trabajo antes de cambiar.

</details>

<details>
<summary>¿Por qué faltan modelos o fallan las solicitudes al activar el proxy?</summary>

Revisa estos cuatro puntos en orden.

1. Comprueba que el modelo esté activado en **Modelos**.
2. En **Enrutamiento**, comprueba que el proxy local esté funcionando y que el cliente use el puerto activo.
3. Revisa los permisos reales de la cuenta para ese modelo, la cuota restante y los resultados de las pruebas de conexión del proveedor.
4. Consulta **Diagnóstico de red** y **Registro de llamadas** para conocer el error concreto. Si hace falta, guarda tu trabajo y reinicia el cliente por completo.

</details>

<details>
<summary>¿Dónde se guardan mis datos y qué se envía fuera del equipo?</summary>

Las credenciales, los ajustes, el historial de uso y los registros se guardan localmente, sin pasar por un servidor intermediario. El tráfico saliente incluye las solicitudes de modelos de tus clientes a Google o al proveedor configurado, mediante el proxy de salida que elijas, y el texto enviado cuando activas manualmente los títulos con IA o la mejora de prompts. También hay solicitudes ligeras para buscar actualizaciones, obtener avisos, consultar estadísticas de temas y contar instalaciones activas de forma anónima. Estas solicitudes auxiliares no incluyen credenciales ni conversaciones. Antes de compartir registros o capturas, elimina los Token, las API Key y los datos privados. También puedes activar el modo de privacidad en la cabecera de **Enrutamiento**.

En Antigravity App, Composer HUD activa por defecto la predicción del siguiente mensaje. Tras una respuesta, puede enviar automáticamente al modelo elegido fragmentos de hasta tres intercambios recientes de la conversación actual y consumir cuota. Puedes desactivarla o elegir un modelo local en las preferencias del HUD.

</details>

<a name="contributors"></a>

## Colaboradores

Gracias a quienes han ayudado a mejorar Antigravity Studio con reportes de errores, diagnósticos a nivel de código, propuestas de funciones y apoyo comunitario (ordenados por volumen y profundidad de contribución). Los creadores de temas aparecen en [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Comunidad y soporte

Si Studio te ahorra tiempo, puedes apoyar el proyecto con una estrella en GitHub.

- **Temas de la comunidad**. Explora la [galería interactiva](https://yuzhiqiang1993.github.io/antigravity-themes/) o envía tu tema claro y oscuro con mascota mediante un PR a [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes). Tras la fusión, aparecerá en la galería de Studio y en la clasificación de creadores.
- **Errores e ideas**. Abre una incidencia en [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) con la versión de la aplicación y del sistema, los pasos para reproducir el problema y los errores sin datos sensibles. No publiques Token, API Key ni conversaciones privadas.
- **Preguntas y debates**. Comparte flujos de trabajo o consulta dudas de configuración en [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Historial de estrellas del proyecto en GitHub" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## Licencia y aviso legal

- **Licencia**. [Licencia MIT](../LICENSE).
- **Aviso legal**. Herramienta independiente de terceros, sin afiliación con Google ni Antigravity. Respeta las condiciones de cada proveedor. Los grupos de cuentas y los proxies por cuenta no permiten eludir sus reglas de acceso, cuotas ni controles de riesgo. El proyecto no garantiza evitar suspensiones, mantener la disponibilidad ni impedir las interrupciones de solicitudes. Evalúa los riesgos y guarda copias de tus cuentas y datos importantes.
