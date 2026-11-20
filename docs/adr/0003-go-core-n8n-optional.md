# ADR 0003: Inti Go; n8n hanya opsional

**Status:** diterima

## Konteks

n8n menggoda untuk menyambung banyak layanan, tetapi:

- Chat Discord yang interaktif (slash command, tombol, modal) butuh koneksi gateway yang selalu
  hidup; n8n tidak punya trigger Discord yang andal untuk itu.
- Mesin pengingat memiliki state dan aturan halus (idempotensi, penundaan, jam tenang) yang lebih
  jelas dan lebih mudah diuji sebagai kode.
- Pengguna lain harus bisa memasang tool ini dengan sedikit langkah. Menambah n8n berarti
  satu sistem lagi untuk dipasang, dikonfigurasi, dan dirawat. Lisensinya juga bukan open source
  versi OSI.

## Keputusan

Inti dibuat dengan Go. n8n (atau alat serupa) boleh dipasang **di samping**, tidak pernah di dalam:
ubot akan menyediakan webhook keluar dan API HTTP kecil (kirim notifikasi, tambah item) pada
tahap berikutnya, sehingga pengguna yang mau bisa menyambungkan Gmail, Notion, dan lainnya
lewat n8n tanpa mengubah inti.

## Konsekuensi

- Produk berdiri sendiri; n8n tidak menjadi syarat.
- Integrasi pihak ketiga yang berat (mis. Gmail) bisa tumbuh sebagai alur n8n, bukan kode Go.
