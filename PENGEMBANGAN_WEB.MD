# DOKUMEN PEGANGAN

## Penyelesaian Kelengkapan Website HiShumi

**Status:** Persiapan implementasi
**Tanggal:** 16 Desember 2026
**Pemilik keputusan:** Owner HiShumi
**Tujuan:** Menjadi acuan lintas sesi untuk melanjutkan pekerjaan kelengkapan website HiShumi.

---

## 1. Konteks Proyek

HiShumi adalah brand/platform yang dioperasikan oleh **PT LABUDA CIPTA ABADI**.

Positioning brand:

> Platform jual beli ikan hias, khususnya ikan koi.

Tidak perlu menjelaskan seluruh fitur atau membatasi platform hanya untuk ikan koi.

Informasi perusahaan:

| Informasi           | Keputusan                                 |
| ------------------- | ----------------------------------------- |
| Brand               | HiShumi                                   |
| Perusahaan/operator | PT LABUDA CIPTA ABADI                     |
| Domain              | https://hishumi.com                       |
| Alamat              | Bojonegoro, Kedu, Temanggung, Jawa Tengah |
| Nomor telepon       | Tidak ditampilkan                         |
| Bahasa website      | Bahasa Indonesia                          |
| Bahasa Inggris      | Belum diperlukan                          |

Gunakan penyebutan brand dan perusahaan secara sederhana. Hindari penjelasan panjang setiap kali mencantumkan nama HiShumi.

## 2. Prinsip Implementasi

Website harus dibangun seolah-olah sudah menjadi produk produksi, meskipun saat ini masih dalam tahap development dan aksesnya terbatas.

Ketentuan:

1. Jangan menunda implementasi hanya karena email atau URL tertentu belum aktif.
2. Email resmi boleh digunakan sebagai alamat tujuan sebelum mailbox dibuat.
3. Tombol Google Play dan App Store tetap ditampilkan meskipun URL belum tersedia.
4. Ketika URL resmi sudah tersedia, tautan tinggal diaktifkan.
5. Jangan membuat informasi kebijakan, janji layanan, biaya, atau ketentuan transaksi berdasarkan asumsi.
6. Informasi publik harus sesuai dengan keputusan bisnis dan perilaku sistem sebenarnya.
7. Jangan membuka kembali pekerjaan SEO yang sudah selesai tanpa bukti adanya masalah.

## 3. Keputusan Owner

### 3.1 Identitas dan kontak

Alamat email yang ditetapkan:

| Email               | Fungsi                                      |
| ------------------- | ------------------------------------------- |
| support@hishumi.com | Bantuan, pertanyaan, dan pengaduan          |
| privacy@hishumi.com | Permintaan terkait privasi dan data pribadi |

Email belum dibuat. Pembuatan mailbox menyusul.

Tidak perlu menampilkan nomor telepon.

### 3.2 Pengaduan pelanggan

- Pengunjung dapat mengakses informasi bantuan.
- Estimasi waktu respons tidak perlu ditampilkan sebelum pengaduan dikirim.
- Setelah formulir berhasil dikirim, tampilkan pesan konfirmasi beserta estimasi kapan tim akan merespons.
- Estimasi tersebut harus dapat disesuaikan kemudian.
- Pelaporan konten atau penjual bermasalah hanya tersedia bagi pengguna yang sudah login.
- Pengunjung anonim tidak boleh mengirim laporan konten atau penjual.

### 3.3 Dokumen legal

Owner menyetujui penggunaan dokumen Syarat & Ketentuan dan Kebijakan Privasi yang sudah ada di aplikasi sebagai sumber awal.

Halaman publik yang direncanakan:

- `/terms` — Syarat & Ketentuan
- `/privacy` — Kebijakan Privasi

Dokumen aplikasi harus diperiksa terlebih dahulu. Jangan langsung menyalin tanpa memeriksa kesesuaian dengan website dan kondisi layanan saat ini.

### 3.4 Kebijakan transaksi

Owner menyetujui halaman khusus:

- `/buyer-policy`

Cakupan:

- Pembayaran.
- Pengiriman.
- Pembatalan.
- Pengembalian dana.
- Penyelesaian sengketa.

Ketentuan aktual harus diperiksa dari implementasi backend, aplikasi, dan keputusan bisnis. Jangan mengarang janji refund, jaminan, escrow, atau ketentuan pengiriman.

### 3.5 Aturan lelang

Owner menyetujui halaman terpisah:

- `/auction-rules`

Cakupan yang perlu diperiksa:

- Mekanisme penawaran.
- Kelipatan kenaikan bid.
- Buy Now jika tersedia.
- Penentuan pemenang.
- Kewajiban pemenang.
- Batas dan proses penyelesaian pembayaran.
- Konsekuensi jika pemenang tidak menyelesaikan transaksi.
- Pembatalan atau lelang berakhir.

Isi final harus mengikuti mekanisme aktual aplikasi dan backend.

### 3.6 Kebijakan penjual

Owner menyetujui halaman:

- `/seller-policy`

Cakupan:

- Langganan seller.
- Nominal biaya.
- Ketentuan masa aktif.
- Biaya promosi jika tersedia.
- Ketentuan penggunaan layanan penjual.
- Penghentian atau pembatasan layanan jika memang berlaku.

Nominal dan ketentuan harus diperiksa dari sumber implementasi dan keputusan bisnis. Jangan memublikasikan angka yang belum terverifikasi.

### 3.7 Bahasa dan positioning

- Bahasa awal: Bahasa Indonesia.
- Belum perlu membuat versi Inggris.
- Positioning: platform jual beli ikan hias, khususnya ikan koi.
- Tidak perlu menjelaskan detail seluruh fitur pada pengenalan brand.

## 4. Temuan Audit Website Sebelumnya

Sudah dilakukan audit kelengkapan website secara READ-ONLY.

Kesimpulan audit: website secara teknis cukup sehat, tetapi belum lengkap sebagai wajah layanan publik.

Empat masalah utama yang ditemukan:

1. **App handoff belum berfungsi.** Pengunjung diarahkan melanjutkan transaksi di aplikasi, tetapi belum tersedia jalur yang benar-benar dapat digunakan. Store badges masih inert.
2. **Kontak dan bantuan publik belum tersedia.** Pengunjung anonim belum memiliki jalur bantuan atau pengaduan yang jelas.
3. **Dokumen legal belum tersedia secara publik.** Syarat & Ketentuan dan Kebijakan Privasi masih berada di aplikasi dan membutuhkan login.
4. **Identitas operator belum jelas.** Pengunjung belum mendapatkan informasi perusahaan yang mengoperasikan HiShumi.

Temuan tambahan:

- Belum ada halaman Tentang Kami.
- Belum ada pusat bantuan publik yang memadai.
- Aturan lelang dan kebijakan transaksi belum tersedia secara publik.
- Transparansi biaya seller perlu diperbaiki.
- Ada beberapa ketidakkonsistenan istilah dan navigasi.
- Disclaimer sertifikat ikan perlu diperiksa untuk ditampilkan pada detail publik.

Backend sudah memiliki beberapa kemampuan seperti support ticket, moderation report, dan resolution case. Namun, keberadaan fitur backend tidak otomatis berarti seluruh kebijakan atau alur publik sudah tersedia.

**Catatan:** Jangan membuat sistem ticketing baru jika kemampuan yang sudah ada dapat digunakan.

## 5. Pekerjaan SEO yang Sudah Selesai

Fondasi SEO berikut sudah diimplementasikan dan diterima:

| Scope                       | Status  |
| --------------------------- | ------- |
| S-1 Canonical Domain        | Selesai |
| S-2 Sitemap & Robots        | Selesai |
| S-3 Metadata Hygiene        | Selesai |
| S-4 Dynamic Indexing Policy | Selesai |

Canonical domain:

`https://hishumi.com`

Ketentuan utama:

- HTTPS.
- Domain apex, tanpa `www`.
- Tidak menggunakan trailing slash pada canonical.
- Sitemap dan robots mengikuti `ROBOTS_INDEXING_ENABLED`.
- Kebijakan indexing halaman dinamis sudah ditentukan untuk Post, Profile, For Sale, Auction, dan Search.

Jangan mengulang audit atau mengubah fondasi S-1 sampai S-4 sebagai bagian dari pekerjaan kelengkapan website ini kecuali ditemukan bukti masalah.

Deployment dan verifikasi domain produksi masih merupakan pekerjaan terpisah.

## 6. Rencana Struktur Halaman

Struktur target yang perlu dievaluasi dan disiapkan:

| Halaman            | Rute usulan                   | Prioritas |
| ------------------ | ----------------------------- | --------- |
| Tentang HiShumi    | `/about`                      | P1        |
| Kontak/Bantuan     | `/support`                    | P1        |
| Syarat & Ketentuan | `/terms`                      | P1        |
| Kebijakan Privasi  | `/privacy`                    | P1        |
| Kebijakan Pembeli  | `/buyer-policy`               | P1        |
| Kebijakan Penjual  | `/seller-policy`              | P1        |
| Aturan Lelang      | `/auction-rules`              | P1        |
| Pengaduan          | Ditetapkan setelah audit alur | P1        |

Rute `/support` sebelumnya juga disebut dalam deklarasi Swagger backend. Periksa dan pastikan tidak terjadi konflik antara kontrak backend dan website.

Halaman tambahan seperti FAQ, panduan penggunaan, dan informasi pelaporan dapat dipertimbangkan setelah kebutuhan dasarnya selesai.

## 7. Urutan Pekerjaan Berikutnya

### Tahap 1 — Audit Sumber Informasi

Ini adalah pekerjaan pertama yang harus dilakukan.

Minta Codex melakukan audit READ-ONLY untuk mengumpulkan:

1. Isi Syarat & Ketentuan dari aplikasi.
2. Isi Kebijakan Privasi dari aplikasi.
3. Sumber nominal dan aturan langganan seller.
4. Sumber biaya dan aturan promosi.
5. Mekanisme pembayaran dan pengiriman.
6. Mekanisme pembatalan, refund, dan sengketa.
7. Mekanisme lelang dan penyelesaian pembayaran.
8. Kemampuan backend yang relevan dengan bantuan dan pengaduan.
9. Sumber identitas perusahaan yang sudah tersedia.
10. Struktur halaman dan komponen website yang bisa digunakan kembali.

Hasil audit harus membedakan:

- **CANONICAL / REQUIRED:** sumber atau aturan yang sudah jelas dan berlaku.
- **OBSOLETE:** implementasi atau informasi lama yang tidak lagi berlaku.
- **INCOMPLETE / MISSING:** hal yang belum tersedia.
- **AMBIGUOUS:** hal yang masih membutuhkan keputusan Owner.

Jangan melakukan perubahan file, database, konfigurasi, atau implementasi dalam tahap audit ini.

### Tahap 2 — Review dan Keputusan Owner

Periksa laporan Codex.

Owner menentukan hal-hal bisnis yang belum jelas. Jangan menyerahkan keputusan bisnis kepada Codex.

### Tahap 3 — Implementasi

Kerjakan secara bertahap dan dalam scope kecil:

- Identitas, footer, dan kontak.
- Halaman bantuan dan pengaduan.
- Dokumen legal.
- Kebijakan pembeli.
- Kebijakan penjual.
- Aturan lelang.
- Tentang HiShumi dan halaman pendukung lainnya.

### Tahap 4 — Verifikasi

Lakukan pemeriksaan:

- Konten sesuai sumber.
- Tidak ada informasi bisnis yang dikarang.
- Semua navigasi dan tautan benar.
- Responsif desktop dan mobile.
- Metadata SEO dan indexing benar.
- Pengalaman pengunjung anonim berjalan baik.
- Tidak merusak halaman dan SEO yang sudah selesai.

## 8. Batasan dan Hal yang Belum Diputuskan

Hal-hal berikut belum boleh dianggap final:

1. Estimasi waktu respons tim setelah pengaduan.
2. Isi final dokumen legal.
3. Nominal dan aturan final biaya seller/promosi.
4. Ketentuan final pembayaran, pengiriman, pembatalan, refund, dan sengketa.
5. Ketentuan final lelang.
6. URL resmi Google Play dan App Store.
7. Waktu pembuatan mailbox email.
8. Detail alamat perusahaan yang lebih lengkap jika suatu saat diwajibkan untuk informasi legal atau kepatuhan.

Khusus alamat perusahaan, informasi yang tersedia saat ini hanya:

**Bojonegoro, Kedu, Temanggung, Jawa Tengah.**

Jangan menambahkan detail alamat yang belum diberikan.

## 9. Instruksi untuk Sesi Berikutnya

Jika pekerjaan dilanjutkan di sesi baru:

1. Baca dokumen ini terlebih dahulu.
2. Jangan meminta Owner mengulang keputusan yang sudah tercatat.
3. Mulai dari Tahap 1: Audit Sumber Informasi.
4. Periksa kondisi kode website dan aplikasi yang sedang berlaku, bukan mengasumsikan isi berdasarkan dokumen lama.
5. Jangan langsung mengimplementasikan kebijakan yang belum memiliki sumber.
6. Berikan laporan berbasis bukti dan daftar keputusan yang benar-benar masih diperlukan.
7. Setelah Owner menyetujui hasilnya, lanjutkan implementasi secara bertahap.

**Prinsip utama:** Website harus siap sebagai wajah publik HiShumi, bukan sekadar etalase konten. Namun, setiap informasi yang dipublikasikan harus benar, dapat dipertanggungjawabkan, dan konsisten dengan layanan yang benar-benar dijalankan.

---

**Status akhir dokumen:** Keputusan awal Owner sudah cukup untuk memulai audit sumber informasi. Belum berarti seluruh website siap diluncurkan.
