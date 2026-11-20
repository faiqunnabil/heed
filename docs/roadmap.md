# Roadmap

## Tahapan

| # | Isi | Status |
|---|---|---|
| M1 | Kerangka: config, SQLite, bot Discord, guard channel, Docker, CI | selesai (belum diuji dengan Discord sungguhan) |
| M2 | Brone iCal, mesin pengingat, tombol Tunda/Selesai/Abaikan | selesai (idem) |
| M3 | Brief pagi, pengaturan per pengguna (offset, jam tenang lewat perintah) | berikutnya |
| M4 | Google Calendar: auth, `/event list`, `/event add` | |
| M5 | Edit/hapus, multi-kalender, sinkronisasi, notifikasi perubahan | |
| M6 | Kontak dan grup, undangan, RSVP | |
| M7 | Token Moodle (status pengumpulan), SIAM (jadwal, presensi) | tergantung hasil pengecekan |
| M8 | Hardening, dokumentasi, rilis image | |
| M9 | Webhook/API opsional (untuk n8n), `/ask` | lihat [agent.md](agent.md) |

## Fitur tambahan yang disarankan, berurut menurut manfaat

1. **`/todo` pribadi**: tugas di luar Brone, memakai mesin pengingat yang sama. Ini yang mengubah
   bot dari "pemberi tahu" menjadi alat produktivitas.
2. **Rekap presensi dan batas kehadiran**: peringatan sebelum kehadiran jatuh di bawah batas
   (umumnya 75%; periksa aturan fakultasmu).
3. **Pembaruan mata kuliah di Brone**: materi baru, pengumuman dosen, kuis dibuka/ditutup, nilai terbit.
4. **Kalender akademik dan ujian**: tenggat KRS, pembayaran UKT, jadwal UTS/UAS, dengan hitung mundur.
5. **Blok belajar dan ringkasan mingguan**: otomatis menaruh slot belajar sebelum deadline besar;
   ringkasan tiap Minggu malam.
6. **Kesehatan dan operasional**: peringatan ke pemilik saat sinkronisasi gagal berulang atau
   login berhenti bekerja (mis. password diganti), ekspor/cadangan data, `ubot doctor`.
7. **Pelacak skripsi**: tonggak, jadwal bimbingan, dan pengingat revisi.

## Keputusan yang masih terbuka

- Lisensi repositori (MIT atau AGPL).
- Cara menangani kredensial SIAM yang aman untuk dibagikan (lihat [ADR 0005](adr/0005-secrets-and-credentials.md)).
- Nama proyek dan modul Go (saat ini `ubot`).
