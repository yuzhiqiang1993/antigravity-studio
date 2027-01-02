<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Ứng dụng đồng hành gốc &amp; cổng BYOK cục bộ cho Google Antigravity — hỗ trợ App, IDE, CLI và VS Code.**

Gắn trực tiếp DeepSeek, Claude hoặc Ollama cục bộ vào danh sách mô hình gốc của Antigravity mà không mất ngữ cảnh · Composer HUD trực tiếp, giao diện sáng/tối &amp; linh vật pixel · Dùng ngay với 1 tài khoản, điều phối nhiều tài khoản hoàn toàn tùy chọn · 100% cục bộ, không máy chủ trung gian.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · **Tiếng Việt** · [Русский](README.ru.md)

[![Phiên bản](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Lượt tải](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Giấy phép](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Nền tảng](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Điểm nổi bật](#features) · [Cài đặt](#download) · [Cài bằng AI](#ai-setup) · [Thư viện chủ đề](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Hướng dẫn (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Bắt đầu nhanh](#usage) · [Demo](#demo-video) · [FAQ](#faq) · [Lịch sử cập nhật](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Composer HUD trực tiếp và linh vật pixel tương tác" width="100%"><br/>
      <sub><b>Composer HUD &amp; Linh vật Pixel</b> · phản ứng theo trạng thái suy nghĩ, gọi công cụ, tốc độ cùng hạn mức, cache, TTFT/TPS và ngữ cảnh</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="Đội hình linh vật mini 1:1 cho tác tử phụ" width="100%"><br/>
      <sub><b>Đội hình tác tử phụ 1:1</b> · tự tạo bản sao mini khi chạy subagent; tùy biến giao diện không cần JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34+ nhà cung cấp mô hình tích hợp sẵn (BYOK)" width="100%"><br/>
      <sub><b>34+ mẫu nhà cung cấp ngay trong danh sách gốc (BYOK)</b> · chuyển đổi DeepSeek, Claude, Vertex AI &amp; Ollama giữa cuộc trò chuyện không mất ngữ cảnh</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Kho chủ đề sáng/tối từ cộng đồng" width="100%"><br/>
      <sub><b>Chủ đề sáng/tối &amp; Xưởng phối màu</b> · 21+ chủ đề và <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">phòng trưng bày tương tác</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Trung tâm gốc Antigravity Studio" width="100%">
      </picture><br/>
      <sub><b>Trung tâm gốc cho cả 4 nền tảng</b> · Go + MyGo (không cần WebView2), kết nối App, IDE, CLI &amp; VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Thống kê mức dùng cục bộ và tiết kiệm cache" width="100%"><br/>
      <sub><b>Thống kê sử dụng &amp; chi phí cục bộ</b> · phân tích token, tỷ lệ cache, chi phí ước tính &amp; tỷ trọng từng ứng dụng</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Điểm nổi bật

- **Đưa mô hình ngoài &amp; cục bộ vào thẳng Antigravity gốc (BYOK)** — Kết nối OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu hoặc Ollama / LM Studio / vLLM (34 preset + tùy chỉnh) trực tiếp vào bộ chọn mô hình gốc. Đổi mô hình ngay giữa cuộc trò chuyện mà vẫn giữ nguyên ngữ cảnh và công cụ, đồng thời đẩy subagent hoặc PolicyGuardian sang mô hình rẻ/cục bộ.
- **Composer HUD, kho chủ đề &amp; linh vật pixel** — Thanh trạng thái gọn nhẹ phía trên khung nhập liệu hiển thị tuyến chạy, hạn mức 5 giờ/tuần, TTFT/TPS, cache, phân tích ngữ cảnh, trau chuốt prompt và gợi ý câu tiếp theo (App). Tích hợp kho [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) không JS và công tắc thử nghiệm của App.
- **Nhẹ nhàng cho 1 tài khoản, nhiều tài khoản tùy chọn** — Dùng 1 tài khoản Google? Chỉ cần tắt chế độ nhóm để dùng trọn bộ BYOK, HUD, chủ đề, phiên và thống kê. Khi cần quản lý nhiều tài khoản, có sẵn két mật khẩu &amp; 2FA trực tiếp, trình duyệt cô lập riêng từng tài khoản và 4 chiến lược điều phối tùy chọn.
- **4 ứng dụng thống nhất, đồng bộ E2EE &amp; mặt phẳng điều khiển AI** — Ứng dụng gốc Go + MyGo (không WebView2, 10 ngôn ngữ), tìm kiếm &amp; bàn giao phiên xuyên ứng dụng, đồng bộ mã hóa Argon2id + XChaCha20-Poly1305 và cài đặt 1 chạm `studioctl` + `SKILL.md` / MCP.

<a name="download"></a>

## Cài đặt

### Cách 1: Trình quản lý gói (khuyên dùng)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Cách 2: Để trợ lý AI tự cài đặt

Gửi đoạn ngắn sau cho trợ lý có quyền chạy lệnh (Antigravity, Claude Code, Codex, Cursor). Hướng dẫn chi tiết: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Hãy giúp tôi cài đặt và thiết lập Antigravity Studio trên máy này (https://github.com/yuzhiqiang1993/antigravity-studio).
Đọc docs/en/AI_INSTALL.md trước, ưu tiên Homebrew / WinGet (hoặc kiểm tra SHA-256 từ Release chính thức nếu dự phòng) và giải thích ngắn gọn từng bước.
Hỏi ý kiến tôi trước khi chạy sudo hoặc xác nhận cảnh báo bảo mật, và không bao giờ hỏi mật khẩu, token hay API key trong khung chat.
```

### Cách 3: Tải thủ công

Tải bộ cài tại [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (thay `<version>` bằng số phiên bản):

| Nền tảng | Tệp cài đặt | Ghi chú |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Mở DMG và kéo vào Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Tương tự |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Không cần WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` cho Debian/Ubuntu, `.tar.gz` cho distro khác |

<details>
<summary><b>Lưu ý lần mở đầu tiên (macOS, Windows, Linux &amp; nâng cấp thủ công)</b></summary>

Bản build cá nhân miễn phí chưa ký chứng chỉ thương mại; hãy ưu tiên Homebrew / WinGet hoặc kiểm tra SHA-256 trước khi mở:

- **macOS**: sau khi xác minh SHA-256, chỉ gỡ cờ cách ly cho ứng dụng này: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: kiểm tra bằng `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256`, sau đó chọn **More info → Run anyway** (hoặc chỉ thêm ngoại lệ `%LOCALAPPDATA%\Programs\Antigravity Studio`).
- **Linux**: trên GNOME cần tiện ích AppIndicator. Hãy thoát ứng dụng từ khay hệ thống trước khi cài đè thủ công.

</details>

<a name="usage"></a>

## Bắt đầu nhanh

> Hướng dẫn đầy đủ: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **Chuẩn bị phần bạn cần**: thêm nhà cung cấp mô hình ở **Models**, chọn chủ đề/linh vật ở **Customize**, hoặc để tắt nhóm tài khoản để dùng nguyên tài khoản hiện tại.
2. **Kết nối ứng dụng**: bấm **Connect** tại **Gateway Hub** (với CLI chạy `agy-studio`).
3. **Dùng như bình thường**: chọn mô hình trong ứng dụng gốc và theo dõi trực tiếp qua HUD cũng như nhật ký.

<a name="demo-video"></a>

## Video giới thiệu

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## Thêm ảnh giao diện

<details>
<summary>Xem toàn bộ ảnh chụp (HUD, mô hình, két tài khoản, trình duyệt cô lập, phiên &amp; đồng bộ)</summary>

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

## Câu hỏi thường gặp

<details>
<summary>Tôi chỉ có một tài khoản Google thì có dùng được BYOK, HUD và chủ đề không?</summary>

Có. Điều phối nhiều tài khoản là tùy chọn; khi tắt đi, BYOK, Composer HUD, chủ đề &amp; linh vật, quản lý phiên và thống kê cục bộ vẫn hoạt động đầy đủ.

</details>

<details>
<summary>Dữ liệu của tôi được lưu ở đâu?</summary>

Thông tin đăng nhập, cài đặt, thống kê và nhật ký đều nằm ngay trên máy tính của bạn, không qua máy chủ trung gian.

</details>

## Người đóng góp

Cảm ơn mọi người đã góp phần hoàn thiện Antigravity Studio qua báo lỗi, phân tích và đề xuất. Tác giả chủ đề xem tại [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

<!-- AUTO:CONTRIBUTORS:START -->
<table>
  <tr>
    <td align="center" width="150"><a href="https://github.com/guilingzhouyi-creator"><img src="https://avatars.githubusercontent.com/guilingzhouyi-creator?s=128" width="52" height="52" alt="@guilingzhouyi-creator"/><br/><sub><b>@guilingzhouyi-creator</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aguilingzhouyi-creator">31 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/q969468098"><img src="https://avatars.githubusercontent.com/q969468098?s=128" width="52" height="52" alt="@q969468098"/><br/><sub><b>@q969468098</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aq969468098">17 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zpvel"><img src="https://avatars.githubusercontent.com/zpvel?s=128" width="52" height="52" alt="@zpvel"/><br/><sub><b>@zpvel</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azpvel">5 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/shiyangh76-max"><img src="https://avatars.githubusercontent.com/shiyangh76-max?s=128" width="52" height="52" alt="@shiyangh76-max"/><br/><sub><b>@shiyangh76-max</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Ashiyangh76-max">3 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/asdfgh1445"><img src="https://avatars.githubusercontent.com/asdfgh1445?s=128" width="52" height="52" alt="@asdfgh1445"/><br/><sub><b>@asdfgh1445</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aasdfgh1445">3 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/dev-xdyang"><img src="https://avatars.githubusercontent.com/dev-xdyang?s=128" width="52" height="52" alt="@dev-xdyang"/><br/><sub><b>@dev-xdyang</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Adev-xdyang">2 issue</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/Whyddy-CUIT"><img src="https://avatars.githubusercontent.com/Whyddy-CUIT?s=128" width="52" height="52" alt="@Whyddy-CUIT"/><br/><sub><b>@Whyddy-CUIT</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3AWhyddy-CUIT">2 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/grade1984"><img src="https://avatars.githubusercontent.com/grade1984?s=128" width="52" height="52" alt="@grade1984"/><br/><sub><b>@grade1984</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Agrade1984">3 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/minhthongdoan"><img src="https://avatars.githubusercontent.com/minhthongdoan?s=128" width="52" height="52" alt="@minhthongdoan"/><br/><sub><b>@minhthongdoan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Aminhthongdoan">2 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CN-fyl"><img src="https://avatars.githubusercontent.com/CN-fyl?s=128" width="52" height="52" alt="@CN-fyl"/><br/><sub><b>@CN-fyl</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ACN-fyl">2 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/bili8255"><img src="https://avatars.githubusercontent.com/bili8255?s=128" width="52" height="52" alt="@bili8255"/><br/><sub><b>@bili8255</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Abili8255">4 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/biqiufeng"><img src="https://avatars.githubusercontent.com/biqiufeng?s=128" width="52" height="52" alt="@biqiufeng"/><br/><sub><b>@biqiufeng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/62">1 issue (#62)</a></sub></td>
  </tr>
  <tr>
    <td align="center" width="150"><a href="https://github.com/TatsuyaGit"><img src="https://avatars.githubusercontent.com/TatsuyaGit?s=128" width="52" height="52" alt="@TatsuyaGit"/><br/><sub><b>@TatsuyaGit</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3ATatsuyaGit">3 issue</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/msynannan"><img src="https://avatars.githubusercontent.com/msynannan?s=128" width="52" height="52" alt="@msynannan"/><br/><sub><b>@msynannan</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/48">1 issue (#48)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/DOXX-A"><img src="https://avatars.githubusercontent.com/DOXX-A?s=128" width="52" height="52" alt="@DOXX-A"/><br/><sub><b>@DOXX-A</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/43">1 issue (#43)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/CleoCheng"><img src="https://avatars.githubusercontent.com/CleoCheng?s=128" width="52" height="52" alt="@CleoCheng"/><br/><sub><b>@CleoCheng</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues/35">1 issue (#35)</a></sub></td>
    <td align="center" width="150"><a href="https://github.com/zhaiiker"><img src="https://avatars.githubusercontent.com/zhaiiker?s=128" width="52" height="52" alt="@zhaiiker"/><br/><sub><b>@zhaiiker</b></sub></a><br/><sub><a href="https://github.com/yuzhiqiang1993/antigravity-studio/issues?q=is%3Aissue+author%3Azhaiiker">2 issue</a></sub></td>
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

## Hỗ trợ &amp; Giấy phép

- Nếu hữu ích, hãy tặng một Star. Gửi chủ đề tại [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) và báo lỗi tại [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues).
- **Giấy phép**: [MIT License](../LICENSE). Công cụ bên thứ ba độc lập, không liên kết với Google hay Antigravity.
