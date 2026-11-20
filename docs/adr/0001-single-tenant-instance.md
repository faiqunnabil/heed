# ADR 0001: Satu instance untuk satu orang

**Status:** diterima

## Konteks

Tool ini ditujukan untuk mahasiswa UB. Menyimpan kredensial banyak orang di satu server
berarti satu kebocoran membuka akun semua orang, dan password SIAM juga membuka Brone dan
kemungkinan email UB.

## Keputusan

Setiap orang menjalankan instance sendiri: bot Discord, database, dan kunci enkripsi sendiri.
Dua orang di satu server Discord memakai dua bot dan dua instance.

## Konsekuensi

- Tidak ada tabel pengguna, pemetaan channel, atau pengecekan pemilik di inti. Penjaga di adapter
  Discord (`Authorized`) hanyalah lapisan pertahanan kedua di samping izin channel.
- Berbagi data antar orang dilakukan oleh layanan yang memang untuk itu (mis. kalender bersama
  di Google Calendar), bukan oleh komunikasi antar-instance.
- Operator tidak pernah memegang kredensial orang lain.
- Biayanya: setiap pengguna butuh tempat hosting. Image kecil (static binary, tanpa CGO)
  menjaga biaya itu mendekati nol.
