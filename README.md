# Heed

Asisten akademik pribadi untuk mahasiswa Universitas Brawijaya, hidup di Discord.
Self-host, satu instance untuk satu orang, tanpa menyimpan password siapa pun.

> Proyek independen, tidak berafiliasi dengan Universitas Brawijaya.

**Status: v0.1 (kerangka + pengingat deadline Brone).** Lihat [roadmap](docs/roadmap.md).

## Yang sudah bisa

- Mengambil tugas dan deadline dari **Brone** lewat URL ekspor kalender Moodle (tanpa password).
- **Pengingat bertingkat** sebelum tenggat (default 3 hari, 1 hari, 3 jam) dengan tombol
  ✅ Selesai · ⏰ Tunda 1/3 jam · 🙈 Abaikan.
- Jam tenang (default 23.00-06.00); tenggat yang sudah dekat tetap diingatkan.
- Slash command: `/tugas [rentang]`, `/status`, `/ping`.
- Kredensial disimpan **terenkripsi** (AES-256-GCM); kunci hanya ada di environment.

Belum ada: presensi SIAM, Google Calendar, `/ask`. Semuanya ada di [roadmap](docs/roadmap.md).

## Cara kerja singkat

```
Brone (iCal)  ──►  sinkronisasi tiap ~20 menit  ──►  SQLite
                                                        │
                      pengingat dicek tiap menit  ◄─────┘
                                │
                         Discord (channel privatmu)
```

Arsitektur lengkap: [docs/architecture.md](docs/architecture.md).

## Memulai

### 1. Buat bot Discord

1. Buka <https://discord.com/developers/applications> → **New Application**.
2. Menu **Bot** → **Reset Token** → salin tokennya (ini rahasia).
   Tidak perlu mengaktifkan Privileged Gateway Intents apa pun.
3. Menu **OAuth2** → undang bot ke servermu dengan URL ini (ganti `APP_ID` dengan *Application ID*):

   ```
   https://discord.com/oauth2/authorize?client_id=APP_ID&scope=bot%20applications.commands&permissions=19456
   ```

   Izin `19456` = View Channel + Send Messages + Embed Links.
4. Buat **channel privat** hanya untukmu dan bot. Satu bot melayani satu channel.
5. Di Discord aktifkan *Settings → Advanced → Developer Mode*, lalu klik kanan untuk menyalin
   ID **channel**, **server**, dan **akunmu**.

> Dua orang ingin memakai? Jalankan **dua instance** (dua bot Discord, dua `.env`, dua volume).
> Tidak ada data yang dibagi, jadi tidak perlu pengecekan pengguna di dalam kode.

### 2. Ambil URL kalender Brone

Di Brone: **Kalender → Ekspor kalender** (nama menu bisa sedikit berbeda).
Pilih *Semua acara* dan rentang waktu *Terbaru dan 60 hari ke depan*, lalu **Dapatkan URL kalender**
dan salin. URL itu berisi token pribadi, **perlakukan seperti password**: siapa pun yang
memilikinya bisa membaca kalendermu. Kamu bisa mencabutnya kapan saja dengan membuat URL baru.

### 3. Konfigurasi

```bash
cp .env.example .env
docker compose build                  # pertama kali: mengunduh dependensi (tidak perlu Go di komputermu)
docker compose run --rm heed keygen   # salin hasilnya ke HEED_ENCRYPTION_KEY di .env
# isi juga HEED_DISCORD_TOKEN, HEED_DISCORD_CHANNEL_ID, HEED_DISCORD_OWNER_ID, HEED_DISCORD_GUILD_ID
```

Simpan URL kalender sebagai secret terenkripsi. Memakai pipe supaya tidak terlihat di layar
dan tidak masuk riwayat shell:

```bash
read -rs URL && printf %s "$URL" | docker compose run --rm -T heed secret set brone_ical_url
```

Uji dulu tanpa menyimpan apa pun:

```bash
docker compose run --rm heed sync --check
```

### 4. Jalankan

```bash
docker compose up -d --build
docker compose logs -f
```

Tanpa Docker (butuh Go 1.26+):

```bash
make tidy && make build && make run
```

Saat pertama berjalan, semua tugas yang sudah masuk jendela pengingat akan mendapat **satu**
pesan (offset paling mendesak), jadi wajar kalau beberapa pesan muncul sekaligus.

## Perintah

| Perintah | Fungsi |
|---|---|
| `/tugas [rentang]` | Daftar tugas: 7 hari (default), 30 hari, atau semua |
| `/status` | Versi, status sinkronisasi terakhir, jumlah tugas terbuka |
| `/ping` | Cek bot hidup |
| `heed serve` | Jalankan bot |
| `heed sync [--check]` | Sinkronisasi sekali / hanya uji |
| `heed secret set\|list\|delete` | Kelola secret terenkripsi |
| `heed keygen` | Buat kunci enkripsi baru |

## Konfigurasi

Semua lewat environment variable; daftar lengkap dan penjelasannya ada di [.env.example](.env.example).

## Keamanan

- Password UB **tidak** dipakai di versi ini. URL kalender Brone adalah satu-satunya kredensial,
  disimpan terenkripsi, tidak pernah ditulis ke log atau pesan error.
- Jangan pernah mengirim password atau token lewat chat Discord.
- Bot hanya melayani satu channel (dan satu pemilik bila `HEED_DISCORD_OWNER_ID` diisi).
- Container berjalan sebagai non-root, filesystem read-only, tanpa capability tambahan.
- Jangan commit `.env` atau folder `data/`.

## Pemecahan masalah

| Gejala | Penyebab umum |
|---|---|
| `/status` menampilkan ❌ Brone | URL kalender salah, atau token sudah dibuat ulang. Ambil URL baru lalu `secret set` lagi. |
| `did not return a calendar` | URL mengarah ke halaman login, bukan ke file kalender. |
| Slash command tidak muncul | Isi `HEED_DISCORD_GUILD_ID` (instan). Tanpa itu, pendaftaran global bisa lama. |
| `Bot ini hanya melayani channel...` | Perintah dijalankan di channel/akun yang tidak cocok dengan konfigurasi. |
| Pengingat tidak datang | Cek jam tenang dan zona waktu; jalankan `/status`. |

## Pengembangan

```bash
make tidy          # pertama kali: unduh dependensi, lalu commit go.mod dan go.sum
make check         # gofmt + vet + test -race (sama dengan CI)
make integration   # test SQLite sungguhan
```

`go.mod` dan `go.sum` sengaja belum berisi dependensi; `make tidy` yang mengisinya.
Commit keduanya supaya build reproduksibel dan CI (yang menolak go.mod tidak rapi) lolos.

Struktur dan aturan dependensi dijelaskan di [docs/architecture.md](docs/architecture.md);
keputusan desain ada di [docs/adr](docs/adr). Inti aplikasi hanya memakai standard library;
satu-satunya dependensi eksternal adalah `discordgo` dan driver SQLite `modernc.org/sqlite`
(pure Go, tanpa CGO).

## Lisensi

Belum dipilih. Tambahkan berkas `LICENSE` sebelum repositori dipublikasikan.
