<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="84">

# Antigravity Studio

**Pendamping desktop native &amp; gateway BYOK lokal untuk Google Antigravity — mendukung App, IDE, CLI, dan VS Code.**

Sambungkan DeepSeek, Claude, atau Ollama lokal langsung ke pemilih model native Antigravity tanpa kehilangan konteks · Composer HUD langsung, tema terang/gelap &amp; sprite piksel · Siap pakai dengan satu akun, pool multi-akun opsional · 100% lokal, tanpa server perantara.

[简体中文](../README.md) · [English](README.en.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · **Bahasa Indonesia** · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Rilis](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Unduhan](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Lisensi](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-555?style=flat-square)](#download)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Sorotan](#features) · [Pasang](#download) · [Pasang via AI](#ai-setup) · [Tema](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Panduan (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Mulai cepat](#usage) · [Demo](#demo-video) · [FAQ](#faq) · [Perubahan](../CHANGELOG.md)

</div>

<table>
  <tr>
    <td align="center" width="50%">
      <img src="../img/demo-hud-pet.webp" alt="Composer HUD langsung dan sprite piksel interaktif" width="100%"><br/>
      <sub><b>Composer HUD &amp; Sprite Piksel Langsung</b> · bereaksi pada proses berpikir, alat, dan kecepatan output bersama kuota, cache, TTFT/TPS, dan konteks</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/demo-hud-subagent.webp" alt="Skuad mini sprite 1:1 untuk subagen" width="100%"><br/>
      <sub><b>Skuad Subagen 1:1</b> · memunculkan klon mini saat subagen aktif; kustomisasi skin tanpa JavaScript</sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <img src="../img/en/provider_presets.png" alt="34+ preset penyedia model (BYOK)" width="100%"><br/>
      <sub><b>34+ Preset Model di Pemilih Native (BYOK)</b> · ganti antara DeepSeek, Claude, Vertex AI &amp; Ollama di tengah chat tanpa putus konteks</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/customize_themes.png" alt="Galeri tema komunitas terang/gelap" width="100%"><br/>
      <sub><b>Tema Ganda &amp; Workshop Warna</b> · 21+ tema terang/gelap dan <a href="https://yuzhiqiang1993.github.io/antigravity-themes/">galeri web interaktif</a></sub>
    </td>
  </tr>
  <tr>
    <td align="center" width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
        <img src="../img/en/overview.png" alt="Hub desktop native Antigravity Studio" width="100%">
      </picture><br/>
      <sub><b>Hub Native untuk 4 Klien</b> · Go + MyGo (tanpa WebView2), menghubungkan App, IDE, CLI &amp; VS Code</sub>
    </td>
    <td align="center" width="50%">
      <img src="../img/en/usage_statistics.png" alt="Statistik pemakaian lokal dan penghematan cache" width="100%"><br/>
      <sub><b>Analitik Pemakaian &amp; Biaya Lokal</b> · rincian token, rasio cache, estimasi biaya &amp; porsi per klien</sub>
    </td>
  </tr>
</table>

<a name="features"></a>

## Sorotan

- **Model eksternal &amp; lokal langsung di Antigravity native (BYOK)** — Sambungkan OpenAI, Anthropic, Gemini, Vertex AI, DeepSeek, OpenRouter, SiliconFlow, Kimi, Zhipu, atau Ollama / LM Studio / vLLM lokal (34 preset + kustom) ke pemilih model native. Ganti model di tengah percakapan dengan konteks dan alat tetap utuh, serta arahkan subagen atau PolicyGuardian ke model hemat/lokal.
- **Composer HUD, tema komunitas &amp; sprite piksel** — Bilah ringan di atas kolom input untuk memantau rute, kuota 5 jam/mingguan, TTFT/TPS, cache, rincian konteks, poles prompt, dan prediksi pesan berikutnya (App). Dilengkapi galeri [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) tanpa JS dan sakelar eksperimen App.
- **Ringan untuk satu akun, multi-akun opsional** — Punya satu akun Google? Matikan pool dan nikmati BYOK, HUD, tema, sesi, serta analitik seperti biasa. Untuk banyak akun, tersedia brankas lokal (sandi &amp; 2FA langsung), browser terisolasi per akun, dan 4 strategi rotasi opsional.
- **4 klien terpadu, sinkronisasi E2EE &amp; kontrol AI lokal** — Aplikasi native Go + MyGo (tanpa WebView2, 10 bahasa), pencarian sesi lintas klien, sinkronisasi terenkripsi Argon2id + XChaCha20-Poly1305, serta pemasangan satu klik `studioctl` + `SKILL.md` / MCP.

<a name="download"></a>

## Pemasangan

### Opsi 1: Manajer paket (disarankan)

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

**Windows (WinGet)**

```powershell
winget install --id yuzhiqiang1993.AntigravityStudio -e
```

<a name="ai-setup"></a>

### Opsi 2: Minta asisten AI memasangkannya

Kirim prompt singkat ini ke asisten berkemampuan terminal (Antigravity, Claude Code, Codex, Cursor). Panduan lengkap: [docs/en/AI_INSTALL.md](../docs/en/AI_INSTALL.md).

```text
Tolong pasang dan siapkan Antigravity Studio di komputer ini (https://github.com/yuzhiqiang1993/antigravity-studio).
Baca docs/en/AI_INSTALL.md terlebih dahulu, utamakan Homebrew / WinGet (atau verifikasi SHA-256 Release resmi jika fallback), dan jelaskan setiap langkah dengan singkat.
Minta izin dulu sebelum menjalankan sudo atau menyetujui dialog keamanan, dan jangan pernah meminta kata sandi, token, atau API key di chat.
```

### Opsi 3: Unduh manual

Unduh paket sesuai OS dari [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) (ganti `<version>` dengan tag rilis):

| Platform | Paket | Catatan |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Buka DMG lalu seret ke Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Sama |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Tanpa WebView2 |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | `.deb` untuk Debian/Ubuntu, `.tar.gz` untuk lainnya |

<details>
<summary><b>Catatan peluncuran pertama (macOS, Windows, Linux &amp; upgrade manual)</b></summary>

Build pribadi gratis tanpa sertifikat tanda tangan komersial; gunakan Homebrew / WinGet atau verifikasi SHA-256 sebelum membuka:

- **macOS**: setelah verifikasi hash, hapus karantina hanya untuk aplikasi ini: `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`
- **Windows**: cek dengan `Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256`, lalu pilih **More info → Run anyway** (atau kecualikan hanya `%LOCALAPPDATA%\Programs\Antigravity Studio`).
- **Linux**: aktifkan ekstensi AppIndicator di GNOME. Keluar dari menu tray sebelum memasang ulang manual.

</details>

<a name="usage"></a>

## Mulai cepat

> Panduan lengkap: [English User Guide](https://yuzhiqiang1993.github.io/antigravity-studio/en/)

1. **Siapkan seperlunya**: tambah preset model di **Models**, pilih tema/sprite di **Customize**, atau biarkan pool nonaktif untuk tetap memakai akun saat ini.
2. **Hubungkan klien**: klik **Connect** di **Gateway Hub** (untuk CLI jalankan `agy-studio`).
3. **Langsung pakai**: pilih model di klien native Anda dan pantau metrik langsung lewat HUD serta log aktivitas.

<a name="demo-video"></a>

## Video demo

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

<a name="screenshots"></a>

## Tangkapan layar lainnya

<details>
<summary>Lihat semua tangkapan layar (HUD, model, brankas, browser terisolasi, sesi &amp; sinkronisasi)</summary>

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

## Pertanyaan umum

<details>
<summary>Bisakah digunakan hanya dengan satu akun Google?</summary>

Bisa. Pool multi-akun bersifat opsional; bila dimatikan, BYOK, Composer HUD, tema &amp; sprite, sesi, dan analitik lokal tetap berfungsi penuh.

</details>

<details>
<summary>Di mana data saya disimpan?</summary>

Kredensial, pengaturan, statistik, dan log tersimpan di komputer Anda sendiri tanpa server perantara.

</details>

## Kontributor

Terima kasih kepada semua yang membantu menyempurnakan Antigravity Studio lewat laporan bug, diagnosis, dan saran. Pembuat tema ada di [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Dukungan &amp; Lisensi

- Jika membantu, silakan beri Star. Kirim tema di [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) dan laporkan masalah di [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues).
- **Lisensi**: [MIT License](../LICENSE). Alat pihak ketiga independen yang tidak berafiliasi dengan Google maupun Antigravity.
