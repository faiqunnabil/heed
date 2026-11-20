# Heed — Product Requirements Document (PRD)

| | |
|---|---|
| **Produk** | Heed — asisten akademik personal untuk mahasiswa, berjalan di Discord, self-hosted |
| **Versi dokumen** | 0.1 (draft untuk dasar implementasi) |
| **Tanggal** | 20 November 2026 |
| **Pemilik produk** | Pemrakarsa proyek (mahasiswa Universitas Brawijaya) |
| **Status nama** | Diputuskan: **Heed** (sebelumnya `ubot`, ditinggalkan karena bentrok dengan UBot Studio) |
| **Status lisensi** | Belum diputuskan (lihat [D-1](#17-keputusan-terbuka)); rekomendasi awal MIT |
| **Baseline kode** | Milestone M1 dan M2 sudah ada (modul Go bernama `ubot`, harus diganti nama; lihat [MIG-1](#7-requirement-fungsional)) |
| **Bahasa antarmuka** | Indonesia (siap diinternasionalisasi) |

> **Cara membaca dokumen ini.** Bagian 1–5 menjelaskan *mengapa* dan *untuk siapa*. Bagian 6–9
> menjelaskan *apa* yang harus dibangun, dengan ID requirement (`FR-…`, `NFR-…`) yang bisa dirujuk
> dari issue, PR, dan test. Bagian 10–14 menjelaskan *bagaimana* secara garis besar. Bagian 15–18
> berisi roadmap, risiko, dan keputusan yang masih terbuka. Kata **WAJIB**, **SEHARUSNYA**, dan
> **BOLEH** dipakai dalam arti RFC 2119.

---

## Daftar Isi

1. [Ringkasan eksekutif](#1-ringkasan-eksekutif)
2. [Latar belakang dan masalah](#2-latar-belakang-dan-masalah)
3. [Tujuan, non-tujuan, dan metrik keberhasilan](#3-tujuan-non-tujuan-dan-metrik-keberhasilan)
4. [Pengguna dan skenario](#4-pengguna-dan-skenario)
5. [Prinsip produk](#5-prinsip-produk)
6. [Ruang lingkup dan status baseline](#6-ruang-lingkup-dan-status-baseline)
7. [Requirement fungsional](#7-requirement-fungsional)
8. [Spesifikasi perilaku kunci](#8-spesifikasi-perilaku-kunci)
9. [Requirement non-fungsional](#9-requirement-non-fungsional)
10. [Arsitektur](#10-arsitektur)
11. [Model data](#11-model-data)
12. [Konfigurasi, rahasia, dan deployment](#12-konfigurasi-rahasia-dan-deployment)
13. [Keamanan dan privasi](#13-keamanan-dan-privasi)
14. [Strategi pengujian dan kualitas](#14-strategi-pengujian-dan-kualitas)
15. [Roadmap dan kriteria selesai](#15-roadmap-dan-kriteria-selesai)
16. [Risiko dan mitigasi](#16-risiko-dan-mitigasi)
17. [Keputusan terbuka](#17-keputusan-terbuka)
18. [Aspek hukum dan etika](#18-aspek-hukum-dan-etika)
19. [Lampiran](#19-lampiran)

---

## 1. Ringkasan eksekutif

Heed adalah bot Discord *self-hosted* yang menjadi asisten akademik pribadi bagi satu mahasiswa.
Ia mengambil tugas dan tenggat dari Brone (e-learning UB berbasis Moodle), mengingatkan pada waktu
yang tepat, membantu presensi di SIAM tanpa membuka situs kampus, dan mengelola Google Calendar
(termasuk undangan dan RSVP). Ke depan ia dapat terhubung ke Gmail dan menjawab pertanyaan lewat
perintah `/ask`.

Tiga keputusan desain membentuk seluruh produk:

1. **Satu instance per orang.** Setiap pengguna menjalankan Heed sendiri dengan bot Discord, channel,
   database, dan kunci enkripsi sendiri. Tidak ada multi-tenant, tidak ada layanan terpusat, tidak
   ada pengecekan "siapa pengguna ini" yang rumit. Pemilik repo menjalankan dua instance (untuk
   dirinya dan pasangannya); mahasiswa UB lain bebas menjalankan miliknya.
2. **Inti kode Go, arsitektur heksagonal.** Logika bisnis murni dan teruji; Discord, SQLite, Brone,
   dan Google hanya adapter. Low-code (n8n) boleh mendampingi lewat API/webhook, bukan fondasi.
3. **Aman secara default dan jujur soal batas.** Heed tidak meminta password UB jika ada jalur
   lain, mengenkripsi semua rahasia, dan tidak pernah melakukan presensi secara otonom atau palsu.

---

## 2. Latar belakang dan masalah

### 2.1 Masalah

Mahasiswa UB harus memantau banyak sistem terpisah:

- **Brone** (Moodle) menyimpan tugas, kuis, dan forum. Tenggat tersebar per mata kuliah dan tidak
  selalu memunculkan notifikasi yang andal.
- **SIAM** menyimpan jadwal, KRS, nilai, dan (tergantung mekanisme kampus) hal terkait presensi.
- **Google Calendar dan Gmail** menyimpan agenda pribadi, undangan rapat/organisasi, dan surel kampus.

Akibatnya: tugas terlupa, presensi terlambat, dan jadwal pribadi tidak terhubung dengan beban akademik.
Mahasiswa sudah hidup di aplikasi chat; satu tempat yang *mendorong* informasi ke mereka (bukan
mereka yang harus *mengecek*) lebih efektif.

### 2.2 Mengapa solusi yang ada belum cukup

- Bot pengingat Discord generik (banyak tersedia) tidak membaca Brone dan tidak tahu konteks akademik.
- Proyek notifikasi Moodle yang ada umumnya untuk platform lain, memakai password/token tanpa
  desain rahasia yang baik, dan tidak mengenal konvensi UB (zona WIB, SIAM, Brone).
- Layanan hosted terpusat meminta mahasiswa menyerahkan kredensial kampus ke pihak ketiga. Itu
  risiko yang tidak perlu; self-host menghilangkannya.

### 2.3 Peluang

UB memakai Moodle, dan Moodle menyediakan ekspor kalender iCal berbasis token yang cukup untuk
tugas dan tenggat tanpa pernah menyentuh password. Itu memungkinkan nilai inti produk (pengingat
tenggat) diberikan dengan risiko keamanan sangat rendah.

---

## 3. Tujuan, non-tujuan, dan metrik keberhasilan

### 3.1 Tujuan

| ID | Tujuan |
|---|---|
| G1 | Tidak ada tugas Brone yang terlewat karena lupa: setiap tugas aktif mendapat pengingat tepat waktu. |
| G2 | Mahasiswa tidak perlu membuka Brone/SIAM/Calendar untuk tugas harian; cukup Discord. |
| G3 | Pasang dalam hitungan menit oleh mahasiswa non-ahli dengan Docker, tanpa mengedit kode. |
| G4 | Aman: kredensial dan token tidak bocor lewat log, error, atau Discord; semuanya terenkripsi saat disimpan. |
| G5 | Dapat dikembangkan: menambah sumber data atau fitur tidak mengubah inti; `/ask`/agen dapat tumbuh di repo yang sama. |
| G6 | Dapat diadopsi mahasiswa UB lain tanpa pemilik repo ikut mengelola data mereka. |

### 3.2 Non-tujuan (eksplisit)

- **Bukan layanan multi-pengguna/SaaS.** Tidak ada akun, login web, atau database bersama.
- **Bukan alat untuk mengakali sistem kampus.** Tidak ada presensi otonom, pemalsuan lokasi,
  penyelesaian captcha otomatis, atau mengerjakan/mengumpulkan tugas atas nama pengguna.
- **Bukan pengganti Brone/SIAM.** Heed membaca dan mengingatkan; tindakan bermakna akademik tetap
  keputusan pengguna.
- **Bukan klien chat umum.** Fokus akademik dan produktivitas; kemampuan percakapan umum hanya lewat `/ask` (M9).
- **Bukan aplikasi mobile/web sendiri.** Antarmuka hanya Discord (dan API opsional).
- **Tidak mengelola akun UB** (reset password, dsb.).

### 3.3 Metrik keberhasilan

| Metrik | Target | Cara ukur |
|---|---|---|
| Tugas aktif yang tidak pernah menerima pengingat sebelum tenggat | **0** untuk tugas yang sudah tersinkron sebelum offset terakhir | Test otomatis + log `reminder_sent` |
| Pengingat ganda untuk (tugas, offset) yang sama | **0** | Constraint DB + test |
| Latensi tugas baru muncul di Heed | ≤ 1 interval sinkron (default 20 menit) | Test + log `sync_runs` |
| Waktu dari `git clone` ke pengingat pertama (pengguna baru, mengikuti docs) | ≤ 30 menit | Uji dengan 3 mahasiswa non-pengembang |
| Respons slash command (ack) | < 3 detik, p95 < 1 detik untuk perintah lokal | Log durasi interaksi |
| Memori idle | < 100 MiB; ukuran image < 50 MiB | CI check |
| Kegagalan sinkron yang dilaporkan ke pemilik | 100% setelah N kegagalan berurutan (default 3) | Test |
| Kebocoran rahasia di log/error pada test | **0** | Test "no secret in output" |

---

## 4. Pengguna dan skenario

### 4.1 Persona

**P1 — Rani, mahasiswa semester 5 (pengguna akhir, non-teknis menengah).**
Punya banyak mata kuliah, sering lupa tenggat kecil (kuis, forum). Bisa menjalankan `docker compose up`
jika ada panduan langkah demi langkah. Ingin notifikasi di Discord yang tidak berisik di malam hari.

**P2 — Dimas, pemilik repo (pengembang).**
Menjalankan dua instance (untuk dirinya dan pasangannya) di satu server. Ingin arsitektur
profesional, mudah diuji, dan dapat diperluas ke Calendar, Gmail, dan agen.

**P3 — Sinta, pengelola kelompok belajar.**
Memakai Google Calendar untuk jadwal kelompok, mengundang teman, dan butuh melihat RSVP.
Tidak memakai fitur lain.

### 4.2 User story utama

| ID | Sebagai … | Saya ingin … | Agar … | Rilis |
|---|---|---|---|---|
| US-01 | Mahasiswa | menerima pengingat tugas Brone 3 hari, 1 hari, dan 3 jam sebelum tenggat | tidak terlambat mengumpulkan | M2 ✅ |
| US-02 | Mahasiswa | menandai tugas selesai, menunda pengingat, atau mengabaikan lewat tombol | pengingat tidak mengganggu setelah ditangani | M2 ✅ |
| US-03 | Mahasiswa | melihat daftar tugas mendatang dengan `/tugas` | tahu beban minggu ini | M2 ✅ |
| US-04 | Mahasiswa | tidak diganggu pukul 23:00–06:00 kecuali tenggat sangat dekat | tidur nyenyak tapi tetap aman | M2 ✅ |
| US-05 | Mahasiswa | menerima ringkasan pagi berisi tugas dan jadwal hari ini | merencanakan hari | M3 |
| US-06 | Mahasiswa | mengubah offset dan jam tenang lewat perintah | tidak perlu mengedit file konfigurasi | M3 |
| US-07 | Mahasiswa | menambah/mengubah/menghapus event Google Calendar dari Discord | tidak berpindah aplikasi | M4–M5 |
| US-08 | Mahasiswa | memilih kalender tujuan (pribadi, bersama) memakai alias | event masuk ke tempat yang benar | M5 |
| US-09 | Mahasiswa | mengundang orang ke event dan melihat RSVP | berkoordinasi tanpa membuka Calendar | M6 |
| US-10 | Mahasiswa | diberi tahu saat presensi dibuka dan mengonfirmasi dengan satu tombol | tidak membuka situs kampus | M7 (bersyarat) |
| US-11 | Mahasiswa | mencatat tugas pribadi di luar Brone dengan pengingat yang sama | satu tempat untuk semua tenggat | Pasca-M3 |
| US-12 | Mahasiswa | menerima peringatan jika sinkron gagal berulang | tidak mengira "tidak ada tugas" padahal bot rusak | M3 |
| US-13 | Mahasiswa | bertanya bebas (`/ask jadwalku besok?`) | akses cepat tanpa hafal perintah | M9 |
| US-14 | Pengembang | memasang instance baru dengan satu `.env` dan satu perintah | cepat dan dapat diulang | M1 ✅ |

### 4.3 Skenario kegagalan yang harus ditangani dengan baik

- Brone tidak bisa dijangkau, token kedaluwarsa, atau mengembalikan feed kosong secara keliru.
- Dosen mengubah atau menghapus tenggat setelah pengingat dikirim.
- Bot mati/restart di tengah mengirim pengingat.
- Pengguna menunda pengingat melewati tenggat.
- Discord membatasi laju (rate limit) atau interaksi kedaluwarsa.

---

## 5. Prinsip produk

1. **Dorong, jangan tarik.** Informasi penting datang ke pengguna; pengguna tidak perlu mengecek.
2. **Diam itu fitur.** Satu pengingat paling relevan per evaluasi; jam tenang; tidak spam.
3. **Rahasia minimal, terenkripsi, tak terlihat.** Utamakan token terbatas daripada password. Tidak pernah di log, error, atau pesan.
4. **Manusia di dalam lingkaran untuk tindakan bermakna.** Aksi yang mengubah data eksternal atau bernilai akademik butuh konfirmasi eksplisit.
5. **Jujur saat tidak tahu.** Feed kosong bukan "semua tugas dihapus"; sumber gagal bukan "tidak ada tugas".
6. **Inti murni, tepi kotor.** Logika waktu/pengingat murni dan deterministik; I/O hanya di adapter.
7. **Satu instance, satu pemilik.** Menolak kompleksitas multi-tenant sejak awal.
8. **Mudah dipasang oleh non-ahli.** Konfigurasi lewat environment, satu image, dokumentasi langkah demi langkah.

---

## 6. Ruang lingkup dan status baseline

### 6.1 Dalam lingkup (versi 1.0)

Pengingat tugas Brone, perintah tugas, brief pagi, pengaturan, Google Calendar (CRUD, multi-kalender,
undangan/RSVP), presensi SIAM (bersyarat hasil riset), hardening dan rilis. Pasca-1.0: `/ask`, API
webhook/MCP, Gmail, fitur tambahan di [§7.12](#712-backlog-fitur-tambahan).

### 6.2 Di luar lingkup

Lihat [§3.2](#32-non-tujuan-eksplisit). Tambahan: dukungan platform chat selain Discord (Telegram, WhatsApp) tidak
direncanakan; arsitektur memungkinkannya via port `Notifier` tetapi tidak dikerjakan.

### 6.3 Status baseline (hasil kerja M1 + M2)

| Area | Status | Catatan |
|---|---|---|
| Domain (`Item`, `Status`), clock | ✅ Selesai, teruji | |
| Mesin pengingat murni (offset, jam tenang, snooze, urgensi) | ✅ Selesai, teruji (`-race`) | Lihat [§8.1](#81-semantik-pengingat) |
| Konfigurasi env + validasi menyeluruh | ✅ Teruji | |
| Vault AES-256-GCM (nama sebagai AAD) | ✅ Teruji | |
| Parser iCal (subset RFC 5545) | ✅ Teruji | Belum divalidasi dengan ekspor Brone nyata |
| Sumber Brone (https-only, batas 5 MiB, URL dibuang dari error) | ✅ Teruji | idem |
| Sync, Tasks, Reminders, Health (lapisan `app`) | ✅ Teruji dengan store memori | |
| Penjadwal dengan pemulihan panic/error | ✅ Teruji | |
| Presentasi Indonesia (WIB/WITA/WIT, kartu pengingat) | ✅ Teruji | |
| Store SQLite + migrasi 0001 | 🟡 Kode dikompilasi dan SQL diverifikasi terpisah; **tes integrasi nyata belum dijalankan** | `make integration` |
| Adapter Discord (bot, guard, tombol, `/ping` `/status` `/tugas`) | 🟡 Dikompilasi hanya terhadap stub `discordgo`; **belum diuji dengan Discord sungguhan** | |
| CLI (`serve`, `sync`, `secret`, `keygen`, `version`) | ✅ Struktur ada | |
| Docker, Compose, CI | 🟡 Ditulis; belum dijalankan end-to-end di lingkungan nyata | |
| Dokumentasi + 5 ADR + roadmap + first-run | ✅ | PRD ini menggantikan roadmap sebagai sumber kebenaran produk |

**Konsekuensi:** langkah pertama implementasi adalah *validasi baseline* (§15, M0), bukan fitur baru.

---

## 7. Requirement fungsional

Legenda prioritas: **M** = Must (wajib untuk rilis targetnya), **S** = Should, **C** = Could.
Legenda status: ✅ ada di baseline, 🟡 sebagian, ⬜ belum.

### 7.1 Platform inti (CORE)

| ID | Requirement | Pri | Rilis | Status |
|---|---|---|---|---|
| FR-CORE-01 | Sistem WAJIB berjalan sebagai satu proses `heed serve` per instance, dengan satu database SQLite dan satu bot Discord. | M | M1 | ✅ |
| FR-CORE-02 | Konfigurasi WAJIB berasal dari environment (`HEED_*`), divalidasi sekaligus saat start, dan melaporkan *semua* kesalahan dalam satu pesan. | M | M1 | ✅ |
| FR-CORE-03 | Rahasia (token, URL iCal) WAJIB disimpan terenkripsi di tabel `secrets` dan dikelola lewat CLI (`heed secret set\|list\|delete`, nilai dari stdin). | M | M1 | ✅ |
| FR-CORE-04 | Migrasi DB WAJIB tertanam, berjalan otomatis saat start, maju-saja (forward-only), dan membuat salinan cadangan sebelum migrasi yang mengubah skema. | M | M1/M8 | 🟡 (otomatis ✅, cadangan ⬜) |
| FR-CORE-05 | Subcommand `heed sync [--check]` WAJIB menjalankan sinkron sekali dan keluar dengan kode status yang bermakna (untuk cron/n8n/uji manual). | M | M1 | ✅ |
| FR-CORE-06 | Subcommand `heed healthcheck` WAJIB tersedia untuk `HEALTHCHECK` Docker (image distroless tanpa curl), memeriksa DB terbuka dan penjadwal hidup. | S | M8 | ⬜ |
| FR-CORE-07 | Subcommand `heed backup <file>` SEHARUSNYA membuat salinan konsisten database (mis. `VACUUM INTO`) tanpa menghentikan bot. | S | M8 | ⬜ |
| FR-CORE-08 | Subcommand `heed doctor` SEHARUSNYA memeriksa konfigurasi, konektivitas Discord/Brone/Google, izin bot, dan melaporkan perbaikan yang disarankan. | S | M8 | ⬜ |
| FR-CORE-09 | Shutdown WAJIB anggun: menghentikan penjadwal, menyelesaikan atau membatalkan-dengan-rollback pengiriman yang sedang berjalan, menutup DB. | M | M1 | ✅ |
| FR-CORE-10 | Log WAJIB terstruktur (`slog`), format `text` atau `json`, level dapat diatur, dan tidak memuat rahasia (lihat NFR-SEC-03). | M | M1 | ✅ |

### 7.2 Sumber tugas Brone (BRONE)

| ID | Requirement | Pri | Rilis | Status |
|---|---|---|---|---|
| FR-BRONE-01 | Heed WAJIB mengambil tugas/tenggat dari URL ekspor kalender iCal Brone milik pengguna secara berkala (`HEED_SYNC_INTERVAL`, default 20 menit, minimum 5 menit). | M | M2 | ✅ |
| FR-BRONE-02 | Pengambilan WAJIB hanya lewat `https`, dengan batas ukuran 5 MiB, batas redirect, dan timeout. URL (yang membawa token) WAJIB dibuang dari semua pesan error. | M | M2 | ✅ |
| FR-BRONE-03 | Parser WAJIB menangani line folding, parameter, escape, waktu UTC/TZID/floating/all-day; event all-day dipetakan ke 23:59 zona waktu pengguna; event `CANCELLED` dibuang; deskripsi HTML dibersihkan. | M | M2 | ✅ |
| FR-BRONE-04 | Sinkron WAJIB idempoten dan dihitung oleh fungsi murni (`planSync`): menyisipkan item baru, memperbarui yang berubah, menandai `removed` yang hilang dari feed, dan **mereset riwayat pengingat** bila tenggat berubah. | M | M2 | ✅ |
| FR-BRONE-05 | Feed kosong atau tidak valid WAJIB **tidak** dianggap "semua tugas dihapus"; sinkron dilaporkan gagal dan data lama dipertahankan. | M | M2 | ✅ |
| FR-BRONE-06 | Item **baru** yang tenggatnya sudah lewat lebih dari 24 jam (`gracePast`) WAJIB diabaikan (tidak disimpan); item yang muncul kembali setelah ditandai `removed` WAJIB dibuka kembali; item yang ditandai `done`/`dismissed` pengguna WAJIB mempertahankan statusnya. | M | M2 | ✅ |
| FR-BRONE-07 | Host URL Brone SEHARUSNYA dibatasi ke allowlist (default `brone.ub.ac.id`, dapat diganti untuk Moodle lain via konfigurasi eksplisit). | S | M8 | ⬜ |
| FR-BRONE-08 | Heed SEHARUSNYA mendeteksi dan menyampaikan perubahan penting: tenggat dimajukan/dimundurkan, tugas baru muncul. | S | M3 | ⬜ |
| FR-BRONE-09 | **Opsional:** Heed BOLEH memakai token web service Moodle (jika diaktifkan admin Brone) untuk status pengumpulan, nilai, pengumuman, dan materi baru. Token disimpan di vault; hanya izin baca. | C | M7 | ⬜ (bergantung [S-2](#spike-riset-wajib-sebelum-implementasi)) |
| FR-BRONE-10 | Tugas yang statusnya diketahui "sudah dikumpulkan" (bila FR-BRONE-09 ada) SEHARUSNYA otomatis ditandai selesai dan pengingatnya berhenti. | S | M7 | ⬜ |

### 7.3 Mesin pengingat (REM)

| ID | Requirement | Pri | Rilis | Status |
|---|---|---|---|---|
| FR-REM-01 | Offset pengingat WAJIB dapat dikonfigurasi (default `3d,1d,3h`). | M | M2 | ✅ |
| FR-REM-02 | Evaluasi WAJIB menghasilkan **paling banyak satu pengingat per item per evaluasi**: offset paling mendesak; semua offset yang terlewati ikut ditandai terkirim agar tidak ada pengingat ganda beruntun. | M | M2 | ✅ |
| FR-REM-03 | Jam tenang (default 23:00–06:00, zona pengguna) WAJIB menunda pengingat; tenggat dalam `HEED_QUIET_URGENT_WITHIN` (default 2 jam) WAJIB tetap dikirim. | M | M2 | ✅ |
| FR-REM-04 | Snooze WAJIB dibatasi: tidak lewat `tenggat − 5 menit`, maksimum 7 hari. Setelah snooze berakhir WAJIB ada pengingat "snooze selesai". | M | M2 | ✅ |
| FR-REM-05 | Pengiriman WAJIB berurutan *mark → send → rollback-bila-gagal* sehingga kegagalan kirim tidak menghilangkan pengingat, dan rollback WAJIB tetap jalan walau konteks dibatalkan saat shutdown (`context.WithoutCancel`). | M | M2 | ✅ |
| FR-REM-06 | Pengingat WAJIB berupa kartu (embed) dengan judul, mata kuliah, tenggat relatif+absolut (WIB/WITA/WIT), tautan ke Brone, warna sesuai urgensi, dan tombol aksi. | M | M2 | ✅ |
| FR-REM-07 | Pengingat WAJIB me-mention pemilik jika `HEED_DISCORD_OWNER_ID` diisi, dan **tidak** boleh memicu `@everyone`/`@here`/role (AllowedMentions dibatasi). | M | M2 | 🟡 (kartu pengingat ✅: hanya pemilik yang boleh di-mention; pesan non-pengingat lain WAJIB memakai `AllowedMentions` kosong secara default) |
| FR-REM-08 | Offset dan jam tenang SEHARUSNYA dapat diubah lewat perintah (`/pengaturan`) dan disimpan di DB, menimpa default env. | S | M3 | ⬜ |
| FR-REM-09 | Pengingat untuk tugas pribadi (`/todo`) dan event Calendar WAJIB memakai mesin yang sama (satu `Item` abstrak, `Source` berbeda). | M | M3–M5 | ⬜ |
| FR-REM-10 | Eskalasi untuk tenggat sangat dekat yang belum ditangani SEHARUSNYA dapat dikonfigurasi (mis. ulangi tiap 30 menit pada jam terakhir), default mati. | C | M8+ | ⬜ |

### 7.4 Antarmuka Discord (DSC)

| ID | Requirement | Pri | Rilis | Status |
|---|---|---|---|---|
| FR-DSC-01 | Bot WAJIB hanya melayani **satu channel** (`HEED_DISCORD_CHANNEL_ID`) dan, bila diisi, **satu pengguna** (`HEED_DISCORD_OWNER_ID`). Interaksi di luar itu WAJIB ditolak secara ephemeral tanpa membocorkan data. | M | M1 | ✅ |
| FR-DSC-02 | Perintah slash WAJIB didaftarkan saat `ready`; jika `HEED_DISCORD_GUILD_ID` diisi, terdaftar per-guild (muncul seketika). | M | M1 | ✅ |
| FR-DSC-03 | Interaksi WAJIB di-ack < 3 detik; pekerjaan lama memakai respons tertunda (deferred) lalu edit. | M | M2 | 🟡 |
| FR-DSC-04 | Tombol memakai custom ID `item:<id>:<action>`; setelah aksi, pesan WAJIB diperbarui dan komponen dihapus secara eksplisit. | M | M2 | ✅ |
| FR-DSC-05 | Tombol di pesan lama (item sudah selesai/dihapus) WAJIB ditangani dengan pesan yang jelas, bukan error. | M | M2 | 🟡 |
| FR-DSC-06 | Bot WAJIB hanya meminta izin minimum: kirim pesan, embed, slash command. **Tanpa** Administrator dan **tanpa** privileged intent. | M | M1 | ✅ (dokumentasikan) |
| FR-DSC-07 | Penanganan rate limit dan gangguan Discord WAJIB tidak merusak data (lihat FR-REM-05) dan dicoba ulang pada evaluasi berikutnya. | M | M2 | ✅ |
| FR-DSC-08 | `/bantuan` SEHARUSNYA menampilkan daftar perintah dan status fitur yang aktif. | S | M3 | ⬜ |

**Perintah slash (acuan).** Nama pengguna-hadap berbahasa Indonesia, kecuali `/ask`.

| Perintah | Fungsi | Rilis |
|---|---|---|
| `/ping` | Cek hidup | M1 ✅ |
| `/status` | Kesehatan sinkron, jumlah tugas terbuka, waktu sinkron terakhir | M1 ✅ |
| `/tugas [rentang]` | Daftar tugas mendatang (`hari-ini`, `minggu-ini`, `semua`, dst.) dengan tombol aksi | M2 ✅ |
| `/sinkron` | Paksa sinkron sekarang | M3 |
| `/brief` | Tampilkan ringkasan pagi sekarang | M3 |
| `/pengaturan` | Lihat/ubah offset, jam tenang, jam brief, zona waktu | M3 |
| `/todo tambah\|daftar\|selesai\|hapus` | Tugas pribadi | pasca-M3 |
| `/kalender daftar\|tambah\|ubah\|hapus` | CRUD event Google Calendar | M4–M5 |
| `/kalender undang`, `/rsvp` | Undangan dan respons | M6 |
| `/jadwal` | Jadwal kuliah hari ini/minggu ini | M7 (bersyarat) |
| `/presensi` | Status/konfirmasi presensi | M7 (bersyarat) |
| `/bantuan` | Bantuan | M3 |
| `/ask <pertanyaan>` | Agen percakapan | M9 |

### 7.5 Brief pagi dan pengaturan (BRIEF, SET) — M3

| ID | Requirement | Pri |
|---|---|---|
| FR-BRIEF-01 | Pada jam yang dapat diatur (default 06:30 zona pengguna), Heed WAJIB mengirim satu pesan ringkasan: tugas jatuh tempo hari ini dan 3 hari ke depan, event Calendar hari ini (bila terhubung), jumlah tugas terlambat. | M |
| FR-BRIEF-02 | Brief WAJIB dilewati (tidak mengirim pesan kosong) bila tidak ada isi bermakna, kecuali pengguna mengaktifkan "selalu kirim". | S |
| FR-BRIEF-03 | Brief WAJIB mengikuti jam tenang dan idempoten per hari (tidak terkirim dua kali walau restart). | M |
| FR-SET-01 | Pengaturan pengguna (offset, jam tenang, jam brief, zona waktu, level mention) WAJIB disimpan di tabel `settings` dan divalidasi dengan aturan yang sama seperti env. | M |
| FR-SET-02 | Urutan prioritas WAJIB: pengaturan DB > env > default. `/pengaturan reset` mengembalikan ke env/default. | M |
| FR-SET-03 | Perubahan pengaturan WAJIB berlaku pada evaluasi pengingat berikutnya tanpa restart. | M |

### 7.6 Kesehatan dan operasional (OPS) — M3/M8

| ID | Requirement | Pri |
|---|---|---|
| FR-OPS-01 | Setelah `N` (default 3) kegagalan sinkron berturut-turut, Heed WAJIB memberi tahu pemilik sekali (tidak berulang-ulang), dengan penyebab yang dapat ditindaklanjuti (mis. "URL kedaluwarsa, ganti dengan `heed secret set …`"). Saat pulih WAJIB ada pesan pemulihan singkat. |
| FR-OPS-02 | Tabel `sync_runs` WAJIB mencatat tiap sinkron (waktu, sumber, hasil, jumlah sisip/ubah/hapus, durasi, kode error tanpa rahasia). |
| FR-OPS-03 | `/status` WAJIB menampilkan sinkron terakhir yang berhasil dan jumlah kegagalan beruntun. |
| FR-OPS-04 | Heed SEHARUSNYA dapat mengekspor data pengguna (`heed export`) dalam JSON untuk portabilitas. |

### 7.7 Tugas pribadi (TODO) — pasca-M3

| ID | Requirement | Pri |
|---|---|---|
| FR-TODO-01 | Pengguna WAJIB dapat menambah tugas pribadi (judul, tenggat opsional, catatan) lewat `/todo tambah` dengan parsing tanggal yang jelas (format eksplisit + beberapa kata kunci seperti "besok 14.00"). | S |
| FR-TODO-02 | Tugas pribadi WAJIB memakai `Item` dan mesin pengingat yang sama dengan `Source = "personal"`. | S |
| FR-TODO-03 | `/tugas` WAJIB menampilkan tugas Brone dan pribadi bersama, dengan penanda sumber. | S |

### 7.8 Google Calendar (CAL) — M4–M6

**Prasyarat produk:** OAuth *per-orang* memakai client OAuth milik pengguna sendiri (bukan client bersama).
Scope minimum: `calendar.events` (ditambah scope baca daftar kalender bila diperlukan; tetapkan saat M4).
Consent screen WAJIB berstatus **Production** (mode Testing+External membuat refresh token kedaluwarsa dalam 7 hari).

| ID | Requirement | Pri | Rilis |
|---|---|---|---|
| FR-CAL-01 | Alur otorisasi WAJIB dapat diselesaikan di mesin headless (mis. device flow atau salin-tempel kode), tanpa server web publik. Refresh token disimpan di vault. | M | M4 |
| FR-CAL-02 | `/kalender daftar [rentang]` WAJIB menampilkan event dari kalender yang dipilih, dengan zona waktu benar dan all-day ditangani. | M | M4 |
| FR-CAL-03 | `/kalender tambah` WAJIB membuat event (judul, mulai, selesai/durasi, kalender tujuan, lokasi, deskripsi) setelah **pratinjau dan konfirmasi** dengan tombol. | M | M4 |
| FR-CAL-04 | `/kalender ubah` dan `/kalender hapus` WAJIB meminta konfirmasi dan menangani event berulang (hanya instans ini / seluruh seri) secara eksplisit. | M | M5 |
| FR-CAL-05 | Banyak kalender WAJIB didukung lewat **alias** di konfigurasi/pengaturan (mis. `pribadi`, `kita`, `kampus`). Hak akses (`accessRole`) dari API WAJIB dihormati: kalender `reader` tidak dapat ditulis dan UI WAJIB menjelaskannya. | M | M5 |
| FR-CAL-06 | Heed WAJIB menyinkronkan event kalender secara berkala (token sinkron inkremental `syncToken` bila tersedia), mendeteksi perubahan/pembatalan, dan memberi tahu perubahan relevan. | S | M5 |
| FR-CAL-07 | Pengingat event Google SEHARUSNYA dicerminkan ke Discord memakai mesin pengingat (`Source = "gcal"`), dengan offset event sendiri bila ada, jika tidak memakai offset default. | S | M5 |
| FR-CAL-08 | Pengguna WAJIB dapat mengundang peserta (surel/kontak beralias) ke event dan memilih apakah Google mengirim surel undangan. | M | M6 |
| FR-CAL-09 | RSVP: Heed WAJIB menampilkan status undangan yang diterima dan memungkinkan pengguna menerima/menolak/mungkin lewat tombol; serta menampilkan status RSVP peserta pada event yang ia buat. | S | M6 |
| FR-CAL-10 | Model berbagi: dukung **dua pola** tanpa memaksa salah satu: (a) kalender bersama yang sudah dibagikan di Google ("Kita"), (b) event di kalender sendiri dengan undangan. Pengguna memilih lewat alias/opsi saat tambah. | M | M6 |
| FR-CAL-11 | Kontak: daftar kontak beralias (nama → surel) tersimpan di DB untuk undangan cepat; tidak membaca Google Contacts di versi 1.0. | S | M6 |
| FR-CAL-12 | Kesalahan API (kuota, token dicabut, 403 akses) WAJIB diterjemahkan ke pesan yang dapat ditindaklanjuti; token dicabut WAJIB memicu notifikasi pemilik (FR-OPS-01). | M | M4 |

### 7.9 SIAM: jadwal dan presensi (SIAM) — M7, **bersyarat**

> **Peringatan.** Mekanisme presensi, keberadaan captcha, dan kebolehan akses otomatis di SIAM **belum
> tervalidasi**. Dokumentasi UB menyebut presensi dibuka/ditutup dosen melalui sistem kampus (mis. SIADO/Gapura
> Apps), sehingga sebagian presensi mungkin tidak ada di SIAM sama sekali. Seluruh bagian ini bergantung
> pada hasil **Spike S-1 dan S-3** ([§17](#spike-riset-wajib-sebelum-implementasi)). Jika spike menyimpulkan
> otomasi tidak layak, tidak aman, atau melanggar ketentuan kampus, Heed hanya mengerjakan **Tingkat A**.

Heed mendefinisikan **tiga tingkat kemampuan** sebagai port `Attendance`, diimplementasikan bertahap:

| Tingkat | Kemampuan | Kredensial | Risiko |
|---|---|---|---|
| **A — Pengingat + tautan** | Dari jadwal kuliah (kalender/iCal/impor manual), Heed mengingatkan "kelas X mulai pukul …, presensi biasanya dibuka sekarang" dengan tombol tautan langsung ke halaman presensi resmi. | Tidak ada | Rendah |
| **B — Deteksi** | Heed mendeteksi bahwa presensi sedang dibuka dan memberi tahu. | Perlu sesi/akun SIAM | Sedang |
| **C — Konfirmasi lalu kirim** | Setelah pengguna menekan tombol konfirmasi untuk sesi tertentu, Heed meneruskan presensi atas namanya. | Perlu sesi/akun SIAM | Tinggi |

| ID | Requirement | Pri | Tingkat |
|---|---|---|---|
| FR-SIAM-01 | Heed WAJIB menyediakan Tingkat A tanpa kredensial UB, memakai data jadwal yang tersedia lewat jalur aman. | M | A |
| FR-SIAM-02 | Jika Tingkat B/C dibangun, kredensial SIAM **opsional** (opt-in eksplisit per instance), disimpan hanya di vault terenkripsi, dengan peringatan jelas saat `heed secret set` dan di dokumentasi. Alternatif (impor cookie sesi berumur pendek) WAJIB dipertimbangkan di Spike S-1. | M | B/C |
| FR-SIAM-03 | Heed **TIDAK PERNAH** mengirim presensi tanpa tombol konfirmasi dari pemilik untuk **sesi spesifik tersebut** pada saat itu juga. Tidak ada mode "otomatis", tidak ada jadwal kirim, tidak ada konfirmasi massal. | M (invarian) | C |
| FR-SIAM-04 | Heed **TIDAK** memalsukan lokasi, perangkat, atau identitas, tidak memecahkan captcha, dan tidak melewati kontrol akses. Jika SIAM meminta captcha/OTP, Heed menyerahkan kembali ke pengguna dengan tautan. | M (invarian) | B/C |
| FR-SIAM-05 | Setiap upaya presensi WAJIB dicatat di `attendance_audit` (waktu, sesi, hasil, tanpa rahasia) dan ditampilkan lewat `/presensi riwayat`. | M | C |
| FR-SIAM-06 | Untuk mengurangi dampak jika SIAM berubah/menolak, adapter WAJIB gagal dengan aman ("tidak bisa memastikan presensi, buka tautan ini"), tidak mencoba berulang agresif, dan menghormati pembatasan laju. | M | B/C |
| FR-SIAM-07 | `/jadwal` SEHARUSNYA menampilkan jadwal kuliah (hari ini/minggu ini) dari sumber yang valid (SIAM bila Spike S-1 menyetujui, atau impor). | S | A |
| FR-SIAM-08 | Rekap kehadiran dan peringatan batas minimal kehadiran (mis. 75%; periksa aturan fakultas) SEHARUSNYA tersedia jika data dapat diperoleh dengan aman. | C | B |
| FR-SIAM-09 | Kegagalan login berulang WAJIB dihentikan otomatis (hindari penguncian akun) dan dilaporkan ke pemilik. | M | B/C |

### 7.10 Gmail (MAIL) — pasca-1.0

Tidak termasuk 1.0. Persyaratan awal untuk perencanaan:

| ID | Requirement | Pri |
|---|---|---|
| FR-MAIL-01 | Hanya-baca secara default (scope minimal); tidak ada kirim/hapus surel di v1. | M |
| FR-MAIL-02 | Notifikasi surel penting berdasarkan aturan eksplisit pengguna (pengirim/label/kata kunci), bukan "AI memutuskan". | S |
| FR-MAIL-03 | Isi surel tidak disimpan permanen; hanya metadata minimal yang diperlukan untuk dedup. | M |
| FR-MAIL-04 | Verifikasi kembali kebijakan scope sensitif/terbatas Google untuk klien OAuth milik sendiri saat fase ini dimulai. | M |

### 7.11 Agen `/ask`, API, dan MCP (AGT) — M9

Detail rancangan ada di dokumen `agent.md` yang sudah ada; ringkasan requirement:

| ID | Requirement | Pri |
|---|---|---|
| FR-AGT-01 | `/ask` WAJIB berada di repo yang sama, memakai **use case** yang sama dengan perintah slash, lewat registry tool (`internal/agent/tools`). Tidak ada jalur data paralel. | M |
| FR-AGT-02 | Tool WAJIB dikelompokkan dalam tingkat izin: **baca** (bebas), **ubah** (wajib konfirmasi tombol, pratinjau dampak), **terlarang** (tidak pernah terpapar ke agen). **Presensi termasuk terlarang** untuk agen. | M |
| FR-AGT-03 | Konten tak tepercaya (judul/deskripsi tugas, isi surel, nama event) WAJIB diperlakukan sebagai data, bukan instruksi (mitigasi prompt injection): dibingkai jelas di prompt, tanpa kemampuan memicu tool ubah tanpa konfirmasi manusia. | M |
| FR-AGT-04 | Penyedia LLM WAJIB dapat diganti lewat port `internal/llm` (hosted atau lokal); kunci API disimpan di vault; batas token/biaya dan batas laju dapat dikonfigurasi. | M |
| FR-AGT-05 | API webhook/HTTP lokal opsional (autentikasi token, bind localhost default) SEHARUSNYA mengekspos use case untuk n8n/otomasi; mati secara default. | S |
| FR-AGT-06 | Heed BOLEH mengekspos use case baca sebagai server MCP lokal. | C |

### 7.12 Backlog fitur tambahan

Urutan menurut manfaat (dari roadmap), semuanya **Could/Should** pasca-1.0 kecuali dinaikkan:

1. `/todo` pribadi (diangkat ke Should, §7.7)
2. Rekap presensi dan peringatan batas kehadiran
3. Pembaruan mata kuliah Brone: materi baru, pengumuman dosen, kuis dibuka/ditutup, nilai terbit
4. Kalender akademik: tenggat KRS, pembayaran UKT, jadwal UTS/UAS dengan hitung mundur
5. Blok belajar otomatis menjelang deadline besar; ringkasan mingguan Minggu malam
6. Pelacak skripsi: tonggak, jadwal bimbingan, pengingat revisi
7. Pencari waktu kosong ("kapan aku bebas 2 jam minggu ini?") memakai tugas + kalender

### 7.13 Migrasi dan penamaan (MIG)

| ID | Requirement | Pri | Rilis |
|---|---|---|---|
| MIG-1 | Proyek WAJIB diganti nama dari `ubot` ke **Heed** secara menyeluruh: module path Go, nama binary (`heed`), prefix env (`HEED_`), nama image/service/volume Docker, workflow CI, README, ADR, dan seluruh dokumen. | M | M0 |
| MIG-2 | Selama masa transisi, loader konfigurasi SEHARUSNYA membaca `UBOT_*` sebagai alias terdepresiasi dengan peringatan log, dihapus di rilis berikutnya. (Hanya relevan jika sudah ada instance berjalan.) | S | M0 |
| MIG-3 | File `LICENSE` WAJIB ditambahkan sebelum repo dibuka ke publik (lihat D-1). README WAJIB memuat pernyataan: *"Proyek independen, tidak berafiliasi dengan Universitas Brawijaya."* | M | M0 |

---

## 8. Spesifikasi perilaku kunci

### 8.1 Semantik pengingat

Bagian ini normatif; implementasi ada di `internal/reminder` sebagai fungsi murni
`Evaluate(policy, now, items, sent) []Decision`. Setiap perubahan aturan WAJIB disertai test.

1. **Kandidat.** Item `Active()` (status `open`) dengan tenggat di masa depan atau dalam jendela urgensi.
2. **Offset.** Untuk tiap offset `o` yang waktu pemicunya (`tenggat − o`) ≤ `now` dan belum tercatat terkirim, offset itu "terpicu".
3. **Satu per evaluasi.** Dari offset terpicu, pilih yang **paling mendesak** (offset terkecil). Kirim satu pengingat; tandai *semua* offset terpicu sebagai terkirim.
4. **Jam tenang.** Bila `now` dalam jam tenang: tunda (tidak menandai) kecuali sisa waktu ≤ `UrgentWithin`.
5. **Snooze.** Item dengan `SnoozedUntil > now` dilewati. Saat `SnoozedUntil ≤ now`, kirim pengingat "snooze selesai" dan bersihkan snooze (`ClearSnooze`). Snooze dijepit ke `tenggat − 5m` dan maksimum 7 hari; di luar itu → `ErrInvalidSnooze` / `ErrTooCloseToDeadline`.
6. **Perubahan tenggat.** Bila tenggat berubah di sumber, riwayat pengingat item di-reset (`ResetReminders`) agar offset dihitung ulang.
7. **Urutan pengiriman.** `MarkSent` → `Notifier.Send` → bila gagal `Unmark` (dengan konteks yang tidak ikut dibatalkan saat shutdown).
8. **Determinisme.** Hanya `Clock` yang menyediakan waktu; tidak ada `time.Now()` di inti.

**Contoh penerimaan.**

- *Given* tugas jatuh tempo Jumat 23:59, *when* sekarang Selasa 23:59 (offset 3d) dan bukan jam tenang, *then* tepat satu pengingat "3 hari" terkirim.
- *Given* bot mati selama 2 hari dan baru hidup Kamis 12:00 (offset 3d dan 1d terlewati, 3h belum), *then* hanya satu pengingat (yang paling mendesak, 1d) terkirim, dan 3d ditandai terkirim.
- *Given* sekarang 01:00 dan tenggat 05:00 (4 jam lagi), *then* ditunda sampai 06:00 karena > 2 jam; *given* tenggat 02:30, *then* dikirim langsung (≤ 2 jam).
- *Given* pengguna menunda 3 jam dan tenggat 2 jam lagi, *then* ditolak/dijepit dan pengguna diberi tahu.
- *Given* dosen memundurkan tenggat, *then* offset dihitung ulang dari tenggat baru.

### 8.2 Semantik sinkron

1. Ambil feed → parse → rencanakan (`planSync`, murni) → terapkan atomik (`ItemRepository.Apply(ChangeSet)`) dalam satu transaksi.
2. Feed kosong/tidak valid → gagal, tidak menghapus apa pun (FR-BRONE-05).
3. Item `open` yang hilang dari feed **tidak kosong** dan tenggatnya masih di depan → ditandai `removed` (pengingat berhenti); jika tenggatnya sudah lewat, dibiarkan. Item `removed` yang muncul kembali → dibuka kembali. Item baru dengan tenggat lebih dari 24 jam di belakang (`gracePast`) diabaikan.
4. Item yang ditandai pengguna (`done`/`dismissed`) **mempertahankan** statusnya pada sinkron berikutnya (perilaku sekarang). Apakah perubahan tenggat yang signifikan harus membuka kembali item `done` belum diputuskan; aturannya wajib ditetapkan di ADR 0008 sebelum M3 (D-5).
5. Sinkron mencatat `sync_runs` (FR-OPS-02) dan memperbarui `Health`.

### 8.3 Alur konfirmasi tindakan ubah

Semua tindakan yang mengubah sistem eksternal (event Calendar, undangan, presensi, dan tool agen jenis ubah) mengikuti pola yang sama:

1. Parse dan validasi niat.
2. Tampilkan **pratinjau** dampak (apa yang dibuat/diubah/dihapus, dengan waktu absolut dan zona).
3. Minta konfirmasi tombol (✅ Lanjut / ✖ Batal), kedaluwarsa dalam 5 menit.
4. Eksekusi hanya jika yang menekan adalah pemilik dan pratinjau masih valid (hash niat cocok).
5. Catat audit; laporkan hasil dengan tautan ke objek.

### 8.4 Alur penyiapan pengguna baru (acuan UX)

1. Buat aplikasi + bot Discord, aktifkan Developer Mode, salin ID channel/pengguna/server.
2. `heed keygen` → isi `.env`.
3. Di Brone: ekspor kalender → salin URL → `heed secret set brone_ical_url` (stdin).
4. `docker compose up -d`.
5. `/ping` lalu `/status` → harus menampilkan sinkron pertama berhasil.
6. `heed doctor` memeriksa semuanya dan menunjukkan langkah berikutnya.

Kriteria: ≤ 30 menit untuk pengguna non-pengembang (metrik §3.3).

---

## 9. Requirement non-fungsional

### 9.1 Keamanan (NFR-SEC)

| ID | Requirement |
|---|---|
| NFR-SEC-01 | Semua rahasia saat istirahat terenkripsi AES-256-GCM; nama rahasia dipakai sebagai AAD agar blob tidak dapat dipindah antar-nama. Kunci 32 byte dari `HEED_ENCRYPTION_KEY` (base64), tidak pernah disimpan di DB. |
| NFR-SEC-02 | Nonce unik per enkripsi; gagal dekripsi tidak membocorkan detail (tanpa oracle). |
| NFR-SEC-03 | Tidak ada rahasia di log, pesan error, embed Discord, atau stack trace. Wajib ada test yang mem-*fuzz* jalur error utama dan memeriksa tidak ada token/URL bocor (mis. `withoutURL`). |
| NFR-SEC-04 | Container berjalan non-root pada image distroless, filesystem read-only, `cap_drop: ALL`, `no-new-privileges`, volume data bernama. |
| NFR-SEC-05 | Permukaan jaringan minimum: hanya egress ke Discord, Brone (host allowlist), Google (bila aktif), dan LLM (bila aktif). Tidak ada port masuk secara default. |
| NFR-SEC-06 | Konten dari sumber eksternal (judul/deskripsi) WAJIB disanitasi sebelum ditampilkan: batasi panjang, hapus mention massal, netralkan markdown berbahaya; `AllowedMentions` WAJIB dibatasi hanya ke pemilik. |
| NFR-SEC-07 | Dependensi WAJIB dipindai (govulncheck dan pembaruan otomatis di CI); versi dikunci lewat `go.sum`; rilis ditandatangani dan disertai SBOM (M8). |
| NFR-SEC-08 | Konfirmasi tindakan sensitif WAJIB divalidasi di sisi server (ID pengguna + token niat), bukan hanya bergantung pada tombol. |

### 9.2 Privasi (NFR-PRIV)

| ID | Requirement |
|---|---|
| NFR-PRIV-01 | Data tetap di mesin pengguna; tidak ada telemetri, analitik, atau panggilan "phone home". |
| NFR-PRIV-02 | Data minimum: simpan hanya yang diperlukan (judul, tenggat, tautan, status). Isi surel dan materi kuliah tidak disimpan permanen. |
| NFR-PRIV-03 | Pengguna dapat menghapus semua datanya (`heed purge` atau hapus volume) dan mengekspor (`heed export`). |
| NFR-PRIV-04 | Bila `/ask` memakai LLM hosted, dokumentasi WAJIB menjelaskan data apa yang dikirim ke pihak ketiga, dan konteks WAJIB diminimalkan. |

### 9.3 Keandalan (NFR-REL)

| ID | Requirement |
|---|---|
| NFR-REL-01 | Pengingat bersifat *at-least-once dengan dedup*: kegagalan kirim tidak menghilangkan pengingat; dedup mencegah duplikat (UNIQUE pada riwayat terkirim). |
| NFR-REL-02 | Setiap job terjadwal WAJIB memulihkan diri dari panic dan error tanpa menghentikan proses; error dicatat dan dihitung. |
| NFR-REL-03 | Sinkron tidak boleh merusak data pada kegagalan parsial (transaksi atomik). |
| NFR-REL-04 | Restart kapan saja aman: tidak ada status penting hanya di memori. |
| NFR-REL-05 | Ketergantungan eksternal gagal secara terisolasi: Brone down tidak mematikan bot; Discord down tidak menghapus pengingat. |
| NFR-REL-06 | Backoff eksponensial dengan jitter untuk percobaan ulang jaringan; hormati `Retry-After`. |

### 9.4 Kinerja dan sumber daya (NFR-PERF)

| ID | Requirement |
|---|---|
| NFR-PERF-01 | Berjalan nyaman pada VPS 512 MiB / 1 vCPU atau Raspberry Pi; memori idle < 100 MiB. |
| NFR-PERF-02 | Satu koneksi SQLite (mode WAL) cukup; kueri utama dengan indeks sesuai skala ≤ 10.000 item. |
| NFR-PERF-03 | Slash command lokal merespons p95 < 1 detik; semua interaksi di-ack < 3 detik. |
| NFR-PERF-04 | Interval sinkron minimum 5 menit untuk menghormati Brone; tidak ada pemanggilan paralel ke sumber yang sama. |

### 9.5 Kemudahan operasi dan observabilitas (NFR-OPS)

| ID | Requirement |
|---|---|
| NFR-OPS-01 | Log terstruktur dengan korelasi (`run_id`, `source`, `item_id`) dan durasi. |
| NFR-OPS-02 | `/status` dan `heed doctor` memberi diagnosis yang dapat ditindaklanjuti (apa yang salah, apa langkahnya). |
| NFR-OPS-03 | Metrik Prometheus opsional (mati secara default) SEHARUSNYA tersedia untuk pengguna yang menginginkannya. |
| NFR-OPS-04 | Pembaruan: ganti image/tag, migrasi otomatis, cadangan otomatis sebelum migrasi; versi mengikuti SemVer dan `CHANGELOG`. |

### 9.6 Kemudahan pemeliharaan (NFR-MAINT)

| ID | Requirement |
|---|---|
| NFR-MAINT-01 | Arsitektur heksagonal ditegakkan: paket inti tidak mengimpor adapter; dependensi pihak ketiga hanya di `internal/adapters/*` dan `internal/store/*` (ditegakkan oleh test/linter impor). |
| NFR-MAINT-02 | Stdlib-first: dependensi baru memerlukan justifikasi tertulis (ADR atau catatan PR). |
| NFR-MAINT-03 | Setiap keputusan arsitektur penting dicatat sebagai ADR bernomor. |
| NFR-MAINT-04 | `gofmt`, `go vet`, `staticcheck`/`golangci-lint` bersih; cakupan test paket inti ≥ 85%. |

### 9.7 Lokalisasi (NFR-I18N)

| ID | Requirement |
|---|---|
| NFR-I18N-01 | Teks pengguna-hadap berbahasa Indonesia, dipusatkan di satu paket presentasi sehingga mudah diganti/ditambah bahasa (Inggris di pasca-1.0). |
| NFR-I18N-02 | Zona waktu pengguna dapat diatur (default `Asia/Jakarta`); tampilan WIB/WITA/WIT; semua waktu disimpan sebagai Unix detik UTC. |
| NFR-I18N-03 | DST tidak relevan di Indonesia tetapi kode WAJIB benar untuk zona ber-DST (uji dengan zona lain). |

### 9.8 Portabilitas

| ID | Requirement |
|---|---|
| NFR-PORT-01 | Satu binary statis (CGO nonaktif; SQLite pure-Go `modernc.org/sqlite`); image Docker multi-arch (amd64, arm64). |
| NFR-PORT-02 | Dapat berjalan tanpa Docker (binary + `.env` + systemd contoh). |

---

## 10. Arsitektur

### 10.1 Gaya

Heksagonal (ports & adapters) dengan inti **stdlib-first**. Alasan dan konsekuensinya dicatat di ADR 0002;
keputusan "inti Go, n8n opsional" di ADR 0003.

```
                    ┌──────────────────────────── cmd/heed ────────────────────────────┐
                    │  composition root: config → store → sources → app → adapters     │
                    └───────────────────────────────┬──────────────────────────────────┘
                                                    │
        ┌───────────────────────────────────────────▼───────────────────────────────────────┐
        │                                    internal/app                                   │
        │   Syncer · Reminders · Tasks · Health · (Brief, Settings, Calendar, Attendance…)  │
        └───────┬───────────────────────────┬──────────────────────────────┬────────────────┘
                │ memakai                   │ memakai                      │ memakai
        ┌───────▼────────┐          ┌───────▼────────┐            ┌────────▼────────┐
        │ internal/domain│          │internal/reminder│           │ internal/present │
        │ Item, Status   │          │ Evaluate (murni)│           │ teks ID, kartu   │
        └────────────────┘          └────────────────┘            └──────────────────┘
                │ didefinisikan oleh
        ┌───────▼────────────────────────────────────────────────────────────────────────────┐
        │                                 internal/ports                                      │
        │  Source · ItemRepository · ReminderLog · Notifier · secrets.Store · (Calendar, …)   │
        └───────▲──────────────────▲───────────────────▲──────────────────▲───────────────────┘
                │ implementasi     │                   │                  │
        ┌───────┴──────┐   ┌───────┴───────┐   ┌───────┴───────┐   ┌──────┴───────────┐
        │ adapters/    │   │ store/sqlite  │   │ source/brone  │   │ adapters/google, │
        │ discord      │   │ store/memory  │   │ (iCal, Moodle │   │ siam, llm, http  │
        │ (discordgo)  │   │               │   │  WS)          │   │ (pasca-M3)       │
        └──────────────┘   └───────────────┘   └───────────────┘   └──────────────────┘
```

### 10.2 Tata letak paket (target)

```
cmd/heed/                 main, serve, ctl (secret/keygen/sync/doctor/backup/export), runtime (composition root)
internal/domain/          Item, Status, error domain
internal/clock/           Clock, Real, Fake
internal/reminder/        Policy, Decision, Evaluate  (murni)
internal/ports/           antarmuka lintas-lapisan
internal/app/             use case: Sync, Tasks, Reminders, Health, Brief, Settings, Calendar, Attendance
internal/config/          parsing & validasi env
internal/secrets/         Box (AES-GCM), Vault, Store
internal/ical/            parser RFC 5545 (subset)
internal/source/brone/    sumber Brone (iCal; Moodle WS opsional)
internal/scheduler/       Every(...) dengan pemulihan
internal/present/         format teks/kartu Indonesia
internal/store/memory/    implementasi uji
internal/store/sqlite/    implementasi produksi + migrations/
internal/adapters/discord/  bot, guard, komponen, perintah
internal/adapters/google/   OAuth + Calendar (+ Gmail kelak)          [M4+]
internal/adapters/siam/     adapter presensi/jadwal                   [M7, bersyarat]
internal/llm/               port + adapter penyedia LLM               [M9]
internal/agent/, agent/tools/  orkestrasi agen + registry tool        [M9]
internal/api/               HTTP/webhook opsional                     [M9]
docs/                       architecture, adr/, first-run, PRD (dokumen ini)
```

### 10.3 Port utama

| Port | Tanggung jawab | Implementasi |
|---|---|---|
| `Source` | Mengambil snapshot item dari sistem eksternal (`Fetch(ctx) (items, err)`) | `source/brone`, kelak `google` (event), `personal` |
| `ItemRepository` | Baca item; terapkan `ChangeSet` atomik; ubah status/snooze | `store/sqlite`, `store/memory` |
| `ReminderLog` | `SentForActive`, `MarkSent`, `Unmark` | idem |
| `Notifier` | Mengirim pengingat/pesan ke pengguna | `adapters/discord` |
| `secrets.Store` | `GetSecret/PutSecret/DeleteSecret/ListSecrets` | idem |
| `Calendar` (baru) | List/Create/Update/Delete/Invite/RSVP | `adapters/google` |
| `Attendance` (baru) | `Schedule`, `DetectOpen`, `Submit` (sesuai Tingkat A/B/C) | `adapters/siam` |
| `LLM` (baru) | Chat/tool-calling | `llm/*` |

### 10.4 Alur data utama

**Sinkron → pengingat → aksi:**

```
Scheduler ──tick──▶ Syncer.Run ──▶ Source.Fetch ──▶ planSync(murni) ──▶ Repo.Apply(ChangeSet)
Scheduler ──tick──▶ Reminders.Tick ──▶ Repo.ListActive + Log.SentForActive ──▶ Evaluate(murni)
        ──▶ untuk tiap Decision: Log.MarkSent ──▶ Notifier.Send ──(gagal)──▶ Log.Unmark
Discord ──tombol──▶ guard.Authorized ──▶ Tasks.Complete/Snooze/Dismiss ──▶ edit pesan
```

### 10.5 Teknologi

| Aspek | Pilihan | Alasan |
|---|---|---|
| Bahasa | Go ≥ 1.24 | Preferensi pemilik, binary statis, konkurensi sederhana |
| Discord | `github.com/bwmarrin/discordgo` (hanya di adapter) | Matang, slash command + komponen |
| DB | SQLite via `modernc.org/sqlite` (pure Go), WAL, 1 koneksi | Tanpa CGO, satu file, cukup untuk skala satu orang |
| Enkripsi | stdlib `crypto/aes` + GCM | Tanpa dependensi |
| iCal | parser sendiri (subset) | Dependensi nol, perilaku terkendali |
| Container | multi-stage → distroless nonroot | Permukaan serangan kecil |
| CI | GitHub Actions: tidy-check, gofmt, vet, `test -race`, integrasi, build Docker | |
| Low-code | n8n **opsional**, hanya lewat API/webhook (M9) | n8n berlisensi *fair-code* (bukan OSI) dan tidak punya trigger Discord native yang andal |

### 10.6 Keputusan arsitektur (ADR) yang sudah ada

| ADR | Judul |
|---|---|
| 0001 | Satu instance per orang (single-tenant) |
| 0002 | Heksagonal dan stdlib-first |
| 0003 | Inti Go, n8n opsional |
| 0004 | Semantik pengingat |
| 0005 | Rahasia dan kredensial |

ADR yang perlu ditulis: 0006 sumber presensi/SIAM (hasil Spike), 0007 model Google OAuth headless,
0008 kebijakan sinkron untuk item yang diubah pengguna, 0009 tata kelola agen/tool tier, 0010 lisensi.

---

## 11. Model data

### 11.1 Yang sudah ada (migrasi 0001)

| Tabel | Kolom penting | Constraint |
|---|---|---|
| `items` | `id`, `source`, `external_id`, `title`, `course`, `url`, `description`, `due_at`, `status`, `snoozed_until`, `first_seen_at`, `updated_at` | `UNIQUE(source, external_id)`, `CHECK(status IN ('open','done','dismissed','removed'))` |
| `reminders_sent` | `item_id`, `offset`, `sent_at`, … | FK → `items` `ON DELETE CASCADE`, unik per (item, offset) |
| `secrets` | `name`, `blob` | nama divalidasi (`ValidName`) |

Semua timestamp berupa **Unix detik (UTC)**.

### 11.2 Rencana tambahan (final di file migrasi)

| Tabel | Tujuan | Milestone |
|---|---|---|
| `settings` | pasangan kunci/nilai pengaturan pengguna | M3 |
| `sync_runs` | riwayat sinkron (sumber, hasil, hitung, durasi, kode error) | M3 |
| `outbox`/`notification_log` | (opsional) penelusuran pesan terkirim dan pesan brief per hari | M3 |
| `calendar_accounts` | akun Google terhubung (referensi ke rahasia, scope, status) | M4 |
| `calendar_aliases` | alias → ID kalender, `accessRole`, warna | M5 |
| `event_links` | pemetaan `Item` ↔ ID event Google, `etag`, `syncToken` | M5 |
| `contacts` | alias kontak → surel | M6 |
| `attendance_audit` | audit upaya presensi | M7 (bersyarat) |
| `agent_audit` | audit pemanggilan tool agen | M9 |

**Aturan migrasi.** Forward-only; satu file per perubahan; tiap migrasi diuji pada DB berisi data nyata
(fixture) di tes integrasi; cadangan otomatis sebelum menerapkan migrasi.

---

## 12. Konfigurasi, rahasia, dan deployment

### 12.1 Konfigurasi (environment)

Prefix berubah dari `UBOT_` menjadi `HEED_` (MIG-1). Daftar lengkap ada di Lampiran A. Prinsip:
env hanya untuk bootstrap dan hal yang jarang berubah; pengaturan yang sering diubah pengguna ada di DB (`/pengaturan`).

### 12.2 Rahasia

| Nama rahasia | Isi | Cara set | Milestone |
|---|---|---|---|
| `brone_ical_url` | URL ekspor kalender Brone (membawa token) | `heed secret set brone_ical_url` | M2 ✅ |
| `google_oauth_client` | client ID/secret milik pengguna | `heed secret set …` | M4 |
| `google_refresh_token` | refresh token | otomatis setelah otorisasi | M4 |
| `moodle_ws_token` | token web service Moodle | CLI | M7 (opsional) |
| `siam_credentials` | **opsional**, hanya jika Tingkat B/C disetujui | CLI + peringatan | M7 (bersyarat) |
| `llm_api_key` | kunci penyedia LLM | CLI | M9 |

Kunci enkripsi (`HEED_ENCRYPTION_KEY`) **tidak** ada di DB. Kehilangan kunci = semua rahasia tidak dapat dipulihkan;
dokumentasi WAJIB menekankan cadangan kunci terpisah dari cadangan DB.

### 12.3 Deployment

- **Utama:** `docker compose up -d` dengan image distroless, filesystem read-only, volume bernama.
- **Tanpa Docker:** binary + `.env` + unit systemd contoh.
- **Dua instance di satu server (kasus pemilik repo):** dua direktori/`env` terpisah dan dua proyek Compose
  (`docker compose -p heed-a …`, `-p heed-b …`), masing-masing dengan bot Discord, channel, volume, dan kunci sendiri.

```yaml
# Contoh ringkas: dua instance, terisolasi total
# heed-a/.env  → bot A, channel A, kunci A     (volume: heed-a_data)
# heed-b/.env  → bot B, channel B, kunci B     (volume: heed-b_data)
# Jalankan:  (cd heed-a && docker compose -p heed-a up -d)
#            (cd heed-b && docker compose -p heed-b up -d)
```

- **Pembaruan:** `docker compose pull && docker compose up -d`; migrasi otomatis dengan cadangan.
- **Cadangan:** `heed backup` + salinan kunci terpisah; pulihkan dengan mengganti file DB saat bot berhenti.

---

## 13. Keamanan dan privasi

### 13.1 Aset dan batas kepercayaan

Aset: token bot Discord, URL iCal Brone (token), refresh token Google, (opsional) kredensial SIAM/Moodle,
database tugas/jadwal, kunci enkripsi. Batas kepercayaan: server pengguna ↔ Discord/Brone/Google/LLM; pengguna ↔ anggota lain di server Discord.

### 13.2 Model ancaman (ringkas)

| # | Ancaman | Dampak | Mitigasi |
|---|---|---|---|
| T1 | Token bot Discord bocor | Pihak lain mengendalikan bot | Env hanya di server; `.gitignore`/secret scanning; panduan rotasi; guard channel+user tetap membatasi aksi |
| T2 | URL iCal Brone bocor | Pembaca tugas | Disimpan terenkripsi; dibuang dari error/log; dapat dirotasi di Brone dengan "reset token"; hanya baca |
| T3 | Database dicuri | Metadata tugas bocor; rahasia terenkripsi | AES-GCM; kunci terpisah dari DB; izin file ketat |
| T4 | Kunci enkripsi bocor + DB bocor | Semua rahasia terbuka | Kunci tidak di volume yang sama dengan cadangan; panduan rotasi (`heed secret rekey`, Could) |
| T5 | Anggota lain di server Discord menekan tombol/perintah | Aksi tak sah | `Authorized(cfg, channelID, userID)`; validasi di server; channel privat |
| T6 | Konten Brone/surel berisi mention massal atau markdown jahat | Spam/penyesatan | Sanitasi + `AllowedMentions` terbatas (NFR-SEC-06) |
| T7 | Prompt injection lewat judul tugas/surel (M9) | Agen melakukan aksi tak diinginkan | Tool tier, konfirmasi manusia, konten sebagai data, tool presensi terlarang (FR-AGT-02/03) |
| T8 | Penyalahgunaan presensi (oleh pengguna atau pihak ketiga yang menguasai bot) | Pelanggaran akademik | Konfirmasi per sesi, tanpa otomatis, audit, tidak terpapar ke agen, kredensial SIAM opt-in |
| T9 | SSRF lewat URL sumber yang dapat dikonfigurasi | Akses jaringan internal | https-only, allowlist host default, tolak alamat privat/loopback pada resolusi |
| T10 | Rantai pasok dependensi | Kode berbahaya | `go.sum`, govulncheck, pembaruan terkontrol, SBOM, image minimal |
| T11 | Penguncian akun SIAM karena login berulang | Pengguna terkunci | Berhenti setelah N gagal (FR-SIAM-09), tanpa retry agresif |
| T12 | Redirect berbahaya/ukuran respons besar dari sumber | DoS/kebocoran | Batas 5 MiB, batas redirect, timeout, tipe konten diperiksa |

### 13.3 Praktik pengembangan aman

Review wajib untuk setiap kode yang menyentuh rahasia/jaringan; test "no-leak"; tidak ada `fmt.Println` rahasia; error dibungkus tanpa menyertakan URL/token;
pemindaian rahasia di CI; kebijakan pelaporan kerentanan (`SECURITY.md`) sebelum rilis publik.

---

## 14. Strategi pengujian dan kualitas

| Lapisan | Pendekatan | Alat |
|---|---|---|
| Unit murni | Tabel test untuk `reminder`, `planSync`, `present`, `config`, `ical`, `secrets`; `Clock` palsu | `go test -race` |
| Properti/fuzz | Parser iCal, parser durasi/offset/jam tenang, parser tanggal `/todo` | `go test -fuzz` |
| Use case | `app` dengan store memori + Notifier palsu; skenario multi-langkah (sinkron → pengingat → snooze → ubah tenggat) | `go test` |
| Kontrak adapter | Test kontrak bersama untuk `ItemRepository`/`ReminderLog` yang dijalankan terhadap `memory` **dan** `sqlite` | build tag `integration` |
| Adapter Discord | Test guard/komponen; uji pada server Discord sungguhan (staging) sebelum rilis | manual terpandu + checklist |
| Sumber Brone | Fixture ekspor nyata (dianonimkan) dan `httptest` untuk gagal/redirect/ukuran | `go test` |
| Mutasi | Verifikasi test benar-benar menangkap regresi pada aturan pengingat (mis. rollback konteks) | manual/`go-mutesting` |
| Keamanan | Test no-leak, test guard, govulncheck, secret scanning | CI |
| Penerimaan (E2E) | Skrip checklist `docs/first-run.md` pada instance staging | manual terpandu |
| Performa | Benchmark `Evaluate` dengan 10.000 item; ukur memori idle | `go test -bench` |

**Definition of Done** setiap fitur: requirement ber-ID terpetakan ke test; `make check` hijau; dokumentasi dan (bila perlu) ADR diperbarui;
tidak ada rahasia di log (test); diuji pada instance nyata untuk adapter eksternal; changelog diperbarui.

**Catatan jujur baseline:** adapter Discord, SQLite, dan alur Docker belum pernah dijalankan di lingkungan nyata; M0 mewajibkan itu sebelum menambah fitur.

---

## 15. Roadmap dan kriteria selesai

| Milestone | Isi | Kriteria selesai (exit criteria) |
|---|---|---|
| **M0 — Validasi & penamaan** *(baru, wajib dahulu)* | Ganti nama ke Heed (MIG-1..3); `make tidy && make check && make integration`; jalankan `docs/first-run.md` di server Discord nyata; validasi ekspor Brone nyata (suffix judul seperti "is due", `Course` dari `CATEGORIES`, zona waktu); keputusan lisensi (D-1) | Semua test hijau termasuk integrasi; instance nyata mengirim pengingat nyata; temuan format Brone terdokumentasi dan parser disesuaikan; `LICENSE` ada |
| **M1 — Kerangka** ✅ | Config, SQLite, bot Discord, guard, Docker, CI | (baseline) |
| **M2 — Brone + pengingat** ✅ | iCal, mesin pengingat, tombol | (baseline; divalidasi di M0) |
| **M3 — Brief & pengaturan** | Brief pagi, `/pengaturan`, `/sinkron`, `/brief`, `/bantuan`, `sync_runs`, peringatan kegagalan sinkron (FR-OPS-01), deteksi perubahan tenggat (FR-BRONE-08). `/todo` (S) boleh dikerjakan setelah M3 | US-05, US-06, US-12 lulus; pengaturan DB menimpa env; ADR 0008 selesai |
| **M4 — Calendar: auth + baca + tambah** | OAuth headless, `/kalender daftar`, `/kalender tambah` dengan konfirmasi | Event dibuat dari Discord tampil di Google; token bertahan > 7 hari (consent Production) |
| **M5 — Calendar: edit/hapus, multi-kalender, sinkron** | CRUD penuh, alias, `accessRole`, sinkron inkremental, pengingat event | Event berulang ditangani; kalender read-only ditolak dengan jelas |
| **M6 — Undangan & RSVP** | Kontak beralias, undangan, RSVP, dua model berbagi | Alur undang→terima→status tampil end-to-end |
| **M7 — Moodle token & SIAM** *(bersyarat)* | Spike S-1/S-2/S-3 → keputusan; Tingkat A pasti; B/C hanya jika disetujui; `/jadwal` | ADR 0006 selesai; invarian FR-SIAM-03/04 terbukti oleh test; fitur dimatikan secara default |
| **M8 — Hardening & rilis 1.0** | `doctor`, `backup`, `healthcheck`, allowlist host, SBOM/penandatanganan, multi-arch, dokumentasi lengkap, `SECURITY.md`, `CHANGELOG`, audit keamanan sendiri | Semua NFR terpenuhi atau pengecualian tercatat; 3 pengguna non-pengembang berhasil memasang ≤ 30 menit |
| **M9 — API, `/ask`, MCP** | Webhook/API lokal, port LLM, agen dengan tool tier, MCP opsional | FR-AGT-01..04 lulus; uji injeksi prompt; tool ubah wajib konfirmasi |
| **M10 — Gmail & pasca-1.0** | Gmail baca-saja berbasis aturan; backlog §7.12 | Sesuai §7.10 |

> **Sinkronisasi dokumen.** `docs/roadmap.md` yang ada menomori M1–M9 tanpa M0 dan tanpa Gmail; setelah PRD ini
> disetujui, roadmap tersebut WAJIB disesuaikan atau diganti dengan tautan ke §15.

---

## 16. Risiko dan mitigasi

| # | Risiko | Kemungkinan | Dampak | Mitigasi |
|---|---|---|---|---|
| R1 | Format ekspor iCal Brone berbeda dari asumsi parser | Sedang | Tinggi | M0: validasi dengan ekspor nyata; fixture; parser toleran; test regresi |
| R2 | Brone tidak menyediakan "Ekspor kalender" atau token dimatikan | Rendah–Sedang | Tinggi | Cek di M0; rencana cadangan: token web service Moodle (jika diaktifkan) atau impor manual |
| R3 | SIAM memakai captcha/tidak ada API; scraping rapuh atau dilarang | Tinggi | Tinggi untuk fitur presensi | Tingkat A sebagai nilai dasar; spike dahulu; fitur B/C bersyarat dan dimatikan default |
| R4 | Presensi sebenarnya di sistem lain (SIADO/Gapura Apps), bukan SIAM | Sedang | Tinggi | Spike S-1 memetakan; adapter di balik port `Attendance` |
| R5 | Pelanggaran ketentuan kampus atau etika akademik | Sedang | Tinggi | Invarian FR-SIAM-03/04, opt-in, dokumentasi risiko, hanya untuk pemilik akun |
| R6 | Adapter Discord belum teruji dengan `discordgo` asli | Sedang | Sedang | M0 wajib; test integrasi; staging |
| R7 | Kebijakan verifikasi OAuth Google untuk scope sensitif/terbatas | Sedang | Sedang | Klien OAuth milik pengguna (mode Production tidak terverifikasi, batas pengguna kecil, cukup untuk self-host); verifikasi ulang kebijakan saat M4/M10 |
| R8 | Refresh token Google kedaluwarsa (mode Testing) | Tinggi bila salah konfigurasi | Sedang | Dokumentasi + `doctor` memeriksa status consent |
| R9 | Rate limit / perubahan API Discord | Rendah | Sedang | Retry berjitter, pin versi, pantau changelog |
| R10 | Kehilangan kunci enkripsi | Rendah | Tinggi | Dokumentasi menonjol; `doctor` mengingatkan; perintah cadangan kunci |
| R11 | Adopsi rendah atau beban dukungan oleh pemilik | Sedang | Rendah–Sedang | Dokumentasi baik, `doctor`, isu template, cakupan sengaja kecil |
| R12 | Pengguna lain menyalahgunakan layanan hosted tiruan yang mengumpulkan token mahasiswa | Rendah | Sedang | README menegaskan "jalankan sendiri, jangan serahkan token ke pihak lain"; tidak menyediakan layanan hosted resmi |
| R13 | Prompt injection pada fase agen | Sedang | Sedang–Tinggi | Tool tier, konfirmasi, konten sebagai data (FR-AGT-02/03) |
| R14 | Bentrok nama/merek (Heed) di GitHub/Docker/Discord | Rendah–Sedang | Rendah | Cek ketersediaan sebelum M0 selesai (D-2) |

---

## 17. Keputusan terbuka

| ID | Pertanyaan | Opsi | Rekomendasi | Batas waktu |
|---|---|---|---|---|
| **D-1** | Lisensi | MIT / Apache-2.0 / AGPL-3.0 | MIT (adopsi terluas, dependensi BSD kompatibel); AGPL bila ingin mencegah fork hosted tertutup. Keputusan WAJIB sebelum repo publik | M0 |
| **D-2** | Ketersediaan nama "Heed" (GitHub, ghcr/Docker Hub, nama aplikasi Discord) | — | Periksa dan amankan nama sebelum rilis publik | M0 |
| **D-3** | Pola berbagi kalender default | Kalender bersama / undangan / keduanya | Dukung keduanya (FR-CAL-10); default mengikuti alias yang dipilih | M5 |
| **D-4** | Kredensial SIAM | Tanpa (hanya Tingkat A) / password di vault / cookie sesi | Tentukan dari Spike S-1; default Tingkat A | M7 |
| **D-5** | Aturan sinkron untuk item `done` yang tenggatnya berubah | Tetap selesai / buka kembali + beri tahu | Buka kembali hanya bila tenggat dimajukan lebih dari X jam dan pengguna diberi tahu; tulis di ADR 0008 | M3 |
| **D-6** | Alur OAuth headless | Device flow / salin-tempel kode / loopback sementara | Evaluasi di M4 (device flow untuk scope Calendar mungkin dibatasi; siapkan alternatif) | M4 |
| **D-7** | Penyedia LLM default untuk `/ask` | Hosted / lokal (Ollama) / pluggable | Pluggable; tanpa default yang mengirim data tanpa persetujuan | M9 |
| **D-8** | Dukungan bahasa Inggris UI | Ya/Tidak | Pasca-1.0; struktur siap | pasca-1.0 |

### Spike riset wajib sebelum implementasi

| ID | Pertanyaan yang dijawab | Keluaran |
|---|---|---|
| **S-1** | Di mana presensi UB sebenarnya terjadi (SIAM, SIADO, Gapura Apps)? Apakah ada captcha/OTP? Apakah otomasi diizinkan ketentuan kampus? Bagaimana autentikasi bekerja (cookie sesi, token)? | Dokumen temuan + ADR 0006 yang menetapkan tingkat A/B/C yang boleh dibangun |
| **S-2** | Apakah Brone mengaktifkan web service Moodle (token mobile)? Data apa yang bisa dibaca (status pengumpulan, nilai, pengumuman)? | Keputusan FR-BRONE-09/10 |
| **S-3** | Apakah ada ekspor jadwal kuliah yang aman (iCal/PDF/halaman) untuk Tingkat A dan `/jadwal`? | Sumber data jadwal |
| **S-4** | Format ekspor kalender Brone nyata (judul, kategori, zona, event all-day, pembatalan) | Fixture + penyesuaian parser (M0) |

---

## 18. Aspek hukum dan etika

> Bukan nasihat hukum; pemilik proyek sebaiknya berkonsultasi bila ada keraguan.

- **Non-afiliasi.** Heed adalah proyek independen. Nama dan logo UB, SIAM, Brone, dll. milik pihak masing-masing; Heed tidak memakai logo UB dan tidak mengklaim dukungan resmi. Pernyataan ini wajib ada di README.
- **Ketentuan layanan.** Pengguna bertanggung jawab memastikan penggunaan Heed (terutama akses otomatis ke SIAM dan fitur presensi) sesuai aturan kampus dan fakultasnya. Dokumentasi wajib memuat peringatan jelas.
- **Integritas akademik.** Heed tidak mengerjakan atau mengumpulkan tugas dan tidak memalsukan kehadiran. Presensi hanya diteruskan atas konfirmasi pemilik untuk sesi yang benar-benar ia ikuti (FR-SIAM-03).
- **Data pribadi.** Karena *self-hosted*, pengguna adalah pengendali datanya sendiri; Heed tidak mengumpulkan data pihak ketiga. Tetap, praktik minimisasi data dan hak hapus/ekspor diterapkan (NFR-PRIV) sebagai praktik baik sejalan dengan semangat UU Pelindungan Data Pribadi (UU No. 27 Tahun 2022). Bila Heed dipakai untuk pasangan/teman, masing-masing menjalankan instance sendiri sehingga tiap orang mengendalikan datanya sendiri.
- **Kebijakan platform.** Mematuhi Ketentuan Layanan Discord dan Google (kebijakan data pengguna API, batas OAuth). Tidak ada penyalahgunaan API, scraping masif, atau pembaruan terlalu sering.
- **Lisensi dependensi.** Pastikan kompatibilitas (discordgo dan `modernc.org/sqlite` berlisensi BSD-style); catat di `NOTICE`/daftar pihak ketiga sebelum rilis.

---

## 19. Lampiran

### Lampiran A — Variabel environment (acuan)

| Variabel | Wajib | Default | Keterangan |
|---|---|---|---|
| `HEED_ENCRYPTION_KEY` | Ya | — | Kunci AES-256 base64; buat dengan `heed keygen` |
| `HEED_DISCORD_TOKEN` | Ya | — | Token bot |
| `HEED_DISCORD_CHANNEL_ID` | Ya | — | Satu-satunya channel yang dilayani |
| `HEED_DISCORD_OWNER_ID` | Disarankan | — | Jika diisi: hanya pemilik dilayani + mention pengingat |
| `HEED_DISCORD_GUILD_ID` | Disarankan | — | Registrasi perintah per-guild (seketika) |
| `HEED_TIMEZONE` | Tidak | `Asia/Jakarta` | Zona waktu IANA |
| `HEED_REMINDER_OFFSETS` | Tidak | `3d,1d,3h` | Satuan `d`, `h`, `m` |
| `HEED_QUIET_HOURS` | Tidak | `23:00-06:00` | `off` untuk mematikan |
| `HEED_QUIET_URGENT_WITHIN` | Tidak | `2h` | Tenggat lebih dekat tetap diingatkan |
| `HEED_SYNC_INTERVAL` | Tidak | `20m` | Minimum `5m` |
| `HEED_REMINDER_INTERVAL` | Tidak | `1m` | Frekuensi evaluasi pengingat |
| `HEED_LOG_LEVEL` | Tidak | `info` | |
| `HEED_LOG_FORMAT` | Tidak | `text` | `text` atau `json` |
| `HEED_DATA_DIR` | Tidak | `./data` (`/data` di Docker) | Lokasi DB |
| `HEED_BRONE_ICAL_URL` | Tidak | — | Cadangan; lebih aman lewat `heed secret set brone_ical_url` |

Variabel baru yang direncanakan: `HEED_BRIEF_TIME`, `HEED_BRONE_HOST_ALLOWLIST`, `HEED_FAILURE_NOTIFY_AFTER`,
`HEED_GOOGLE_*` (M4), `HEED_API_ADDR`/`HEED_API_TOKEN` (M9), `HEED_LLM_*` (M9).

### Lampiran B — Daftar perintah CLI

| Perintah | Fungsi | Status |
|---|---|---|
| `heed serve` | Jalankan bot + penjadwal | ✅ |
| `heed sync [--check]` | Sinkron sekali | ✅ |
| `heed secret set\|list\|delete <nama>` | Kelola rahasia (nilai dari stdin) | ✅ |
| `heed keygen` | Buat kunci enkripsi | ✅ |
| `heed version` | Versi | ✅ |
| `heed doctor` | Diagnosis | ⬜ M8 |
| `heed backup <file>` | Cadangan DB | ⬜ M8 |
| `heed healthcheck` | Untuk Docker HEALTHCHECK | ⬜ M8 |
| `heed export` / `heed purge` | Ekspor / hapus data | ⬜ M8 |
| `heed secret rekey` | Rotasi kunci | ⬜ (Could) |

### Lampiran C — Contoh kartu pengingat (acuan UX)

```
⏰  Laporan Praktikum 3 — tenggat 2 hari lagi
Mata Kuliah : Basis Data
Tenggat     : Jumat, 22 Nov 2026 23:59 WIB  (dalam 2 hari 5 jam)
Tautan      : (Brone)
[ ✅ Selesai ] [ ⏰ Tunda 1 jam ] [ ⏰ Tunda 3 jam ] [ 🙈 Abaikan ]
```

Warna kartu mengikuti urgensi (mis. netral → kuning → merah). Teks tidak memuat token/URL berisi rahasia
(tautan ke Brone adalah URL halaman tugas, bukan URL ekspor).

### Lampiran D — Glosarium

| Istilah | Arti |
|---|---|
| **Brone** | E-learning UB berbasis Moodle (brone.ub.ac.id) |
| **SIAM** | Sistem Informasi Akademik Mahasiswa UB (siam.ub.ac.id) |
| **Presensi** | Absensi kehadiran kuliah |
| **iCal / ICS** | Format kalender RFC 5545 |
| **Offset** | Selisih waktu sebelum tenggat saat pengingat dikirim |
| **Jam tenang** | Rentang waktu pengingat ditunda |
| **Snooze / Tunda** | Menunda pengingat sampai waktu tertentu |
| **Instance** | Satu proses Heed lengkap (bot, DB, kunci) milik satu orang |
| **Port / Adapter** | Antarmuka inti / implementasinya untuk sistem eksternal |
| **Vault** | Penyimpanan rahasia terenkripsi di DB |
| **ADR** | Architecture Decision Record |
| **Tool tier** | Tingkat izin tool agen (baca / ubah-dengan-konfirmasi / terlarang) |
| **MCP** | Model Context Protocol, standar mengekspos tool ke agen AI |

### Lampiran E — Riwayat revisi

| Versi | Tanggal | Perubahan |
|---|---|---|
| 0.1 | 2026-11-20 | Draf awal: konsolidasi keputusan desain M1–M2, penamaan Heed, rencana M0–M10 |
