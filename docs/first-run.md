# Checklist uji pertama

Bagian yang berinteraksi dengan Discord dan driver SQLite sungguhan baru bisa dibuktikan di mesin
yang punya akses ke dependensinya. Jalankan urut; berhenti dan perbaiki di langkah pertama yang gagal.

## 1. Kompilasi dengan dependensi asli

```bash
make tidy        # mengisi go.mod/go.sum dengan discordgo dan modernc.org/sqlite
make check       # gofmt + vet + test -race
```

Kalau ada error kompilasi di `internal/adapters/discord`, itu hampir pasti perbedaan kecil
antara versi `discordgo` yang terpasang dan yang diasumsikan kode (nama field atau signature).
Perbaikannya terbatas pada paket itu.

## 2. Test SQLite sungguhan

```bash
make integration
```

Ini menguji migrasi, atomisitas `Apply`, log pengingat, dan `Vault` terhadap driver asli.

## 3. Uji data tanpa Discord

```bash
export UBOT_ENCRYPTION_KEY=$(./bin/ubot keygen | cut -d= -f2)
read -rs URL && printf %s "$URL" | ./bin/ubot secret set brone_ical_url
./bin/ubot sync --check
```

Periksa hasilnya dengan **data Brone aslimu**, terutama:

- Apakah `Title` terbaca baik? Moodle biasanya menambahkan akhiran seperti "is due"
  (versi Indonesia: bisa berbeda). Kalau mengganggu, pembersihan judul ditambahkan di
  `internal/source/brone` dengan fixture dari export aslimu.
- Apakah `Course` terisi dari `CATEGORIES`? Bila kosong, lihat field mana yang membawa nama mata kuliah.
- Apakah tenggat sama dengan yang tampil di Brone (zona waktu)?

## 4. Uji di Discord

| Uji | Hasil yang diharapkan |
|---|---|
| Jalankan bot | Log "discord ready"; `/ping`, `/status`, `/tugas` muncul di channel |
| `/ping` dari channel lain | Ditolak dengan pesan "hanya melayani channel..." |
| `/tugas` | Daftar tugas dengan sisa waktu |
| Tunggu atau paksa satu pengingat (set `UBOT_REMINDER_OFFSETS=30d`) | Embed + 4 tombol; kamu di-mention bila `UBOT_DISCORD_OWNER_ID` diisi |
| Tekan **Selesai** | Embed memudar, footer "Ditandai selesai", tombol hilang |
| Tekan **Tunda 1 jam** | Footer menampilkan jam akhir penundaan; 1 jam kemudian muncul "Penundaan selesai" |
| Restart bot | Tidak ada pengingat ganda untuk offset yang sudah terkirim |
| Ubah URL kalender jadi salah | `/status` menampilkan ❌ dan **tidak** memuat token |

Hal terakhir penting: pastikan token tidak muncul di log maupun di `/status`.
