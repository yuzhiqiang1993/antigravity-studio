<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Ứng dụng máy tính giúp định tuyến nhiều tài khoản và làm proxy mô hình cho Antigravity. Chạy hoàn toàn trên máy, không qua máy chủ trung gian.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Bahasa Indonesia](README.id.md) · **Tiếng Việt** · [Русский](README.ru.md)

[![Phiên bản](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Lượt tải](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Giấy phép](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Cài đặt bằng AI](#ai-setup) · [Video giới thiệu](#demo-video) · [Tính năng](#features) · [Thư viện chủ đề](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Tải xuống](#download) · [Cách dùng](#usage) · [Hướng dẫn sử dụng (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Ảnh giao diện](#screenshots) · [Câu hỏi thường gặp](#faq) · [Lịch sử cập nhật](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Xem trước trung tâm định tuyến Antigravity Studio" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## Chưa biết cách tải và cài đặt? Sao chép đoạn này gửi cho AI

Dán đoạn lệnh dưới đây vào bất kỳ trợ lý AI nào hỗ trợ terminal hoặc thao tác trên máy (Antigravity, Claude Code, Codex, Cursor...). AI sẽ tự nhận diện hệ điều hành, tải và kiểm tra bản Antigravity Studio mới nhất, cài đặt mô-đun điều khiển AI (`studioctl`, `SKILL.md` / MCP) và hướng dẫn từng bước tiếp theo:

```text
Hãy giúp tôi tải, cài đặt và thiết lập Antigravity Studio từ đầu trên máy này (kho mã nguồn: https://github.com/yuzhiqiang1993/antigravity-studio). Giải thích ngắn gọn, dễ hiểu từng bước để tôi không phải tự tìm bộ cài trên web:

1. Kiểm tra hệ điều hành và kiến trúc CPU của tôi (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64); nếu phiên bản cũ đang chạy, nhắc tôi thoát trước từ biểu tượng khay hệ thống.
2. Cài đặt và mở bản chính thức mới nhất ưu tiên qua trình quản lý gói nếu có (hỏi ý kiến tôi trước khi chạy sudo, tin cậy tap hoặc thay đổi cảnh báo bảo mật; không bỏ qua bước xác minh hay tắt Gatekeeper/Defender toàn cục):
   - macOS: nếu đã có Homebrew (`brew`), ưu tiên chạy `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (hoặc `brew upgrade --cask --no-quarantine antigravity-studio` nếu đã cài qua Homebrew); nếu chưa có Homebrew hoặc lỗi thì chuyển sang bước 3;
   - Windows: nếu có `winget` và tìm thấy `yuzhiqiang1993.AntigravityStudio`, ưu tiên chạy `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet tự xác minh mã băm); nếu chưa có hoặc lỗi thì chuyển sang bước 3;
   - Linux (hoặc dự phòng trên macOS/Windows): làm theo bước 3.
3. Dự phòng cài trực tiếp từ GitHub Releases: đọc https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (hoặc https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) để tìm liên kết tải và mã băm SHA-256 chính thức; tải xuống và đối chiếu SHA-256 trên máy (dừng ngay nếu không khớp):
   - macOS: gắn DMG, chép `Antigravity Studio.app` vào `/Applications`, sau khi đối chiếu SHA-256 và được tôi đồng ý thì chỉ gỡ cách ly cho ứng dụng này bằng `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: chạy tệp `.exe`, nếu SmartScreen hoặc Defender cảnh báo thì hướng dẫn tôi cho phép an toàn sau khi xác minh SHA-256;
   - Linux: cài tệp `.deb` trên Debian/Ubuntu hoặc giải nén `.tar.gz` trên bản phân phối khác.
4. Cài đặt và kết nối tài nguyên mô-đun điều khiển AI của Studio:
   - Hướng dẫn tôi nhấn nút thiết lập nhanh ở màn hình chào mừng của Studio (hoặc mục «Trợ lý AI & Hướng dẫn» ở thanh bên) để cài `studioctl` cùng tệp hướng dẫn `SKILL.md` cho các trợ lý AI đã phát hiện trên máy (Antigravity / ~/.agents / Claude Code / Codex / Cursor); nếu bạn dùng MCP, hãy hướng dẫn tôi sao chép cấu hình MCP JSON từ cùng màn hình đó để kích hoạt;
   - Sau khi xong, chạy `studioctl status --json` (hoặc `<tệp-thực-thi-đã-cài> ctl status --json` nếu `studioctl` chưa có trong PATH) để xác nhận kết nối thành công và chạy `studioctl update changelog --json` để tóm tắt các điểm mới nổi bật của phiên bản hiện tại.
5. Cuối cùng, tóm tắt những mục chưa cấu hình và hỏi tôi muốn làm gì trước (kết nối ứng dụng khách Antigravity, đăng nhập tài khoản Google và bật nhóm điều phối, thêm mô hình BYOK/cục bộ, thiết lập trình duyệt và proxy độc lập theo tài khoản hoặc khám phá chủ đề và linh vật cộng đồng) rồi hướng dẫn tôi hoàn tất. Không bao giờ hỏi mật khẩu, token, API key hay cụm mật khẩu sao lưu trong cuộc trò chuyện. Khi mọi thứ hoạt động trơn tru, bạn có thể gửi kèm liên kết kho chính và kho chủ đề cộng đồng https://github.com/yuzhiqiang1993/antigravity-themes để tôi tiện lưu lại hoặc tặng Star.
```

<a name="demo-video"></a>

## Video giới thiệu

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> Video dài 2 phút 18 giây, thuyết minh tiếng Trung, giới thiệu kết nối bốn ứng dụng khách, tự chuyển tài khoản dự phòng, proxy riêng và liên kết Google, mô hình BYOK DeepSeek / Ollama, Composer HUD, phiên giữa các ứng dụng và thống kê sử dụng trên máy.

<a name="features"></a>

## Tính năng

- **10 ngôn ngữ giao diện**. Hỗ trợ tiếng Trung giản thể, tiếng Trung phồn thể, tiếng Anh, tiếng Nhật, tiếng Hàn, tiếng Tây Ban Nha, tiếng Bồ Đào Nha Brazil, tiếng Indonesia, tiếng Việt và tiếng Nga. Đổi tại **Cài đặt → Chung → Ngôn ngữ** để chuyển đồng thời cửa sổ chính, khay hệ thống và Composer HUD. Cài đặt này không điều khiển ngôn ngữ trả lời của mô hình. Thông báo hiển thị bản dịch do bên phát hành cung cấp và có thể dùng ngôn ngữ dự phòng khi thiếu bản dịch.
- **Kết nối cả bốn ứng dụng khách**. Tự nhận diện Antigravity App, Antigravity IDE, Antigravity CLI và tiện ích VS Code. Bật proxy cục bộ hoặc khôi phục kết nối trực tiếp chỉ bằng một lần nhấp. Ứng dụng máy tính hỗ trợ tham số khởi chạy bổ sung và kiểm tra nhanh nút mạng cùng danh mục mô hình trước khi mở.
- **Nhóm nhiều tài khoản, tự đổi khi bị giới hạn**. Quản lý tập trung tài khoản Google và theo dõi hạn mức 5 giờ lẫn hằng tuần của cả nhóm Gemini và Claude. Có bốn chiến lược gồm **Dự phòng** ưu tiên tài khoản chính, **Theo kỳ đặt lại** ưu tiên hạn mức sắp đặt lại, **Giữ phiên** để tận dụng bộ nhớ đệm câu lệnh, và **Cân bằng** để chia tải theo trọng số. Ngưỡng chuyển tài khoản kiểm tra cả hạn mức 5 giờ và tuần. Mỗi tài khoản có thể dùng proxy HTTP/SOCKS5 riêng. Có sẵn kích hoạt tài khoản hàng loạt và 18 liên kết Google thường dùng.
- **Dùng khóa API riêng cho mô hình bên thứ ba và cục bộ (BYOK)**. Hơn 30 cấu hình sẵn cho OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu, cùng Ollama, LM Studio và vLLM trên máy. Với Vertex AI, có thể thả tệp JSON của tài khoản dịch vụ để dùng tín dụng dự án. Hỗ trợ kiểm tra độ trễ, cấu hình khả năng của mô hình và điều chỉnh ngưỡng nén ngữ cảnh. Ngưỡng này quyết định lúc ứng dụng khách nén câu lệnh, không nâng giới hạn thực của mô hình.
- **Sơ đồ định tuyến trực tiếp và Composer HUD**. Xem ứng dụng nào dùng tài khoản nào, lý do chọn tài khoản và mô hình thực sự trả lời từ nhà cung cấp. Bật chế độ riêng tư ở đầu trang để ẩn thông tin nhạy cảm trước khi chụp ảnh. Trong các ứng dụng được hỗ trợ, thanh gọn phía trên ô nhập còn hiển thị tài khoản đang xử lý, hạn mức còn lại, tốc độ đầu ra, mức dùng ngữ cảnh và nút tối ưu câu lệnh.
- **Thư viện chủ đề và linh vật tương tác**. Tích hợp kho cộng đồng [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes), cài chủ đề sáng/tối bằng một lần nhấp, kiểm tra cập nhật, chỉnh màu và hình nền trực quan rồi xuất `.agtheme`. Khi bật Composer HUD, linh vật đi kèm chủ đề di chuyển phía trên ô nhập và phản ứng theo suy nghĩ, thao tác công cụ, tốc độ đầu ra. Có thể [xem thử trực tuyến](https://yuzhiqiang1993.github.io/antigravity-themes/) hoặc [gửi PR theo hướng dẫn đóng góp](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md).
- **Định tuyến tác nhân phụ để tiết kiệm hạn mức chính**. Các tác vụ nghiên cứu, duyệt web và rà soát có thể dùng mô hình nhẹ hơn. Đặt chính sách dự phòng chung hoặc ghi đè theo vai trò và loại tác nhân chính xác để dùng mặc định chính thức, theo phiên chính hay chỉ định một mô hình khác.
- **Gộp phiên giữa các ứng dụng và đặt tiêu đề bằng AI**. Tìm kiếm lịch sử từ cả bốn ứng dụng trong một danh sách. Lọc theo dự án, nguồn, mức dùng ngữ cảnh hoặc quy tắc dọn dẹp. Mở cây phiên chính và tác nhân phụ để so sánh lượt gọi cùng chi phí. Khi tiêu đề mặc định khó nhận biết, chọn mô hình để tạo vài gợi ý ngắn chỉ bằng một lần nhấp.
- **Thống kê, nhật ký và chẩn đoán mạng trên máy**. Phân tách Token đầu vào thông thường, đọc bộ nhớ đệm, đầu ra và suy luận theo thời gian. Theo dõi tỷ lệ trúng đệm, chi phí ước tính, so sánh tốc độ mô hình và đặt đơn giá riêng cho mô hình tùy chỉnh hoặc qua trung gian. Khi yêu cầu gặp lỗi, xem toàn bộ nội dung yêu cầu, phản hồi và quyết định chọn tài khoản trong nhật ký, hoặc chạy chẩn đoán để xác định vấn đề ở DNS, TLS trực tiếp hay cổng kết nối cục bộ.
- **Sao lưu nhiều máy và đồng bộ mã hóa đầu cuối tùy chọn**. Đồng bộ nhóm tài khoản Google cùng chính sách BYOK qua thư mục cục bộ như iCloud / OneDrive / Syncthing, kho riêng GitHub hoặc Gitee, lưu trữ tương thích S3 như R2 / OSS / COS / MinIO, hay WebDAV. Hỗ trợ tệp sao lưu ngoại tuyến `.agysync` và tự giữ bản sao trên máy để hoàn tác trước khi hợp nhất.
- **Tiết kiệm bộ nhớ khi chạy nền, xác minh bản cập nhật**. Có khay hệ thống trên macOS, Windows và Linux. Chế độ nhẹ giải phóng tài nguyên của cửa sổ chính và ẩn biểu tượng Dock trên macOS. Proxy và tính năng định tuyến vẫn chạy nền. Cập nhật trong ứng dụng bắt buộc kiểm tra chữ ký Ed25519 và mã băm SHA-256, không chuyển sang dùng tệp thiếu chữ ký khi xác minh thất bại.

<a name="download"></a>

## Tải xuống

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

Hoặc tải bộ cài phù hợp từ [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). Thay `<version>` bên dưới bằng phiên bản phát hành thực tế.

| Nền tảng | Bộ cài | Ghi chú |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Mở DMG rồi kéo ứng dụng vào Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Mở DMG rồi kéo ứng dụng vào Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Bộ cài thông thường. Phiên bản native không cần WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Dùng `.deb` trên Debian/Ubuntu, ví dụ `linux-x64.deb`, và `.tar.gz` trên bản phân phối khác |

**Mở lần đầu trên macOS**

Ứng dụng chưa được công chứng bằng chứng chỉ Apple Developer thương mại, nên macOS có thể báo ứng dụng “bị hỏng” hoặc “không thể mở” trong lần chạy đầu. Đối chiếu mã SHA-256 cạnh tệp tải trên GitHub Releases, chuyển ứng dụng vào Applications rồi chạy lệnh sau để gỡ cách ly riêng cho ứng dụng này. Không tắt Gatekeeper trên toàn hệ thống.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Cảnh báo bảo mật trên Windows**

Đây là dự án cá nhân miễn phí, chưa có chứng chỉ ký mã thương mại. Windows có thể hiển thị hai dạng cảnh báo.

- **SmartScreen với thông báo “Windows đã bảo vệ máy tính của bạn”**. Sau khi xác nhận tệp đến từ bản phát hành chính thức và mã băm trùng khớp, chọn **Thông tin thêm → Vẫn chạy**.
- **Windows Defender cách ly tệp**. Trước tiên dùng PowerShell kiểm tra SHA-256. Khi đã khớp, thêm `%LOCALAPPDATA%\Programs\Antigravity Studio` và thư mục riêng chứa bộ cài vào **Bảo mật Windows → Bảo vệ khỏi mối đe dọa và vi-rút → Quản lý cài đặt → Ngoại lệ**. Không cho phép một ThreatID trên toàn hệ thống.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Cài đặt và khay hệ thống trên Linux**

Cả `x64` và `arm64` đều có gói `.deb` và `.tar.gz`. Khay dùng trình đơn gốc của môi trường máy tính. Trên GNOME, cần bật tiện ích AppIndicator / StatusNotifier để thấy biểu tượng.

**Thoát phiên bản cũ trước khi cài đè**

Khi khay hệ thống khả dụng, Studio vẫn chạy nền sau khi bạn đóng cửa sổ chính. Trước khi cập nhật thủ công, hãy thoát qua trình đơn khay hệ thống và sao lưu dữ liệu quan trọng. Nếu Studio không tạo được biểu tượng trong khay hệ thống, ứng dụng sẽ thoát khi bạn đóng cửa sổ chính.

<a name="usage"></a>

## Cách dùng

> Để xem đầy đủ cách định tuyến nhóm tài khoản, kết nối mô hình BYOK, định tuyến tác nhân phụ, chẩn đoán mạng và xử lý lỗi, đọc [hướng dẫn sử dụng trực tuyến (tiếng Anh)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) hoặc [docs/en/README.md](../docs/en/README.md) trong kho mã.

**Bắt đầu qua ba bước**

1. **Thêm tài khoản hoặc mô hình**. Đăng nhập hay nhập tài khoản Google trong **Tài khoản**, bật nhóm tài khoản và chọn chiến lược nếu muốn tự chuyển. Hoặc vào **Mô hình**, chọn cấu hình sẵn, nhập API Key và bật các mô hình cần dùng.
2. **Kết nối ứng dụng khách**. Bật kết nối qua proxy cho từng ứng dụng trong **Trung tâm định tuyến**. Với Antigravity CLI, sao chép lệnh khởi chạy rồi chạy `agy-studio` trong terminal.
3. **Gửi tin nhắn thử**. Chọn mô hình trong ứng dụng khách, gửi một câu ngắn rồi kiểm tra tuyến trong **Trung tâm định tuyến** hoặc **Nhật ký hoạt động**. Nếu cần khởi động lại ứng dụng khách, hãy lưu tệp đang mở trước.

**Cách hoạt động**

```text
Ứng dụng Antigravity (App / IDE / CLI / tiện ích VS Code)
                         │
                         ▼  Yêu cầu đến 127.0.0.1:8321
                         │  Chỉ lắng nghe loopback, có thể đổi cổng
             Cổng cục bộ Antigravity Studio
                         │
            ┌────────────┴────────────┐
            ▼                         ▼
   Gọi mô hình chính thức      Gọi mô hình tùy chỉnh (BYOK)
            │                         │
            ▼                         ▼  Chuyển giao thức và truyền theo luồng trên máy
   Định tuyến nhóm tài khoản    OpenAI / Anthropic / Gemini /
  (Dự phòng/Đặt lại/Giữ phiên/   DeepSeek / Vertex AI / Ollama ...
          Cân bằng)
            │
            ▼  Proxy HTTP / SOCKS5 riêng theo tài khoản, tùy chọn
      API chính thức Google
```

<a name="screenshots"></a>

## Ảnh giao diện

<details>
<summary>Trung tâm định tuyến, Composer HUD và khay hệ thống</summary>

![Composer HUD trong ứng dụng khách](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="Bảng khay hệ thống và chế độ nhẹ" width="388">
</p>

</details>

<details>
<summary>Hạn mức tài khoản, cài đặt nhóm và chuyển tài khoản đăng nhập</summary>

![Hạn mức và định tuyến tài khoản](../img/en/account_quota.png)
![Cài đặt nhóm tài khoản](../img/en/account_pool_relay.png)
![Chuyển tài khoản đăng nhập của ứng dụng khách](../img/en/account_switch.png)

</details>

<details>
<summary>Quản lý mô hình, cấu hình sẵn của nhà cung cấp và định tuyến tác nhân phụ</summary>

![Quản lý mô hình](../img/en/model_management.png)
![Cấu hình sẵn của nhà cung cấp](../img/en/provider_presets.png)
![Định tuyến tác nhân phụ theo vai trò](../img/en/settings_subagent.png)

</details>

<details>
<summary>Phiên giữa các ứng dụng và tạo tiêu đề bằng AI</summary>

![Quản lý phiên giữa các ứng dụng](../img/en/session_management.png)
![Tạo tiêu đề bằng AI](../img/en/session_rename_ai.png)

</details>

<details>
<summary>Thống kê sử dụng, nhật ký hoạt động, chẩn đoán mạng và cài đặt chung</summary>

![Thống kê sử dụng](../img/en/usage_statistics.png)
![Nhật ký hoạt động](../img/en/activity_logs.png)
![Chẩn đoán mạng](../img/en/health_doctor.png)
![Cài đặt chung](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## Câu hỏi thường gặp

<details>
<summary>Nếu cổng 8321 đã được dùng thì sao?</summary>

Studio giữ nguyên cổng để các cấu hình ứng dụng khách hiện có tiếp tục nhất quán. Chọn một cổng trống trong **Cài đặt → Mạng**, rồi làm theo hướng dẫn để cập nhật cấu hình proxy của ứng dụng khách. Ứng dụng vẫn trỏ đến cổng cũ sẽ không kết nối được.

</details>

<details>
<summary>Định tuyến nhóm khác gì với đổi tài khoản đăng nhập của ứng dụng khách?</summary>

- **Định tuyến nhóm tài khoản** chọn tài khoản xử lý từng yêu cầu gửi đi, giữ nguyên tài khoản đang đăng nhập trong ứng dụng khách. Khi bị giới hạn hoặc gặp lỗi, hệ thống thử một tài khoản khác đủ điều kiện. Việc thử lại vẫn có thể gián đoạn hoặc thất bại.
- **Đổi tài khoản đăng nhập** cập nhật trực tiếp thông tin xác thực trên máy. Nếu bạn chọn, Studio sẽ khởi động lại Antigravity App, IDE hoặc toàn bộ cửa sổ VS Code. Cần tự khởi động lại CLI trong terminal. Hãy lưu công việc trước.

</details>

<details>
<summary>Tại sao thiếu mô hình hoặc không gửi được yêu cầu sau khi bật proxy?</summary>

Kiểm tra lần lượt bốn mục sau.

1. Mô hình cần dùng đã được bật trong **Mô hình**.
2. Proxy cục bộ đang chạy và ứng dụng khách đã kết nối đúng cổng hiện tại trong **Trung tâm định tuyến**.
3. Tài khoản có quyền dùng mô hình, còn hạn mức, và kết quả kiểm tra kết nối nhà cung cấp không báo lỗi.
4. Xem lỗi cụ thể trong **Chẩn đoán mạng** và **Nhật ký hoạt động**. Nếu cần, lưu công việc rồi thoát hẳn và mở lại ứng dụng khách.

</details>

<details>
<summary>Dữ liệu lưu ở đâu và những gì được gửi ra ngoài?</summary>

Thông tin xác thực, cài đặt, lịch sử sử dụng và nhật ký đều lưu trên máy, không qua máy chủ trung gian. Lưu lượng ra ngoài gồm yêu cầu mô hình từ ứng dụng khách, gửi trực tiếp đến Google hoặc nhà cung cấp đã cấu hình qua proxy đầu ra bạn chọn, nội dung khi bạn chủ động tạo tiêu đề bằng AI hoặc tối ưu câu lệnh, cùng các yêu cầu nhẹ để kiểm tra cập nhật, tải thông báo, thống kê chủ đề và đếm ẩn danh số bản cài đang hoạt động. Các yêu cầu thống kê này không chứa thông tin xác thực hay nội dung trò chuyện. Trước khi chia sẻ nhật ký hoặc ảnh chụp, hãy ẩn Token, API Key và thông tin riêng tư. Bạn cũng có thể bật chế độ riêng tư ở đầu trang **Trung tâm định tuyến**.

Trong Antigravity App, Composer HUD mặc định bật dự đoán tin nhắn tiếp theo. Sau khi có câu trả lời, trích đoạn của tối đa 3 lượt trao đổi gần nhất trong cuộc trò chuyện hiện tại có thể được tự động gửi đến mô hình đã chọn và tiêu tốn hạn mức. Bạn có thể tắt tính năng này hoặc chọn mô hình cục bộ trong tùy chọn HUD.

</details>

<a name="contributors"></a>

## Người đóng góp

Cảm ơn tất cả những người đã góp phần hoàn thiện Antigravity Studio qua báo lỗi, phân tích ở mức mã nguồn, đề xuất tính năng và hỗ trợ cộng đồng (sắp xếp theo số lượng và chiều sâu đóng góp). Các tác giả giao diện được giới thiệu tại [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Hỗ trợ

Nếu ứng dụng giúp bạn tiết kiệm thời gian, hãy tặng một Star.

- **Chủ đề cộng đồng và đóng góp**. Duyệt [thư viện chủ đề tương tác](https://yuzhiqiang1993.github.io/antigravity-themes/) hoặc gửi PR đến [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) để chia sẻ chủ đề sáng/tối cùng linh vật của bạn. Sau khi hợp nhất, chủ đề tự xuất hiện trong thư viện của Studio và được tính vào bảng xếp hạng tác giả.
- **Báo lỗi và đề xuất**. Mở [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues), kèm phiên bản ứng dụng, hệ điều hành, bước tái hiện và thông báo lỗi đã ẩn dữ liệu nhạy cảm. Không đăng Token, API Key hay cuộc trò chuyện riêng tư.
- **Hỏi đáp & thảo luận**. Đặt câu hỏi về cấu hình hoặc chia sẻ cách dùng tại [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Lịch sử Star trên GitHub" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## Giấy phép và tuyên bố miễn trừ

- **Giấy phép**. [MIT License](../LICENSE).
- **Tuyên bố miễn trừ**. Đây là công cụ độc lập của bên thứ ba, không liên kết chính thức với Google hay Antigravity. Hãy tuân thủ điều khoản của từng nhà cung cấp. Nhóm tài khoản và proxy riêng không vượt qua được quyền truy cập, hạn mức hoặc cơ chế kiểm soát rủi ro của nhà cung cấp. Công cụ không bảo đảm tránh khóa tài khoản, luôn sẵn sàng hay yêu cầu không bị gián đoạn. Hãy cân nhắc rủi ro và sao lưu tài khoản cùng dữ liệu quan trọng.
