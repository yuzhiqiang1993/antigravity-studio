<div align="center">

<img src="../img/icon.png" alt="Antigravity Studio" width="88">

# Antigravity Studio

Aplikasi desktop untuk perutean multiakun dan proksi model lokal Antigravity. Berjalan di komputer Anda tanpa server perantara pihak ketiga.

[English](../README.md) · [简体中文](README.zh-CN.md) · [繁體中文](README.zh-TW.md) · [日本語](README.ja.md) · [한국어](README.ko.md)<br>
[Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · **Bahasa Indonesia** · [Tiếng Việt](README.vi.md) · [Русский](README.ru.md)

[![Rilis](https://img.shields.io/github/v/release/yuzhiqiang1993/antigravity-studio?style=flat-square&label=release&color=2ea44f)](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest)
[![Unduhan](https://img.shields.io/github/downloads/yuzhiqiang1993/antigravity-studio/total?style=flat-square&logo=github)](https://github.com/yuzhiqiang1993/antigravity-studio/releases)
[![Lisensi](https://img.shields.io/github/license/yuzhiqiang1993/antigravity-studio?style=flat-square)](../LICENSE)
[![Themes](https://img.shields.io/badge/themes-gallery-7c3aed?style=flat-square)](https://yuzhiqiang1993.github.io/antigravity-themes/)

[Pasang lewat AI](#ai-setup) · [Video demo](#demo-video) · [Fitur](#features) · [Tema](https://yuzhiqiang1993.github.io/antigravity-themes/) · [Unduh](#download) · [Penggunaan](#usage) · [Panduan pengguna (EN)](https://yuzhiqiang1993.github.io/antigravity-studio/en/) · [Tangkapan layar](#screenshots) · [Tanya jawab](#faq) · [Catatan perubahan](../CHANGELOG.md)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../img/en/overview-dark.png">
    <img alt="Pratinjau Pusat perutean Antigravity Studio" src="../img/en/overview.png" width="92%">
  </picture>
</p>

<a name="ai-setup"></a>

## Bingung cara mengunduh & memasang? Salin prompt ini lalu kirim ke AI

Tempel prompt di bawah ini ke asisten AI yang bisa menjalankan terminal atau mengoperasikan komputer (Antigravity, Claude Code, Codex, Cursor, dll.). AI akan mendeteksi sistem Anda, mengunduh dan memverifikasi Antigravity Studio versi terbaru, menyiapkan modul kontrol AI (`studioctl`, `SKILL.md` / MCP), lalu memandu langkah berikutnya:

```text
Tolong bantu saya mengunduh, memasang, dan menyiapkan Antigravity Studio dari nol di komputer ini (repositori: https://github.com/yuzhiqiang1993/antigravity-studio). Jelaskan setiap langkah dengan bahasa sederhana agar saya tidak perlu mencari penginstal sendiri:

1. Deteksi sistem operasi dan arsitektur CPU saya (macOS Apple Silicon/Intel, Windows x64, Linux x64/ARM64); jika versi lama sedang berjalan, ingatkan saya untuk menutupnya dulu lewat ikon baki.
2. Pasang dan jalankan versi resmi terbaru lewat manajer paket jika tersedia (minta izin dulu sebelum menjalankan sudo, memercayai tap, atau mengubah izin keamanan; jangan lewati verifikasi atau mematikan Gatekeeper/Defender secara global):
   - macOS: jika Homebrew (`brew`) tersedia, utamakan `brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio` (atau `brew upgrade --cask --no-quarantine antigravity-studio` jika sudah dipasang via Homebrew); jika tidak tersedia atau gagal, lanjut ke langkah 3;
   - Windows: jika `winget` tersedia dan menemukan `yuzhiqiang1993.AntigravityStudio`, utamakan `winget install --id yuzhiqiang1993.AntigravityStudio -e` (WinGet memverifikasi hash secara otomatis); jika belum terdaftar atau gagal, lanjut ke langkah 3;
   - Linux (atau jalur cadangan macOS/Windows): ikuti langkah 3.
3. Cadangan instalasi langsung dari GitHub Releases: baca https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest/download/latest.json (atau https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest) untuk menemukan tautan penginstal beserta hash SHA-256 resmi, unduh lalu verifikasi SHA-256 lokal (hentikan segera jika tidak cocok):
   - macOS: mount DMG, salin `Antigravity Studio.app` ke `/Applications`, lalu setelah hash cocok dan saya setuju hapus karantina khusus aplikasi ini dengan `sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"`;
   - Windows: jalankan penginstal `.exe`, dan jika muncul peringatan SmartScreen atau Defender, pandu saya mengizinkannya secara aman setelah memeriksa SHA-256;
   - Linux: pasang `.deb` di Debian/Ubuntu atau ekstrak `.tar.gz` untuk distro lain.
4. Pasang dan hubungkan komponen modul kontrol AI Studio:
   - Pandu saya menekan tombol pengaturan sekali klik di panduan awal Studio (atau di bilah sisi «Asisten AI & Panduan») untuk memasang `studioctl` dan panduan `SKILL.md` bagi asisten lokal yang terdeteksi (Antigravity / ~/.agents / Claude Code / Codex / Cursor); jika Anda memakai MCP, jelaskan cara menyalin JSON MCP dari halaman yang sama dan mengaktifkannya;
   - Setelah siap, jalankan `studioctl status --json` (atau `<biner-terpasang> ctl status --json` jika `studioctl` belum ada di PATH) untuk memastikan koneksi berhasil, dan jalankan `studioctl update changelog --json` untuk merangkum pembaruan utama versi ini.
5. Terakhir, ringkas apa yang belum dikonfigurasi dan tanyakan apa yang ingin saya lakukan dulu (menghubungkan klien Antigravity, masuk akun Google dan mengaktifkan pool, menambah model BYOK/lokal, mengatur browser & proksi terisolasi per akun, atau melihat tema & maskot komunitas) lalu bantu sampai selesai. Jangan pernah meminta kata sandi, token, API key, atau frasa cadangan di chat. Jika semua berjalan lancar, sertakan tautan repo utama dan repo tema komunitas https://github.com/yuzhiqiang1993/antigravity-themes agar mudah saya simpan atau beri Star.
```

<a name="demo-video"></a>

## Video demo

https://github.com/user-attachments/assets/5e920d81-5af9-45fa-8647-63ad0ef3fb37

> Panduan 2 menit 18 detik dengan narasi Mandarin. Menampilkan integrasi empat klien, pergantian akun otomatis, proksi per akun dan tautan Google, BYOK DeepSeek / Ollama, Composer HUD, sesi lintas klien, serta penggunaan lokal.

<a name="features"></a>

## Fitur

- **Antarmuka dalam 10 bahasa** — Mendukung Mandarin sederhana, Mandarin tradisional, Inggris, Jepang, Korea, Spanyol, Portugis Brasil, Indonesia, Vietnam, dan Rusia. Ganti melalui **Pengaturan → Umum → Bahasa**. Jendela utama, baki sistem, dan Composer HUD mengikuti pilihan yang sama. Pengaturan ini tidak menentukan bahasa jawaban model. Terjemahan pengumuman mengikuti versi bahasa yang disediakan penerbit, dengan bahasa cadangan bila terjemahan tidak tersedia.
- **Terhubung ke empat klien** — Mendeteksi Antigravity App, Antigravity IDE, Antigravity CLI, dan ekstensi VS Code secara otomatis. Aktifkan proksi lokal atau pulihkan koneksi langsung dengan sekali klik. Klien desktop mendukung argumen peluncuran tambahan dan pemeriksaan node serta katalog model sebelum dijalankan.
- **Grup multiakun untuk menghadapi batas permintaan** — Kelola akun Google dalam satu panel dan pantau kuota 5 jam serta mingguan untuk grup Gemini dan Claude. Tersedia empat strategi, yaitu **Cadangan** yang mendahulukan akun utama, **Urut reset** yang mendahulukan kuota dengan waktu reset terdekat, **Sesi tetap** untuk mempertahankan cache prompt, dan **Merata** untuk membagi beban sesuai bobot. Ambang pergantian memeriksa kuota 5 jam dan mingguan. Tiap akun dapat memakai proksi HTTP/SOCKS5 sendiri. Tersedia pula aktivasi akun massal dan 18 tautan Google yang sering digunakan.
- **Gunakan API Key sendiri untuk BYOK** — Lebih dari 30 prasetel mencakup OpenAI, Anthropic, Gemini, Vertex AI dengan JSON akun layanan untuk memakai kredit proyek, DeepSeek, OpenRouter, SiliconFlow, DashScope, Volcengine Ark, Kimi, Zhipu, serta Ollama, LM Studio, dan vLLM lokal. Uji latensi, sesuaikan kemampuan model, dan atur ambang persiapan pemadatan konteks. Ambang ini mengatur kapan klien menyiapkan pemadatan prompt tanpa menaikkan batas fisik model.
- **Topologi langsung dan Composer HUD** — Lihat klien yang mengirim permintaan, akun yang dipilih, alasan pemilihan, dan model yang benar-benar menjawab. Mode privasi di bagian atas menyembunyikan informasi sensitif sebelum Anda mengambil tangkapan layar. Pada klien yang didukung, bilah ringkas di atas kolom pesan menampilkan akun aktif, sisa kuota, kecepatan keluaran, penggunaan konteks, dan tombol penyempurnaan prompt.
- **Galeri tema klien dan maskot interaktif** — Jelajahi repositori komunitas [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes) dari aplikasi. Pasang tema terang/gelap sekali klik, terima pemberitahuan pembaruan, sesuaikan warna serta latar secara langsung, dan ekspor `.agtheme`. Dengan Composer HUD aktif, maskot bawaan tema bergerak di atas kolom pesan dan bereaksi terhadap penalaran, panggilan alat, serta kecepatan keluaran. Coba di [galeri interaktif](https://yuzhiqiang1993.github.io/antigravity-themes/) atau [kirim tema melalui PR](https://github.com/yuzhiqiang1993/antigravity-themes/blob/main/CONTRIBUTING.en.md).
- **Perutean subagen untuk menghemat kuota utama** — Tugas riset, penjelajahan web, dan tinjauan tidak selalu memerlukan model termahal. Tentukan kebijakan cadangan global atau aturan berdasarkan peran dan tipe agen yang persis cocok. Gunakan bawaan resmi, ikuti model sesi utama, atau tetapkan model lain.
- **Sesi lintas klien dan judul dari AI** — Satukan riwayat empat klien dalam daftar yang dapat dicari. Filter menurut proyek, sumber, penggunaan konteks, atau aturan pembersihan. Buka pohon sesi utama dan subagen untuk membandingkan biaya. Jika judul bawaan kurang jelas, minta model pilihan Anda membuat beberapa judul singkat dengan sekali klik.
- **Statistik lokal, log, dan diagnosis jaringan** — Periksa rincian Token masukan, pembacaan cache, keluaran, dan penalaran, berikut rasio hit cache, perkiraan biaya, serta perbandingan kecepatan model. Aturan harga dapat disesuaikan untuk model kustom atau perantara. Jika permintaan bermasalah, buka **Log panggilan** untuk melihat payload lengkap dan alasan pemilihan akun. Jalankan **Diagnosis jaringan** untuk menemukan masalah pada DNS, TLS langsung, atau gateway lokal.
- **Cadangan lintas perangkat dan sinkronisasi dengan E2EE opsional** — Sinkronkan grup akun Google dan kebijakan perutean BYOK melalui folder lokal seperti iCloud / OneDrive / Syncthing, repositori privat GitHub atau Gitee, penyimpanan kompatibel S3 seperti R2 / OSS / COS / MinIO, atau WebDAV. Cadangan offline satu file `.agysync` juga tersedia. Salinan lokal untuk pemulihan dibuat otomatis sebelum penggabungan.
- **Hemat memori di latar belakang dan pembaruan bertanda tangan** — Tersedia baki sistem di macOS, Windows, dan Linux. Mode ringan melepaskan sumber daya jendela utama dan menyembunyikan ikon Dock di macOS. Proksi dan perutean tetap berjalan. Pembaruan dalam aplikasi wajib lolos verifikasi tanda tangan Ed25519 dan ringkasan SHA-256. Biner tanpa tanda tangan tidak digunakan sebagai pengganti.

<a name="download"></a>

## Unduh

**macOS (Homebrew)**

```bash
brew install --cask --no-quarantine yuzhiqiang1993/tap/antigravity-studio
```

Atau ambil penginstal yang sesuai dengan sistem Anda dari [GitHub Releases](https://github.com/yuzhiqiang1993/antigravity-studio/releases/latest). Ganti `<version>` dengan versi rilis sebenarnya.

| Platform | Penginstal | Catatan |
| :--- | :--- | :--- |
| macOS 13+ (Apple Silicon) | `Antigravity-Studio-<version>-macos-arm64.dmg` | Buka DMG lalu seret aplikasi ke Applications |
| macOS 13+ (Intel) | `Antigravity-Studio-<version>-macos-x64.dmg` | Buka DMG lalu seret aplikasi ke Applications |
| Windows (x64) | `Antigravity-Studio-<version>-windows-x64.exe` | Penginstal standar. Versi native tidak memerlukan WebView2. |
| Linux (x64 / ARM64) · GTK 4.14+ | `Antigravity-Studio-<version>-linux-<arch>.deb` / `.tar.gz` | Gunakan `.deb` untuk Debian/Ubuntu, misalnya `linux-x64.deb`, atau `.tar.gz` untuk distribusi lain |

**Pertama kali membuka di macOS**

Aplikasi ini belum dinotarisasi dengan sertifikat Apple Developer komersial. Saat pertama dibuka, macOS dapat menampilkan pesan bahwa aplikasi rusak atau tidak dapat dibuka. Cocokkan ringkasan SHA-256 dengan yang tercantum di samping berkas pada GitHub Releases, pindahkan aplikasi ke Applications, lalu hapus karantina hanya untuk aplikasi ini. Biarkan Gatekeeper tetap aktif secara global.

```bash
sudo xattr -rd com.apple.quarantine "/Applications/Antigravity Studio.app"
```

**Peringatan keamanan Windows**

Proyek pribadi gratis ini tidak memakai sertifikat penandatanganan kode berbayar. Windows dapat menampilkan dua jenis peringatan berikut.

- **SmartScreen dengan pesan “Windows protected your PC”** — Setelah checksum sesuai dengan rilis resmi, pilih **More info → Run anyway**.
- **Karantina Windows Defender** — Periksa SHA-256 di PowerShell terlebih dahulu. Jika cocok, tambahkan `%LOCALAPPDATA%\Programs\Antigravity Studio` dan folder khusus tempat penginstal disimpan ke **Windows Security → Virus & threat protection → Manage settings → Exclusions**. Jangan mengizinkan ThreatID secara global.

```powershell
Get-FileHash .\Antigravity-Studio-<version>-windows-x64.exe -Algorithm SHA256
```

**Instalasi dan baki sistem Linux**

Arsitektur `x64` dan `arm64` tersedia dalam format `.deb` dan `.tar.gz`. Baki sistem memakai menu desktop bawaan. Pada GNOME, aktifkan ekstensi AppIndicator / StatusNotifier agar ikonnya muncul.

**Keluar sebelum menimpa versi lama**

Jika baki sistem tersedia, Studio tetap berjalan di latar belakang saat jendela utama ditutup. Sebelum memperbarui secara manual, keluar melalui menu baki dan cadangkan data penting. Jika Studio gagal membuat ikon baki, menutup jendela utama juga akan menutup aplikasi.

<a name="usage"></a>

## Penggunaan

> Panduan lengkap perutean grup akun, penyiapan BYOK, perutean subagen, diagnosis jaringan, dan pemecahan masalah tersedia di [panduan pengguna daring berbahasa Inggris](https://yuzhiqiang1993.github.io/antigravity-studio/en/). Anda juga dapat membaca [docs/en/README.md](../docs/en/README.md) langsung di repositori.

**Mulai dalam tiga langkah**

1. **Tambahkan akun atau model.** Masuk atau impor akun Google di **Akun**, lalu aktifkan grup akun dan pilih strategi bila ingin berganti akun otomatis. Untuk BYOK, pilih prasetel di **Model**, masukkan API Key, dan aktifkan model yang diperlukan.
2. **Hubungkan klien.** Aktifkan proksi untuk klien yang diinginkan di **Pusat perutean**. Untuk Antigravity CLI, salin perintah peluncuran lalu jalankan `agy-studio` di terminal.
3. **Kirim pesan percobaan.** Pilih model di klien dan periksa rutenya di **Pusat perutean** atau **Log panggilan**. Jika diminta memulai ulang klien, simpan berkas yang terbuka terlebih dahulu.

**Cara kerja**

```text
Klien Antigravity (App / IDE / CLI / ekstensi VS Code)
                          │
                          ▼  Permintaan lokal ke 127.0.0.1:8321
                          │  Hanya loopback, port dapat diubah
             Gateway lokal Antigravity Studio
                          │
           ┌──────────────┴──────────────┐
           ▼                             ▼
  Permintaan model resmi       Permintaan model kustom (BYOK)
           │                             │
           ▼                             ▼  Konversi protokol dan streaming lokal
  Perutean grup akun           OpenAI / Anthropic / Gemini /
  Cadangan / Urut reset /       DeepSeek / Vertex AI / Ollama ...
  Sesi tetap / Merata
           │
           ▼  Proksi HTTP / SOCKS5 per akun bersifat opsional
      API resmi Google
```

<a name="screenshots"></a>

## Tangkapan layar

<details>
<summary>Pusat perutean, Composer HUD, dan panel baki sistem</summary>

![Composer HUD pada klien](../img/en/composer_hud.png)

<p align="center">
  <img src="../img/en/tray_popover.png" alt="Panel baki sistem dan mode ringan" width="388">
</p>

</details>

<details>
<summary>Kuota akun, pengaturan grup, dan pergantian akun klien</summary>

![Kuota akun dan perutean](../img/en/account_quota.png)
![Pengaturan perutean grup akun](../img/en/account_pool_relay.png)
![Pergantian akun login klien](../img/en/account_switch.png)

</details>

<details>
<summary>Pengelolaan model, prasetel penyedia, dan perutean subagen</summary>

![Pengelolaan model](../img/en/model_management.png)
![Prasetel penyedia](../img/en/provider_presets.png)
![Perutean subagen berdasarkan peran](../img/en/settings_subagent.png)

</details>

<details>
<summary>Sesi lintas klien dan judul dari AI</summary>

![Pengelolaan sesi lintas klien](../img/en/session_management.png)
![Pembuatan judul dengan AI](../img/en/session_rename_ai.png)

</details>

<details>
<summary>Statistik penggunaan, log panggilan, diagnosis jaringan, dan pengaturan</summary>

![Statistik penggunaan](../img/en/usage_statistics.png)
![Log panggilan](../img/en/activity_logs.png)
![Diagnosis jaringan](../img/en/health_doctor.png)
![Pengaturan umum](../img/en/settings_general.png)

</details>

<a name="faq"></a>

## Tanya jawab

<details>
<summary>Bagaimana jika port 8321 sudah digunakan?</summary>

Studio mempertahankan port yang dipilih agar konfigurasi klien tetap sesuai. Pilih port kosong di **Pengaturan → Jaringan**, lalu ikuti petunjuk untuk menyinkronkan konfigurasi proksi klien. Klien yang masih mengarah ke port lama tidak dapat terhubung.

</details>

<details>
<summary>Apa perbedaan perutean grup dan mengganti akun login klien?</summary>

- **Perutean grup akun** memilih akun yang menangani tiap permintaan tanpa mengubah akun login klien. Saat terkena batas permintaan atau kesalahan, Studio mencoba akun lain yang memenuhi syarat. Percobaan ulang tetap dapat gagal atau terputus.
- **Mengganti akun login klien** memperbarui kredensial lokal klien dan, jika dipilih, memulai ulang Antigravity App, IDE, atau seluruh jendela VS Code. CLI perlu dimulai ulang secara manual. Simpan pekerjaan sebelum berganti akun.

</details>

<details>
<summary>Mengapa model hilang atau permintaan gagal setelah proksi diaktifkan?</summary>

Periksa empat hal berikut secara berurutan.

1. Pastikan model tujuan diaktifkan di **Model**.
2. Pastikan proksi lokal berjalan dan klien terhubung ke port aktif di **Pusat perutean**.
3. Periksa izin model yang benar-benar dimiliki akun, sisa kuota, dan hasil uji koneksi penyedia.
4. Lihat kesalahan spesifik di **Diagnosis jaringan** dan **Log panggilan**. Bila perlu, simpan pekerjaan dan mulai ulang klien sepenuhnya.

</details>

<details>
<summary>Di mana data disimpan dan apa yang dikirim keluar?</summary>

Kredensial, pengaturan, riwayat penggunaan, dan log disimpan di komputer Anda tanpa server perantara. Lalu lintas keluar meliputi permintaan model dari klien yang dikirim langsung ke Google atau penyedia pilihan melalui proksi keluar yang Anda atur, teks untuk judul AI atau penyempurnaan prompt yang Anda jalankan sendiri, serta permintaan ringan untuk pemeriksaan pembaruan, pengumuman, statistik tema, dan jumlah pemasangan aktif anonim. Permintaan ringan tersebut tidak menyertakan kredensial atau isi percakapan. Sebelum membagikan log atau tangkapan layar, hapus Token, API Key, dan data pribadi. Anda juga dapat mengaktifkan mode privasi dari bagian atas **Pusat perutean**.

Di Antigravity App, prediksi pesan berikutnya aktif secara default di Composer HUD. Setelah jawaban selesai, cuplikan dari maksimal tiga pertukaran pesan terakhir dalam percakapan ini dapat dikirim otomatis ke model yang dipilih dan mengurangi kuota. Anda dapat menonaktifkannya atau memilih model lokal di preferensi HUD.

</details>

<a name="contributors"></a>

## Kontributor

Terima kasih kepada semua pihak yang membantu menyempurnakan Antigravity Studio lewat laporan bug, analisis di tingkat kode, usulan fitur, dan dukungan komunitas (diurutkan berdasarkan jumlah dan kedalaman kontribusi). Kreator tema ditampilkan di [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes#creators).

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

## Dukungan

Jika membantu menghemat waktu, dukung proyek ini dengan Star.

- **Tema komunitas** — Jelajahi [galeri tema interaktif](https://yuzhiqiang1993.github.io/antigravity-themes/) atau kirim tema terang/gelap beserta maskot interaktif melalui PR di [antigravity-themes](https://github.com/yuzhiqiang1993/antigravity-themes). Tema yang sudah digabungkan otomatis tersedia di tab Galeri tema dan masuk peringkat kreator Studio.
- **Bug dan ide** — Buka [GitHub Issues](https://github.com/yuzhiqiang1993/antigravity-studio/issues) dengan versi aplikasi, versi sistem operasi, langkah reproduksi, dan pesan kesalahan yang sudah disamarkan. Jangan sertakan Token, API Key, atau percakapan pribadi.
- **Tanya jawab & diskusi** — Ajukan pertanyaan konfigurasi atau bagikan alur kerja di [GitHub Discussions](https://github.com/yuzhiqiang1993/antigravity-studio/discussions).

<a href="https://star-history.com/#yuzhiqiang1993/antigravity-studio&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date&theme=dark">
    <img alt="Riwayat Star" src="https://api.star-history.com/svg?repos=yuzhiqiang1993/antigravity-studio&type=Date" width="640">
  </picture>
</a>

<a name="license--disclaimer"></a>

## Lisensi dan penafian

- **Lisensi** — [MIT License](../LICENSE).
- **Penafian** — Alat pihak ketiga independen yang tidak berafiliasi dengan Google atau Antigravity. Patuhi ketentuan layanan tiap penyedia. Grup akun dan proksi per akun tetap tunduk pada aturan akses, kuota, serta kontrol risiko penyedia. Tidak ada jaminan terhindar dari pemblokiran, selalu tersedia, atau bebas gangguan permintaan. Nilai risikonya dan cadangkan akun serta data penting.
