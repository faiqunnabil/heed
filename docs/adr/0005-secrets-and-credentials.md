# ADR 0005: Kredensial dan secret

**Status:** diterima

## Konteks

Password UB membuka banyak layanan. Token ekspor kalender Brone hanya membaca satu kalender
dan bisa dicabut. Pesan Discord disimpan oleh Discord dan tidak cocok untuk membawa rahasia.

## Keputusan

- **Pilih mekanisme dengan hak paling sedikit.** Tahap awal memakai URL ekspor kalender Moodle,
  bukan password.
- **Enkripsi saat disimpan:** AES-256-GCM, nama secret menjadi data tambahan terautentikasi
  (blob yang disalin ke nama lain gagal dibuka). Kunci hanya dari environment
  (`HEED_ENCRYPTION_KEY`), tidak pernah di database.
- **Rahasia masuk lewat CLI di server** (`heed secret set`, dari stdin), bukan lewat chat.
- **Tidak bocor lewat error.** Error dari `net/http` dan `net/url` memuat URL lengkap, jadi
  dibuang sebelum dibungkus; ada test yang memastikannya.
- **Kredensial yang lebih kuat (password SIAM, token Google) menunggu keputusan terpisah**
  dan akan memakai `Vault` yang sama.

## Konsekuensi

Kehilangan `HEED_ENCRYPTION_KEY` berarti secret harus dimasukkan ulang. Itu disengaja.
