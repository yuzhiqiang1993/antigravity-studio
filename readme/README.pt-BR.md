<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Companheiro desktop nativo e gateway BYOK local para o Google Antigravity — App, IDE, CLI e VS Code.**

Conecte DeepSeek, Claude ou Ollama local direto ao seletor nativo do Antigravity sem perder contexto · Composer HUD ao vivo, temas claro/escuro e sprites em pixel · Funciona com uma única conta, pool multiconta opcional · 100% local, sem servidor intermediário.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · **Português (Brasil)** · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Versão](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Licença](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Plataformas](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Destaques](#features) · [Instalar](#download) · [Instalação com IA](#ai-setup) · [Temas](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Guia (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Início rápido](#usage) · [Demo](#demo-video) · [FAQ](#faq) · [Changelog](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Composer HUD ao vivo e sprite em pixel reativo" width="100%"><br/>
      <sub><b>Composer HUD &amp; Sprites ao vivo</b> · reage ao raciocínio, ferramentas e velocidade junto a cotas, cache, TTFT/TPS e contexto</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="Esquadrão 1:1 de mini sprites para subagentes" width="100%"><br/>
      <sub><b>Esquadrão 1:1 de subagentes</b> · cria mini clones durante subagentes; skins declarativas sem JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34+ provedores pré-configurados (BYOK)" width="100%"><br/>
      <sub><b>34+ modelos no seletor nativo (BYOK)</b> · alterne entre DeepSeek, Claude, Vertex AI e Ollama no meio do chat sem perder contexto</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Loja comunitária de temas claro/escuro" width="100%"><br/>
      <sub><b>Temas duplos &amp; oficina de cores</b> · 21+ temas claro/escuro e <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">galeria interativa</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Painel nativo unificado do Antigravity Studio" width="100%">
      </picture><br/>
      <sub><b>Hub nativo para os 4 clientes</b> · Go + MyGo (sem WebView2), conectando App, IDE, CLI e VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Estatísticas locais de uso e economia de cache" width="100%"><br/>
      <sub><b>Uso local e estimativa de custo</b> · tokens, taxa de cache, gasto estimado e divisão por cliente</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Destaques

- **Modelos externos e locais no Antigravity nativo (BYOK)** — Conecte OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu ou Ollama / LM Studio / vLLM locais (34 presets + personalizado) direto no seletor nativo. Troque de modelo no meio do chat mantendo contexto e ferramentas, e redirecione subagentes ou PolicyGuardian para modelos locais ou mais baratos.
- **Composer HUD, temas comunitários e sprites em pixel** — Barra leve acima do compositor com rota ativa, cota de 5 h/semanal, TTFT/TPS, cache, detalhamento de contexto, refino de prompt e previsão da próxima mensagem (App). Inclui galeria [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) com sprites sem JS e flags experimentais.
- **Sem fricção com uma conta, multiconta opcional** — Com uma conta, basta manter o pool desligado para usar BYOK, HUD, temas, sessões e estatísticas. Com várias contas, conte com cofre local (senhas e 2FA ao vivo), navegadores isolados por conta e 4 estratégias opcionais de rotação.
- **4 clientes, sincronização E2EE e plano de controle IA** — App nativo em Go + MyGo (sem WebView2, 10 idiomas), busca de sessões entre clientes, sincronização criptografada Argon2id + XChaCha20-Poly1305 e instalação em um clique de `studioctl` + `SKILL.md` / MCP.

<a name="download"></a>

## Instalação

### Opção 1: Gerenciador de pacotes (recomendado)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Opção 2: Peça para sua IA instalar

Envie este prompt curto para qualquer assistente com terminal (Antigravity, Claude Code, Codex, Cursor). Guia detalhado: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Me ajude a instalar e configurar o Antigravity Studio nesta máquina (https://github.com/yuzhiqiang1993/antigravity-studio).
Leia primeiro docs/en/AI_INSTALL.md, priorize Homebrew / WinGet (ou verifique o SHA-256 do Release oficial como alternativa) e explique cada etapa de forma simples.
Peça permissão antes de usar sudo ou confirmar avisos de segurança, e nunca peça senhas, tokens ou API keys no chat.
```

### Opção 3: Download manual

Baixe o instalador em [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (substitua `<version>` pela tag):

| Plataforma | Instalador | Notas |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Abrir DMG e arrastar para Aplicativos |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Mesmo processo |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Sem WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` no Debian/Ubuntu, `.tar.gz` nas demais distros |

<details>
<summary><b>Notas de primeira execução (macOS, Windows, Linux e atualização manual)</b></summary>

Compilações pessoais sem assinatura comercial; prefira Homebrew / WinGet ou confira o SHA-256 antes de abrir:

- **macOS**: após conferir o SHA-256, remova a quarentena só deste app: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: confira com `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256`, depois **Mais informações → Executar assim mesmo** (ou adicione apenas `%LOCALAPPDATA%\Programs\Antigravity Studio` às exclusões).
- **Linux**: no GNOME ative uma extensão AppIndicator. Saia pela bandeja antes de reinstalar manualmente.

</details>

<a name="usage"></a>

## Início rápido

> Guia completo: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **Configure o que precisar**: adicione um provedor em **Models**, escolha um tema/sprite em **Customize**, ou deixe o pool desligado para usar sua conta atual.
2. **Conecte os clientes**: clique em **Connect** no **Gateway Hub** (no CLI rode `agy-studio`).
3. **Converse normalmente**: selecione o modelo no cliente nativo e acompanhe tudo no HUD e nos logs.

<a name="demo-video"></a>

## Demonstração

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## Mais capturas

<details>
<summary>Ver todas as capturas (HUD, modelos, cofre, navegadores isolados, sessões e sincronização)</summary>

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

## Perguntas frequentes

<details>
<summary>Posso usar o Antigravity Studio com apenas uma conta Google?</summary>

Sim. O pool multiconta é opcional; com ele desligado você continua usando BYOK, Composer HUD, temas e sprites, sessões e analítica local normalmente.

</details>

<details>
<summary>Onde ficam armazenados os meus dados?</summary>

Credenciais, configurações, estatísticas e logs ficam somente na sua máquina, sem servidor intermediário.

</details>

## Colaboradores

Obrigado a todos que ajudam a evoluir o Antigravity Studio com relatos, diagnósticos e sugestões. Criadores de temas em [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Suporte e licença

- Se economizou seu tempo, uma Star ajuda muito. Temas em [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) e relatos em [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues).
- **Licença**: [MIT License](../LICENSE). Ferramenta independente de terceiros, sem vínculo com o Google ou o Antigravity.
