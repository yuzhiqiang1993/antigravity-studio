<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Ferramenta de desktop para rotear várias contas e usar um proxy local de modelos no Antigravity. Funciona no seu computador, sem servidor intermediário.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · **Português (Brasil)** · [Bahasa Indonesia](README.id.md) · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Versão](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Licença](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Instalação com IA](#ai-setup) · [Vídeo de demonstração](#demo-video) · [Recursos](#features) · [Temas](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Download](#download) · [Como usar](#usage) · [Guia de uso (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Capturas de tela](#screenshots) · [Perguntas frequentes](#faq) · [Notas de versão](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Prévia da central do Antigravity Studio" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## Não sabe como baixar e instalar? Copie este prompt e envie para sua IA

Cole o texto abaixo em qualquer assistente de IA com acesso ao terminal ou desktop (Antigravity, Claude Code, Codex, Cursor etc.). Ele detectará seu sistema, verificará e instalará a versão mais recente do Antigravity Studio, configurará o módulo de IA (`studioctl`, `SKILL.md` / MCP) e guiará você nos próximos passos:

```text
Ajude-me a baixar, instalar e configurar o Antigravity Studio do zero neste computador (repositório: https://github.com/yuzhiqiang1993/antigravity-studio). Explique cada etapa em linguagem simples para que eu não precise procurar instaladores manualmente:

1. Detecte meu sistema operacional e arquitetura de CPU (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64); se uma versão anterior estiver em execução, lembre-me de encerrá-la primeiro pelo ícone da bandeja.
2. Instale e abra a versão oficial mais recente usando um gerenciador de pacotes quando disponível (peça minha confirmação antes de usar sudo, confiar em um tap ou alterar alertas de segurança; nunca pule a verificação nem desative o Gatekeeper/Defender globalmente):
   - macOS: se o Homebrew (`brew`) estiver instalado, prefira `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (ou `brew upgrade --cask --no-quarantine antigravity-studio` se já foi instalado via Homebrew); se não houver Homebrew ou falhar, siga para o passo 3;
   - Windows: se o `winget` estiver disponível e encontrar `yuzhiqiang1993.AntigravityStudio`, prefira `winget install --id yuzhiqiang1993.AntigravityStudio -e` (o WinGet valida o hash automaticamente); se ainda não estiver listado ou falhar, siga para o passo 3;
   - Linux (ou alternativa no macOS/Windows): siga o passo 3.
3. Instalação direta via GitHub Releases (alternativa): leia https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (ou https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) para obter o instalador e o SHA-256 oficial; baixe e confira o SHA-256 local (pare imediatamente se não bater):
   - macOS: monte o DMG, copie `Antigravity Studio.app` para `/Applications` e, após conferir o hash e receber meu aval, remova a quarentena apenas deste app com `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: execute o instalador `.exe` e, se o SmartScreen ou o Defender avisarem, oriente-me a liberar com segurança após validar o SHA-256;
   - Linux: instale o `.deb` no Debian/Ubuntu ou extraia o `.tar.gz` em outras distribuições.
4. Instale e conecte os recursos do módulo de IA do Studio:
   - Oriente-me a clicar na configuração em um clique na tela inicial do Studio (ou na barra lateral em «Assistente de IA e guia») para instalar o `studioctl` e o guia `SKILL.md` dos assistentes locais detectados (Antigravity / ~/.agents / Claude Code / Codex / Cursor); se você usar MCP, explique como copiar o JSON do MCP da mesma tela e ativá-lo;
   - Quando terminar, execute `studioctl status --json` (ou `<binario-instalado> ctl status --json` se o `studioctl` ainda não estiver no PATH) para confirmar a conexão e `studioctl update changelog --json` para resumir os principais destaques da versão atual.
5. Por fim, liste o que ainda falta configurar e pergunte por onde quero começar (conectar clientes do Antigravity, entrar com contas Google e ativar o pool, adicionar modelos BYOK/locais, configurar navegadores e proxies isolados por conta ou explorar temas e mascotes da comunidade) e me acompanhe passo a passo. Nunca peça senhas, tokens, chaves de API ou frases de backup no chat. Quando tudo estiver funcionando bem, fique à vontade para compartilhar os links do repositório principal e do repositório de temas https://github.com/yuzhiqiang1993/antigravity-themes para eu salvar ou dar Star.
```

<a name="demo-video"></a>

## Vídeo de demonstração

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> Demonstração com narração em chinês (`02:18`) sobre integração dos quatro clientes, alternância automática entre contas, proxy por conta e links do Google, BYOK com DeepSeek / Ollama, Composer HUD, sessões entre clientes e uso local.

<a name="features"></a>

## Recursos

- **Interface em 10 idiomas**. Chinês simplificado, chinês tradicional, inglês, japonês, coreano, espanhol, português do Brasil, indonésio, vietnamita e russo. Escolha em **Configurações → Geral → Idioma** para alterar a janela principal, a bandeja e o Composer HUD juntos. Essa opção não define o idioma das respostas dos modelos. Os avisos usam as traduções fornecidas por quem os publica e podem recorrer a outro idioma quando a tradução não estiver disponível.
- **Integração com os quatro clientes**. Detecta Antigravity App, Antigravity IDE, Antigravity CLI e a extensão do VS Code automaticamente. Conecte ao proxy local ou restaure o acesso oficial direto com um clique. Os clientes de desktop aceitam argumentos extras de inicialização e passam por uma verificação rápida do nó de proxy e do catálogo de modelos antes de abrir.
- **Grupo de contas para lidar com limites de solicitações**. Gerencie suas contas do Google em um só painel e acompanhe as cotas de 5 horas e semanais dos grupos Gemini e Claude. Há quatro estratégias de roteamento — Reserva prioriza a conta principal, Por renovação usa antes a cota que renova mais cedo, Sessão fixa preserva os acertos de cache e Rodízio distribui o consumo por peso. O limite para troca considera as duas janelas de cota. Cada conta pode ter seu próprio proxy HTTP/SOCKS5, com ativação de contas em lote e 18 links úteis do Google.
- **Sua própria chave de API com BYOK**. Mais de 30 predefinições para OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu e modelos locais com Ollama, LM Studio e vLLM. No Vertex AI, arraste o JSON de uma conta de serviço para usar os créditos do projeto. Teste latência, ajuste os recursos dos modelos e configure o limite de preparação da compactação de contexto. Esse ajuste antecipa a compactação pelo cliente sem aumentar a capacidade real do modelo.
- **Topologia ao vivo e Composer HUD**. Veja qual cliente usou qual conta, o motivo da escolha e o modelo que realmente respondeu. O modo de privacidade no cabeçalho oculta informações sensíveis antes de compartilhar capturas. Nos clientes compatíveis, uma barra compacta acima do campo de mensagem mostra conta ativa, cota restante, velocidade e uso do contexto, além de otimizar o prompt com um clique.
- **Galeria de temas e mascotes interativos no campo de mensagem**. Explore o catálogo da comunidade [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), instale temas claros e escuros com um clique, receba avisos de atualização, ajuste cores e fundos visualmente e exporte `.agtheme`. Com o Composer HUD ativo, os mascotes incluídos nos temas passeiam acima do campo de mensagem e reagem ao raciocínio, às ferramentas e à velocidade de saída. Experimente na [galeria interativa](https://yuzhiqiang1993.github.io/antigravity-themes/) ou [envie seu tema por PR](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md).
- **Roteamento de subagentes para poupar a cota principal**. Pesquisa, navegação e revisão podem usar modelos mais leves. Defina uma política global de fallback ou regras por função e tipo exato de agente para usar o padrão oficial, seguir a sessão principal ou fixar outro modelo.
- **Sessões entre clientes e títulos com IA**. Reúna as conversas dos quatro clientes em uma lista pesquisável. Filtre por projeto, origem, uso de contexto ou regras de limpeza e expanda as árvores de sessões e subagentes para comparar custos. Se o título padrão não ajudar, escolha um modelo para gerar algumas opções curtas com um clique.
- **Uso local, registros e diagnóstico de rede**. Consulte entrada, leitura de cache, saída e raciocínio em tokens, taxa de acertos de cache, custo estimado e comparações de velocidade, com regras de preços personalizadas. Para investigar falhas, veja os dados completos da solicitação e a decisão de roteamento em **Registro de chamadas** ou execute **Diagnóstico de rede** para localizar problemas de DNS, TLS direto ou gateway local.
- **Backup entre dispositivos e sincronização com criptografia opcional de ponta a ponta**. Sincronize o grupo de contas do Google e as políticas de roteamento BYOK por pasta local com iCloud / OneDrive / Syncthing, repositórios privados do GitHub ou Gitee, armazenamento compatível com S3 como R2 / OSS / COS / MinIO ou WebDAV. Também há backups offline `.agysync`, com cópias locais automáticas para reversão antes de mesclar os dados.
- **Leve em segundo plano e com atualizações assinadas**. Há bandeja do sistema no macOS, Windows e Linux. O **Modo leve** libera os recursos da janela principal e oculta o ícone do Dock no macOS, enquanto o proxy e o roteamento continuam funcionando. As atualizações no aplicativo verificam assinaturas Ed25519 e resumos SHA-256, sem instalar binários não assinados quando a verificação falha.

<a name="download"></a>

## Download

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

Ou baixe o instalador do seu sistema em [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). Substitua `<version>` pela versão publicada.

| Plataforma | Instalador | Observações |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Abra o DMG e arraste para Aplicativos |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Abra o DMG e arraste para Aplicativos |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Instalador padrão. A versão nativa dispensa o WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Use `.deb` no Debian/Ubuntu, como `linux-x64.deb`, e `.tar.gz` nas demais distribuições |

**Primeira abertura no macOS**

As versões não têm notarização com um certificado comercial Apple Developer. Por isso, o macOS pode indicar que o aplicativo está “danificado” ou “não pode ser aberto” na primeira execução. Confira o SHA-256 exibido ao lado do arquivo no GitHub Releases, mova o aplicativo para Aplicativos e remova a quarentena apenas desse aplicativo. Mantenha o Gatekeeper ativado no sistema.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Avisos de segurança do Windows**

Este projeto pessoal gratuito não tem certificado pago de assinatura de código. O Windows pode apresentar dois tipos de alerta.

- **SmartScreen com “O Windows protegeu o computador”**. Depois de confirmar a origem no Release oficial e conferir o hash, clique em **Mais informações** → **Executar assim mesmo**.
- **Quarentena do Windows Defender**. Confira primeiro o SHA-256 no PowerShell. Se corresponder, adicione `%LOCALAPPDATA%\Programs\Antigravity Studio` e a pasta específica onde está o instalador em **Segurança do Windows → Proteção contra vírus e ameaças → Gerenciar configurações → Exclusões**. Não libere um ThreatID globalmente.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Instalação e bandeja no Linux**

As arquiteturas `x64` e `arm64` têm pacotes `.deb` e `.tar.gz`. A bandeja usa menus nativos do desktop. No GNOME, ative uma extensão AppIndicator / StatusNotifier para exibir o ícone.

**Saia da versão anterior antes de atualizar**

Quando a bandeja do sistema está disponível, o Studio continua em segundo plano ao fechar a janela principal. Antes de atualizar manualmente, saia pelo menu da bandeja e faça backup dos dados importantes. Se o Studio não conseguir criar o ícone na bandeja, fechar a janela principal encerra o aplicativo.

<a name="usage"></a>

## Como usar

> O [guia de uso on-line (em inglês)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) explica o roteamento de contas, BYOK, subagentes, diagnóstico de rede e solução de problemas. Você também pode ler [docs/en/README.md](../docs/en/README.md) no repositório.

**Comece em três passos**

1. **Adicione contas ou modelos**. Em **Contas**, entre com contas do Google ou importe-as e ative o grupo para alternar automaticamente. Em **Modelos**, você também pode escolher uma predefinição, informar a API Key e ativar os modelos desejados.
2. **Conecte os clientes**. Na **Central de rotas**, ative o proxy para cada cliente. Para Antigravity CLI, copie o comando de inicialização e execute `agy-studio` no terminal.
3. **Envie uma mensagem de teste**. Selecione um modelo no cliente e confira a rota na **Central de rotas** ou em **Registro de chamadas**. Se houver um pedido para reiniciar o cliente, salve os arquivos abertos antes.

**Como funciona**

```text
Clientes Antigravity (App / IDE / CLI / Extensão do VS Code)
                          │
                          ▼  Solicitações locais para 127.0.0.1:8321
                             Apenas loopback, porta configurável
               Gateway local do Antigravity Studio
                          │
          ┌───────────────┴───────────────────┐
          ▼                                   ▼
  Chamadas oficiais                  Chamadas personalizadas (BYOK)
          │                                   │
          ▼                                   ▼  Conversão local de protocolo e streaming
  Roteamento de contas              OpenAI / Anthropic / Gemini /
 (Reserva/Renovação/Fixa/Rodízio)     DeepSeek / Vertex AI / Ollama ...
          │
          ▼  Proxy HTTP / SOCKS5 opcional por conta
    API oficial do Google
```

<a name="screenshots"></a>

## Capturas de tela

<details>
<summary>Central de rotas, Composer HUD e painel da bandeja</summary>

![Composer HUD do cliente](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="Painel da bandeja do sistema e Modo leve" width="388">
</p>

</details>

<details>
<summary>Cotas, configuração do grupo e troca de conta nos clientes</summary>

![Cotas das contas e roteamento](../img/en/account_quota.png)
![Configuração do grupo de contas](../img/en/account_pool_relay.png)
![Troca da conta conectada no cliente](../img/en/account_switch.png)

</details>

<details>
<summary>Modelos, predefinições de provedores e roteamento de subagentes</summary>

![Gerenciamento de modelos](../img/en/model_management.png)
![Predefinições de provedores](../img/en/provider_presets.png)
![Roteamento de subagentes por função](../img/en/settings_subagent.png)

</details>

<details>
<summary>Sessões entre clientes e títulos gerados por IA</summary>

![Gerenciamento de sessões entre clientes](../img/en/session_management.png)
![Geração de títulos com IA](../img/en/session_rename_ai.png)

</details>

<details>
<summary>Estatísticas de uso, registros de chamadas, diagnóstico de rede e configurações</summary>

![Estatísticas de uso](../img/en/usage_statistics.png)
![Registros de chamadas](../img/en/activity_logs.png)
![Diagnóstico de rede](../img/en/health_doctor.png)
![Configurações gerais](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## Perguntas frequentes

<details>
<summary>E se a porta 8321 já estiver em uso?</summary>

O Studio mantém a porta configurada para preservar as conexões existentes dos clientes. Escolha uma porta livre em **Configurações → Rede** e siga a orientação para sincronizar a alteração com os clientes. Os que continuarem usando a porta antiga não conseguirão se conectar.

</details>

<details>
<summary>Qual é a diferença entre rotear o grupo e trocar a conta conectada no cliente?</summary>

- **Roteamento do grupo de contas** escolhe a conta que atende cada solicitação enviada, sem alterar o login do cliente. Em caso de limite ou erro, tenta outra conta apta do grupo. As novas tentativas podem falhar ou causar interrupção.
- **Trocar a conta conectada no cliente** atualiza as credenciais locais e, conforme as opções selecionadas, reinicia Antigravity App, IDE ou toda a janela do VS Code. Reinicie a CLI manualmente no terminal. Salve o trabalho antes de trocar.

</details>

<details>
<summary>Por que faltam modelos ou as solicitações falham depois de ativar o proxy?</summary>

Confira estes quatro pontos em ordem.

1. Veja se o modelo desejado está ativo em **Modelos**.
2. Na **Central de rotas**, verifique se o proxy local está funcionando e se o cliente está conectado à porta em uso.
3. Confira o acesso real da conta ao modelo, a cota restante e os resultados do teste de conexão do provedor.
4. Consulte **Diagnóstico de rede** e **Registro de chamadas** para identificar o erro. Se necessário, salve o trabalho e reinicie o cliente por completo.

</details>

<details>
<summary>Onde os dados ficam e o que sai do meu computador?</summary>

Credenciais, configurações, histórico de uso e registros ficam no seu computador, sem servidor intermediário. O tráfego externo inclui as solicitações dos clientes aos modelos, enviadas ao Google ou ao provedor configurado pelo proxy de saída escolhido, o texto enviado quando você aciona títulos com IA ou a otimização de prompts e solicitações leves para verificar atualizações, buscar avisos, consultar estatísticas de temas e contar instalações ativas anonimamente. Essas solicitações de serviço não incluem credenciais nem conteúdo das conversas. Antes de compartilhar registros ou capturas, remova tokens, chaves de API e dados privados ou ative o modo de privacidade no cabeçalho da **Central de rotas**.

No Antigravity App, a previsão da próxima mensagem vem ativada no Composer HUD. Após uma resposta, trechos de até três trocas recentes da conversa atual podem ser enviados automaticamente ao modelo escolhido e consumir sua cota. Você pode desativar o recurso ou escolher um modelo local nas preferências do HUD.

</details>

<a name="contributors"></a>

## Contribuidores

Agradecemos a todos que ajudaram a evoluir o Antigravity Studio com relatos de bugs, diagnósticos em nível de código, sugestões de recursos e apoio à comunidade (ordenados por volume e profundidade das contribuições). Os criadores de temas aparecem em [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Apoie o projeto

Se o Studio poupa seu tempo, deixe uma estrela no GitHub.

- **Temas da comunidade**. Explore a [galeria interativa de temas](https://yuzhiqiang1993.github.io/antigravity-themes/) ou envie um PR ao [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) com seu tema claro e escuro e mascote interativo. Após a mesclagem, o tema aparece na aba **Galeria** do Studio e passa a contar na classificação de criadores.
- **Falhas e sugestões**. Abra um [GitHub Issue](https://github.com/yuzhiqiang1993/antigravity-studio/issues) com a versão do aplicativo, a versão do sistema, os passos para reproduzir e os erros sem dados sensíveis. Nunca publique tokens, chaves de API ou conversas privadas.
- **Dúvidas e discussões**. Tire dúvidas de configuração ou compartilhe fluxos de trabalho no [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Histórico de estrelas no GitHub" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## Licença e aviso de responsabilidade

- **Licença**. [Licença MIT](../LICENSE).
- **Responsabilidade**. Ferramenta independente de terceiros, sem vínculo com Google ou Antigravity. Respeite os termos de cada provedor. O grupo de contas e os proxies individuais estão sujeitos às permissões, cotas e controles de risco dos provedores. Não há garantia contra suspensão de contas, indisponibilidade ou interrupção das solicitações. Avalie os riscos e faça backup de contas e dados importantes.
