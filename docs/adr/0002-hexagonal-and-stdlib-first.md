# ADR 0002: Arsitektur heksagonal dan standard library lebih dulu

**Status:** diterima

## Konteks

Aplikasi akan tumbuh: SIAM, Google Calendar, mungkin agen LLM. Sumber data dan platform chat
akan berganti atau bertambah, dan situs kampus berubah tanpa pemberitahuan.

## Keputusan

- Logika bisnis (`domain`, `reminder`, `app`) hanya bergantung pada interface di `ports`.
- Pustaka pihak ketiga hanya boleh muncul di adapter: `discordgo` di `adapters/discord`,
  driver SQLite di `cmd/heed/drivers.go`.
- Selain itu hanya standard library: parser iCal, enkripsi, penjadwal, dan CLI (`flag`) ditulis
  sendiri karena kecil dan mudah diuji.
- Konfigurasi hanya dari environment pada tahap ini. Struktur bersarang (daftar kalender, kontak)
  baru memerlukan YAML dan akan menambahkannya saat itu.

## Konsekuensi

- Inti dapat diuji penuh tanpa jaringan, Discord, atau database sungguhan.
- Permukaan dependensi kecil: lebih sedikit pembaruan keamanan, build cepat, image kecil.
- Biayanya: ada kode kecil yang kita pelihara sendiri (parser iCal). Ruang lingkupnya sengaja
  dibatasi pada subset yang dipakai Moodle, dan diuji.
