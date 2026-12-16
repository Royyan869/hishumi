# Penerapan Logo HiShumi

Logo baru diterapkan di Flutter, admin web, dan web Next.js dengan dua aset desain dari `D:\Project`:

- `app_logo.png`: simbol saja, untuk favicon, launcher, dan tampilan ringkas.
- `app_logo_text.png`: wordmark lengkap, untuk header dan identitas admin.

## Pemakaian

- **Flutter:** widget logo, splash Flutter, layar welcome dan autentikasi memakai simbol baru. Konfigurasi `flutter_launcher_icons` membuat ulang ikon Android, iOS, Flutter Web, dan Windows dari simbol yang sama.
- **Admin web:** favicon memakai simbol. Sidebar dan halaman login memakai wordmark yang diperbesar.
- **Web Next.js:** favicon memakai simbol. Header memakai satu wordmark yang diperbesar; duplikasi gambar di appbar dihapus.

Ikon multi-ukuran platform adalah berkas keluaran yang dihasilkan dari simbol utama. Sumber logo lama dan logo gabungan tidak lagi digunakan.
