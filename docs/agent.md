# Perluasan: agen `/ask`

Jawaban singkat: **bisa, di repositori yang sama, tanpa mengubah inti.** Arsitektur ini sengaja
membuat use case di `internal/app` menjadi satu-satunya pintu masuk, jadi agen hanyalah adapter
masuk lain di samping Discord.

```
Discord /ask ─► agent (loop LLM) ─► registry tool ─► app.Tasks / app.Calendar / ...
                    │                    │
                    └─ llm.Client        └─ tiap tool = skema JSON + pemanggil use case
```

## Paket yang akan ditambahkan

| Paket | Peran |
|---|---|
| `internal/llm` | Port `Client` (kirim pesan + definisi tool, terima teks atau pemanggilan tool). Implementasi: Anthropic, OpenAI-kompatibel, Ollama. |
| `internal/agent` | Loop: kirim → jalankan tool → kirim hasil → selesai. Batas langkah, batas token, batas waktu. |
| `internal/agent/tools` | Registry. Tiap tool membungkus satu use case: `list_tasks`, `complete_task`, `snooze_task`, nanti `create_event` dst. |
| `adapters/discord` | Handler `/ask` dan tombol konfirmasi; sudah ada pola tombolnya. |

Tidak ada yang di `domain`, `reminder`, atau `app` yang perlu berubah. Fitur dinyalakan oleh
konfigurasi (`UBOT_AGENT_ENABLED`, kunci API di `ubot secret`), dan mati secara default.

## Aturan keselamatan (bagian yang paling penting)

- **Tiga tingkat izin per tool:** *baca* (langsung), *ubah* (selalu butuh konfirmasi lewat tombol,
  memakai mekanisme yang sama dengan tombol pengingat), *terlarang* (tidak pernah tersedia).
- **Presensi tidak pernah menjadi tool otonom.** Aksi itu selalu berasal dari tombol yang kamu tekan.
- **Isi dari luar adalah data, bukan perintah.** Judul tugas, deskripsi, dan (nanti) email dibungkus
  dan diberi label sebagai tidak tepercaya sebelum masuk prompt, karena bisa memuat instruksi
  tersembunyi (prompt injection). Tool tidak boleh mengirim data keluar (tanpa tool `send_email`
  atau `http_get` bebas).
- Semua pemanggilan tool dicatat ke log dengan argumennya (tanpa secret).

## Dibanding OpenClaw atau Hermes

Itu agen serba guna (shell, browser, memori jangka panjang). Yang kita bangun adalah agen
**sempit dan terbatas** untuk domain akademik dan kalender, dengan daftar tool yang kita tulis
sendiri. Lebih aman dan lebih mudah diuji; kurang fleksibel, dan itu disengaja.

## Opsi tambahan: ubot sebagai server MCP

Karena use case sudah berupa fungsi bertipe, ubot bisa membuka mereka sebagai server
**MCP** (Model Context Protocol). Pengguna yang sudah punya agen (Claude Desktop, OpenClaw, dst.)
lalu bisa memakai tool ubot tanpa kita membangun agen sendiri. Ini bisa dikerjakan lebih dulu,
atau sebagai pengganti `/ask`.

## Urutan yang disarankan

1. Webhook/API lokal (M9), sekaligus fondasi MCP.
2. `llm.Client` + `agent` dengan tool baca saja (`list_tasks`).
3. Tool ubah dengan konfirmasi.
4. Memori percakapan pendek.
