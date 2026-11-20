# Arsitektur

ubot memakai arsitektur **heksagonal** (ports and adapters). Aturan utamanya satu:
**dependensi hanya menunjuk ke dalam.** Inti tidak tahu Discord, SQL, atau HTTP ada.

```mermaid
flowchart LR
  subgraph Adapters[Adapter - dunia luar]
    D[adapters/discord]
    B[source/brone]
    S[store/sqlite]
    M[store/memory]
  end
  subgraph Core[Inti]
    APP[app<br/>Syncer, Reminders, Tasks, Health]
    R[reminder<br/>mesin murni]
    P[ports<br/>interface]
    DOM[domain]
  end
  CMD[cmd/ubot<br/>composition root]

  CMD --> D & B & S & APP
  D --> APP
  D --> PR[present]
  APP --> P
  APP --> R
  B -.implements.-> P
  S -.implements.-> P
  M -.implements.-> P
  R --> DOM
  P --> DOM
  PR --> R
```

## Peta paket

| Paket | Peran | Dependensi eksternal |
|---|---|---|
| `domain` | Tipe bisnis: `Item`, `Status`, `Source` | tidak ada |
| `reminder` | **Mesin pengingat murni**: input data, output keputusan | tidak ada |
| `ports` | Interface ke dunia luar: `Source`, `ItemRepository`, `ReminderLog`, `Notifier` | tidak ada |
| `app` | Use case: `Syncer`, `Reminders`, `Tasks`, `Health` | tidak ada |
| `present` | Format teks Indonesia (durasi, tenggat, daftar) tanpa tipe Discord | tidak ada |
| `config` | Konfigurasi dari environment, divalidasi sekaligus | tidak ada |
| `secrets` | Enkripsi AES-256-GCM dan `Vault` | tidak ada |
| `ical` | Parser iCalendar (subset yang dipakai Moodle) | tidak ada |
| `scheduler` | Pekerjaan periodik dengan jitter, tahan error dan panic | tidak ada |
| `source/brone` | Adapter: URL ekspor kalender Moodle → `domain.Item` | tidak ada |
| `store/sqlite` | Adapter: SQLite lewat `database/sql` + migrasi tertanam | driver `modernc.org/sqlite` (di `cmd`) |
| `store/memory` | Adapter untuk test | tidak ada |
| `adapters/discord` | Adapter: slash command, tombol, notifikasi | `discordgo` |
| `cmd/ubot` | Composition root dan CLI | — |

Hanya dua paket yang menyentuh pustaka pihak ketiga, dan keduanya adapter.
Mengganti Discord dengan Telegram berarti menulis satu adapter baru yang memenuhi `ports.Notifier`
dan memanggil `app.Tasks`; inti tidak berubah.

## Alur utama

**Sinkronisasi** (`app.Syncer`, tiap ~20 menit dengan jitter)

1. `Source.Fetch` mengambil snapshot lengkap dari Brone.
2. `planSync` (fungsi murni) membandingkannya dengan database menjadi sebuah `ChangeSet`.
3. `ItemRepository.Apply` menjalankannya dalam satu transaksi.

Aturan rekonsiliasi: item baru disimpan; item berubah diperbarui; **tenggat berubah mengaktifkan
ulang pengingat**; item terbuka yang hilang dari feed *yang tidak kosong* ditandai `removed`;
feed kosong tidak pernah dianggap "semua tugas dihapus"; item yang kamu tandai selesai atau abaikan
tidak disentuh.

**Pengingat** (`app.Reminders.Tick`, tiap menit)

1. Ambil item terbuka dan riwayat pengingat yang sudah terkirim.
2. `reminder.Evaluate` memutuskan apa yang jatuh tempo (lihat aturan di bawah).
3. Untuk tiap keputusan: **catat → kirim → rollback bila gagal.** Kegagalan Discord berarti dicoba
   lagi di tick berikutnya; kegagalan database tidak pernah membuat pengingat terkirim berulang.

**Tombol** → `Bot.handleComponent` → `app.Tasks` (`Complete`, `Dismiss`, `Snooze`) → pesan asli
diperbarui dan tombolnya dihapus agar tidak bisa ditekan dua kali.

## Aturan mesin pengingat

- Hanya item `open`, belum lewat tenggat, dan tidak sedang ditunda.
- Tiap offset (mis. 3d/1d/3h) berbunyi paling banyak sekali per item.
- Bila beberapa offset terlewat sekaligus (bot mati, item baru ditemukan), **hanya satu** pesan
  yang dikirim, untuk offset paling mendesak; semuanya ditandai selesai.
- Jam tenang menunda pengingat, kecuali tenggat lebih dekat dari `UBOT_QUIET_URGENT_WITHIN`.
  Pengingat yang ditunda tidak hilang.
- Penundaan yang berakhir menghasilkan pesan "penundaan selesai" bila tidak ada hal lain yang jatuh tempo.
- Penundaan tidak pernah melewati tenggat (dipotong menjadi tenggat - 5 menit).

## Strategi pengujian

| Lapisan | Cara |
|---|---|
| `reminder`, `present`, `config`, `secrets` | Unit test tabel, tanpa I/O |
| `ical`, `source/brone` | Fixture sintetis; `httptest` TLS; ada test bahwa **token tidak pernah bocor** ke error |
| `app` | `store/memory` + sumber dan notifier palsu + `clock.Fake` |
| `store/sqlite` | Test integrasi dengan build tag `integration` (driver sungguhan, di CI) |
| `adapters/discord` | Bagian murni (otorisasi, custom ID, definisi command) |

## Titik perluasan

- **Sumber data baru** (SIAM, Google Calendar): implementasikan `ports.Source` (atau antarmuka
  baru bila bentuk datanya berbeda) dan daftarkan di `cmd/ubot/runtime.go`.
- **Platform chat baru**: adapter baru yang memanggil `app.Tasks` dan memenuhi `ports.Notifier`.
- **Agen `/ask`**: lihat [agent.md](agent.md). Use case di `app` sudah menjadi pintu masuk tunggal.
- **Integrasi eksternal (mis. n8n)**: lihat [ADR 0003](adr/0003-go-core-n8n-optional.md).
