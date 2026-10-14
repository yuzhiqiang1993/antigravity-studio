# Antigravity Studio 构建与打包指南

本项目提供标准化的跨平台自动化构建脚本 `app_build.sh`，封装了 Compose Multiplatform Desktop 的全套构建、测试、运行与安装包分发流水线，支持 Debug/Release 环境隔离与产物校验。

---

## 一、命令列表

### 基本操作命令

| 命令 | 说明 | 常用参数 |
| :--- | :--- | :--- |
| `./app_build.sh clean` | 清理项目构建缓存与所有模块产物 | 无 |
| `./app_build.sh test` | 运行项目全量单元测试与逻辑验证 | 无 |
| `./app_build.sh run` | 本地快速启动运行桌面端应用 | `--build-type <debug\|release>` |
| `./app_build.sh dist` | 构建免安装独立 App 目录（构建速度最快） | `--build-type <debug\|release>` |
| `./app_build.sh build` 或 `package` | 构建指定或全量平台安装分发包 | `--formats`, `--build-type` |
| `./app_build.sh assemble` | 执行完整发布流水线（clean + test + package + summary） | `--formats`, `--skip-test`, `--open` |
| `./app_build.sh help` | 显示脚本帮助说明与使用示例 | 无 |

---

## 二、参数与选项说明

### 1. 构建环境 (`--build-type`)

构建类型由 `-PbuildType` 在编译期注入 `BuildInfo` 常量；Compose 普通任务与 Release 任务决定是否经过 ProGuard。脚本会同时选择匹配的任务并传递该参数，二者不能互相替代：

| 构建类型 | 默认行为 | `BuildInfo.DEBUG` | 用途与说明 |
| :--- | :--- | :--- | :--- |
| **`debug`** | 本地 `run` 默认 | `true` | 开发调试使用：保留原始 JSON、修改后 JSON 协议审查等开发者入口，输出详尽调试日志 |
| **`release`** | `dist` / `build` / `assemble` 默认 | `false` | 正式分发使用：隐藏内部调试入口，开启 ProGuard 代码裁剪与名称混淆 |

`run` 不指定参数时使用 debug；显式传入 `--build-type release` 时会执行 `runRelease`。Release 配置为 `isEnabled=true`、`obfuscate=true`、`optimize=true`：**在代码裁剪与名称混淆之外，同时开启 ProGuard 深度字节码优化**（方法内联、常量折叠与死代码消除），并配合 `-repackageclasses` 包平坦化对抗逆向。为避免优化引入运行时缺陷，`proguard-rules.pro` 做了三处定向收敛：禁止返回类型特化（`!method/specialization/returntype`，防止 coroutine `launch` 被改写触发 VerifyError）、保留所有 `volatile` 字段名（供 atomicfu 按名反射）、`UsageAggregator` 仅保留裁剪与混淆而不做成员优化（防止聚合后 StackMap 非法导致用量页无限骨架屏）。

混淆以业务稳定性为先：保留已验证的反射、JNI、服务加载和资源规则，不以重命名比例为目标，也不为了删除日志开启全局优化。Release 通过 `BuildInfo.DEBUG` 编译期移除统一日志入口的全部级别打印及消息 Lambda，环境变量、JVM 参数和运行期开关均不能重新开启；Debug 继续保留日志能力。更新下载器同样使用统一入口，业务活动记录、数据持久化和用户可见错误提示不删除。SLF4J 继续使用 no-op 实现；不重定向全局 stdout/stderr 来掩盖 JVM 或原生库的致命错误。

### 2. 打包格式 (`--formats`)

可指定构建单种或多种分发格式，多个格式使用半角逗号 `,` 分隔：

| 格式名称 | 适用操作系统 | 产物类型说明 |
| :--- | :--- | :--- |
| **`dmg`** | macOS | 苹果标准 DMG 磁盘挂载镜像（最常用的 macOS 分发格式） |
| **`pkg`** | macOS | macOS 标准安装器包 |
| **`app`** | macOS | 免安装的 `.app` 原生独立应用程序目录 |
| **`msi`** | Windows | Windows Installer 安装包 |
| **`exe`** | Windows | Windows 可执行独立安装器 |
| **`deb`** | Linux | Debian / Ubuntu 常用 deb 安装包 |
| **`rpm`** | Linux | Fedora / RHEL / openSUSE 常用 rpm 安装包 |
| **`all`** | 当前系统 | 自动构建当前操作系统支持的全部安装包格式（默认值） |

### 3. 辅助控制参数

- **`--skip-test`**：在执行 `assemble` 完整发布流程时跳过单元测试（适用于紧急打包验证）。
- **`--open`**：构建完成后自动在文件管理器（macOS 访达 / Windows 资源管理器）中打开产物目录。

---

## 三、常用使用场景示例

### 1. 本地开发与联调
```bash
# 以开发调试模式直接启动应用窗口
./app_build.sh run

# 以正式环境行为本地运行（验证生产模式下的 UI 与功能）
./app_build.sh run --build-type release
```

### 2. 快速生成免安装 App 验证
```bash
# 免去制作 DMG/PKG 镜像的耗时，生成经过混淆的 Release 独立 App
./app_build.sh dist

# 直接打开运行生成的独立 App
open "desktopApp/build/compose/binaries/main-release/app/Antigravity Studio.app"
```

### 3. 打包指定安装包
```bash
# 仅打包 macOS DMG 镜像
./app_build.sh build --formats dmg

# 同时打包 DMG 与 PKG
./app_build.sh build --formats dmg,pkg

# 打包用于测试调试的 Debug 版 DMG
./app_build.sh build --build-type debug --formats dmg
```

### 4. 正式版本发布流水线 (Assemble)
```bash
# 完整发布前流程：clean -> test -> 全格式打包 -> 输出产物清单与 SHA256 校验和
./app_build.sh assemble

# 跳过测试并自动打开产物输出目录
./app_build.sh assemble --skip-test --open
```

---

## 四、macOS 芯片架构适配（Apple Silicon 与 Intel）

macOS 平台目前存在两种 CPU 架构体系，本项目在原生底层与更新分发上均已完成深度适配：

1. **Apple Silicon 芯片 (M1/M2/M3/M4 系列，`arm64` / `aarch64`)**：
   - 原生 ARM64 指令集编译，享受极致的启动速度与超低功耗。
   - 在 M 芯片 Mac 上执行打包时，自动生成 `Antigravity-Studio-x.x.x-macos-arm64.dmg`。
2. **Intel 处理器芯片 (`x86_64` / `x64`)**：
   - 原生 x86_64 编译，适配各类 Intel 架构 Mac。
   - 在 Intel Mac 上执行打包时，自动生成 `Antigravity-Studio-x.x.x-macos-x64.dmg`。
3. **客户端智能匹配下载**：
   - 客户端升级检测引擎 `ReleaseInfo.kt` 会在后台读取当前机器的 `System.getProperty("os.arch")`。
   - 当用户点击“立即下载更新”时，**自动精准下载匹配其 CPU 芯片的原生安装包**，无需用户手动辨别。

---

## 五、产物输出目录结构

Debug 普通任务输出至 `desktopApp/build/compose/binaries/main/`；Release 原生任务输出至 `desktopApp/build/compose/binaries/main-release/`。脚本按构建类型选择汇总、归档副本及打开的目录，发布时不要使用 `main/` 下残留的未混淆包。以下为 Release 目录，Debug 子目录结构相同：

```text
desktopApp/build/compose/binaries/main-release/
├── app/
│   └── Antigravity Studio.app                         # 免安装原生独立 App 目录
├── dmg/
│   ├── Antigravity Studio-1.0.0.dmg                   # 默认镜像
│   └── Antigravity-Studio-1.0.0-macos-arm64.dmg       # 标准发布归档 (Apple Silicon)
├── pkg/
│   ├── Antigravity Studio-1.0.0.pkg                   # 默认安装器
│   └── Antigravity-Studio-1.0.0-macos-arm64.pkg       # 标准发布归档 (Apple Silicon)
├── msi/
│   └── Antigravity Studio-1.0.0.msi                   # Windows MSI 安装包
└── exe/
    └── Antigravity Studio-1.0.0.exe                   # Windows EXE 安装器
```

---

### 原生 Gradle 任务与混淆报告

直接使用 Gradle Release 任务时必须传入 `-PbuildType=release`；混淆任务会拒绝缺省或 debug 构建类型，防止 Debug 日志进入正式包：

```bash
./gradlew :desktopApp:run -PbuildType=debug
./gradlew :desktopApp:runRelease -PbuildType=release
./gradlew :desktopApp:createReleaseDistributable -PbuildType=release
./gradlew :desktopApp:packageReleaseDmg -PbuildType=release
./gradlew :desktopApp:packageReleaseDistributionForCurrentOS -PbuildType=release
# Windows PowerShell
.\gradlew.bat :desktopApp:packageReleaseExe -PbuildType=release
```

- 混淆报告固定输出到 `desktopApp/build/reports/proguard/release/`，其中 `mapping.txt` 用于将混淆后的堆栈通过 ProGuard ReTrace 还原。排查崩溃时必须使用与安装包版本、平台和构建对应的 mapping，不能拿最新一次构建的报告替代。
- Release 分发构建结束后，脚本和 Windows CI 都会校验 mapping 存在且业务类确有重命名；只有成员箭头、第三方类映射或原名保留记录不能通过校验。
- 此外 `./gradlew :desktopApp:verifyReleaseUsage -PbuildType=release` 会在不启动图形界面的前提下加载混淆后的用量聚合字节码，验证 `UsageAggregator` 未因优化产生非法字节码；该检查已接入 CI 与发布流水线。
- CI 按版本、平台与架构将报告单独上传到私有 core 仓库的 Actions 工件，不放入安装包或公开 Release 附件。本地发布也应另行妥善保存对应报告。
- 混淆不是字符串加密，也不能替代凭据保护。macOS 构建成功不代表 Windows 原生接口已验证；Windows 凭据和 JNA 行为仍需在 Windows 上实际回归。

---

## 六、代码中消费构建环境 (`BuildInfo`)

项目基于 Gradle 原生能力自动生成 `com.yuzhiqiang.antigravity.BuildInfo`，在所有 Kotlin 代码中均可安全引用：

```kotlin
package com.yuzhiqiang.antigravity

import com.yuzhiqiang.antigravity.BuildInfo

// 判断当前是否为 Debug 环境
if (BuildInfo.DEBUG) {
    // 开发者专属入口或调试协议逻辑
}

// 获取构建元数据
val version = BuildInfo.VERSION_NAME   // "1.0.0"
val buildType = BuildInfo.BUILD_TYPE   // "debug" 或 "release"
val isRelease = BuildInfo.IS_RELEASE   // true / false
```

---

## 七、发版打包流水线与额度优化方案（本地 + CI 协同）

桌面端原生安装包受操作系统环境限制（macOS DMG 必须在 Mac 环境打包，Windows EXE 必须在 Windows 环境打包）。

> 💡 **Actions 额度优化机制**：
> GitHub Actions 对私有仓库中 macOS runner 的计费倍率高达 **10x**（跑 1 分钟计 10 分钟配额）。
> 为了极大节省 CI 额度，**macOS Apple Silicon (M 系列芯片 arm64) 安装包由开发者在本地 M 芯片机器上打包并上传**；CI 云端仅负责 Windows (x64) 与 macOS Intel (x64) 的构建与最终聚合发布。

### 1. 各平台构建分工对照表

| 目标平台与芯片 | 构建环境与分工 | 输出核心发布安装包 | 额度优化策略 |
| :--- | :--- | :--- | :--- |
| **macOS (Apple Silicon M系列)** | **本地 M 芯片机器** (ARM64 JDK) | `Antigravity-Studio-x.x.x-macos-arm64.dmg` | **本地产出**（免除 Actions 10x 扣费） |
| **macOS (Intel 芯片)** | **CI** `macos-14` (x64 模拟构建) | `Antigravity-Studio-x.x.x-macos-x64.dmg` | CI 云端矩阵构建并上传 |
| **Windows (x64)** | **CI** `windows-latest` (x64 JDK) | `Antigravity-Studio-x.x.x-windows-x64.exe` | CI 云端矩阵构建并上传 |

---

### 2. 标准发版执行步骤（SOP）

#### 步骤 1：本地产出 macOS Apple Silicon (M 系列) 发布包
在本地 M 芯片 Mac 项目根目录下执行打包：
```bash
./app_build.sh build --build-type release --formats dmg
```
- 脚本执行完成后，会自动在 `desktopApp/build/compose/binaries/main-release/dmg/` 下生成：
  - `Antigravity-Studio-<version>-macos-arm64.dmg`
  - `Antigravity-Studio-<version>-macos-arm64.dmg.manifest.json`
  - `Antigravity-Studio-<version>-macos-arm64.dmg.sha256`
  - `Antigravity-Studio-<version>-macos-arm64.dmg.manifest.json.sig`（若环境变量配置了签名私钥）

#### 步骤 2：打 Tag 并推送触发云端 CI 流水线
```bash
git tag v1.8.0
git push origin v1.8.0
```
- CI 阶段 1（`init-release`）：验证版本号一致性，在公开仓库 `yuzhiqiang1993/antigravity-studio` 创建 Draft Release。
- CI 阶段 2（`build-and-upload`）：CI 云端拉起 Windows 与 macOS-Intel 虚拟机并发打包并上传。

#### 步骤 3：将本地 macOS M 系列包上传至 Draft Release
在本地执行一条命令，将本地产出的安装包及其侧车文件上传至 Draft Release：
```bash
gh release upload "v1.8.0" desktopApp/build/compose/binaries/main-release/dmg/Antigravity-Studio-1.8.0-macos-arm64.dmg* --repo yuzhiqiang1993/antigravity-studio --clobber
```

#### 步骤 4：CI 自动校验聚合与正式发布
- CI 阶段 3（`publish-release`）：内置 10 分钟轮询等待机制。一旦检测到本地上传的 arm64 包以及云端生成的 x64、exe 包全部齐备：
  - 自动校验全部平台的二进制大小与 `.manifest.json` 侧车完整性。
  - 若 manifest 缺少 Ed25519 签名侧车（`.manifest.json.sig`），利用 CI 的 `UPDATE_SIGNING_PRIVATE_KEY` 自动补签并上传——客户端更新校验会强制验证该签名。
  - 自动生成客户端热更新所需的 `latest.json` 元数据文件。
  - 将 Draft Release 正式发布为公开 Published 状态！
- （若超时未上传，可在本地上传完毕后，在 GitHub Actions 页面直接点击 **"Re-run failed jobs"** 触发发布）。

