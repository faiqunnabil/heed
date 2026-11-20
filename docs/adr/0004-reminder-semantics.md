# ADR 0004: Semantik pengingat

**Status:** diterima

## Konteks

Pengingat yang salah punya dua kegagalan buruk: terlewat (tugas terlambat) dan membanjiri
(pengguna mematikan bot). Bot juga bisa mati, Discord bisa gagal, dan dosen bisa mengubah tenggat.

## Keputusan

1. **Mesin murni.** `reminder.Evaluate(policy, now, items, sent)` tidak melakukan I/O dan tidak
   membaca jam.
2. **Satu pesan per item per evaluasi.** Bila beberapa offset terlewat sekaligus, kirim yang
   paling mendesak dan tandai semuanya.
3. **Catat, kirim, rollback bila gagal.** Kegagalan pengiriman dicoba lagi; kegagalan database
   tidak menyebabkan pengiriman berulang tiap menit. Risiko sisanya (proses mati tepat di antara
   mencatat dan mengirim) menghilangkan satu pengingat, dan itu kita terima karena sangat jarang.
4. **Jam tenang menunda, tidak membuang,** dan tidak berlaku untuk tenggat yang sudah sangat dekat.
5. **Tenggat berubah → riwayat pengingat dan penundaan di-reset,** karena offset lama tidak lagi bermakna.
6. **Feed kosong tidak dipercaya** sebagai tanda semua tugas dihapus.

## Konsekuensi

Perilaku dapat diuji dengan tabel kasus dan jam palsu; semua aturan di atas punya test.
