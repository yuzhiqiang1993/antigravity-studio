[全书目录](README.md) · [下一章：中枢与四端接入 →](02-overview-and-hosts.md)

# 第 1 章：安装与 3 分钟上手

Studio 是装在你电脑上的本地网关。Antigravity 客户端（App、IDE、CLI、VS Code 插件）接入之后，请求先发到本机 `127.0.0.1:8321`，由它挑账号、或者转给你自己的 Key，再发出去。

配置、账号、用量、日志都在本机。没有中转服务器，也不上报数据。它只听本机回环地址，浏览器和其他软件的流量不会经过这里。服务商的配额、权限和风控它绕不过去，多账号只是少手动切号，不防封号。

## 下载哪个包

去 [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) 下对应系统的包，`<version>` 换成实际版本号。

| 平台 | 安装包 | 怎么装 |
| :--- | :--- | :--- |
| macOS（Apple 芯片） | `Antigravity-Studio-<version>-macos-arm64.dmg` | 打开 DMG，拖进「应用程序」 |
| macOS（Intel） | `Antigravity-Studio-<version>-macos-x64.dmg` | 同上 |
| Windows（x64） | `Antigravity-Studio-<version>-windows-x64.exe` | 双击安装。依赖 Edge WebView2，Win10/11 一般自带 |
| Linux | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Debian / Ubuntu 用 `.deb`，其他发行版解压 `.tar.gz` |

M 系列 Mac 别下 x64 包。能跑，走 Rosetta，白耗资源。

## 第一次打开被拦了

没买苹果公证，也没买 Windows 商业签名，第一次被拦是正常的。放行前先对一下 Release 页上的 SHA-256，确认文件没下坏。

### macOS

双击多半提示“已损坏”或“无法打开”。文件没坏，是 Gatekeeper 给下载文件打了隔离标记。

```bash
shasum -a 256 Antigravity-Studio-<version>-macos-arm64.dmg
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

第一条对摘要，第二条只给这一个应用去掉隔离。别用 `spctl --master-disable` 把整台机器的拦截关了。

### Windows

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

SmartScreen 蓝框点「更多信息」→「仍要运行」。被 Defender 隔离的话，把安装目录 `%LOCALAPPDATA%\Programs\Antigravity Studio` 加进排除项。按目录排除就行，别按威胁类型全局放行。

### Linux

```bash
sudo apt install ./Antigravity-Studio-<version>-linux-x64.deb
```

ARM 机器换 `arm64` 包。GNOME 默认不显示托盘图标，要先装 AppIndicator 扩展，不然关了主窗口就找不到它。

## 覆盖安装前先退出

点主窗口的关闭按钮，程序只是藏进托盘，网关还在跑。覆盖安装前先在托盘点「退出」，确认进程没了，再装新包。配置目录和 `~/.gemini/antigravity` 下的日志库建议顺手备份一份，路径在第 10 章。

走应用内更新不用管这些。安装包会先验 Ed25519 签名和 SHA-256，校验不过直接拒装。正在生成的回复没结束时，它会先问你要不要等。

## 三件容易搞混的事

### 8321 端口和出站代理不是一回事

| | 本地端口（默认 8321） | 出站代理 |
| :--- | :--- | :--- |
| 方向 | 客户端 → Studio | Studio → Google / 第三方 |
| 改哪里 | 设置 → 网络代理 → 本地监听端口 | 设置 → 网络代理 → 出站代理。单个账号也能单独配 |
| 配错了 | 客户端连不上 Studio | Studio 收到了请求，发出去超时、断流或地区受限 |

端口被占了它不会自己换一个，免得已经接入的客户端全指错地方。改完端口，回中枢把客户端重新接入一次。

### 账号池调度和切换登录账号不是一回事

| | 账号池调度 | 切换登录账号 |
| :--- | :--- | :--- |
| 改不改客户端登录 | 不改 | 改客户端本地保存的凭据 |
| 什么时候换号 | 每条请求发出时挑 | 切完重启，之后一直用新号 |
| 要不要重启 | 不用 | 要。CLI 得自己在终端重开 |

在账号页把调度关掉，不是暂停自动换号。关掉之后请求只走客户端当前登录的那个号，不跨号接力。

### 官方模型和自带 Key 不是一回事

官方模型走 Google，扣账号池里的 Gemini / Claude 额度。BYOK 走你填的服务商或本地模型，扣你自己的 Key，不选号。BYOK 模型要先在「模型」页打开，才会出现在客户端下拉里。

## 三步跑通

1. **准备号或 Key**。「账号」页登录一个 Google 账号并打开账号池，或者在「模型」页填一个 API Key 并打开模型。账号卡上出现额度，或者模型连通测试通过，就算好了。
2. **接入客户端**。中枢左侧卡片点「接入」。显示「已接入」或橙色「待重启生效」都算接上了。
3. **发一句话**。客户端里随便问一句。中枢底部滚出这条请求，或者日志页多一条记录，就通了。

第 2 步最容易卡。客户端已经开着、但不是从 Studio 打开的，点接入后会停在「待重启生效」。保存好工作，点卡片上的「重启生效」。自己从桌面图标重开，App 经常还是读不到配置。

CLI 没法替你开终端。点「接入」后，再点「启动命令」复制到终端：

```bash
agy-studio --dangerously-skip-permissions
```

这条命令执行前不再逐条问你。不想跳过确认，删掉后面那个参数。

## 请求怎么走

```text
客户端 (App / IDE / CLI / VS Code)
        │
        ▼  127.0.0.1:8321
  Studio ──写本地日志──► 用量与调用记录
        │
        ├── 官方模型 ──► 账号池挑号 ──► 出站代理 ──► Google
        │
        └── BYOK ──► 本地转协议 ──► 出站代理 ──► 第三方或本地模型
```

进不了中枢，查接入状态和端口。进了中枢出不去，查出站代理。官方返回 403 或 429，查账号额度和权限。

## 第一次没通

| 现象 | 先看 | 常见原因 |
| :--- | :--- | :--- |
| 下拉里没有 BYOK 模型 | 模型页 | 模型没打开，或者客户端接入后没重启 |
| 客户端一直绕过账号池或看不到自定义模型 | 中枢客户端卡片 / 启动预检 | 客户端本机配置过 Gemini API Key，按卡片或弹窗提示一键清除即可 |
| 中枢一条记录都没有 | 客户端卡片 | 「官方直连」是没接入，「待重启生效」是老进程还在 |
| 顶栏胶囊变红 | 点开胶囊 | 节点地区不对、超时或被拦截，换节点后点重试 |
| 报 429 或额度耗尽 | 账号页 | 账号池没开，阈值把号都筛掉了，或者真没额度 |
| 终端找不到 `agy-studio` | `PATH` | macOS / Linux 上脚本在 `~/.local/bin`，没加进 PATH |

侧栏底部常驻当前网络状态与出口地区，连不上时点开就能直接跑网络体检或筛可用节点。日志和网络体检分别在第 9 章、第 10 章。

---

[返回全书目录](README.md) · [下一章：中枢与四端接入 →](02-overview-and-hosts.md)
