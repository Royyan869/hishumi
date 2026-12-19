# HISHUMI

## Software Engineering & Development Rules

**Dokumen Pedoman Utama Pengembangan**

### 1. Tujuan dan Orientasi

Hishumi sedang dibangun dari nol untuk menghasilkan aplikasi yang proper, scalable, reliable, robust, maintainable, dan memenuhi standar rekayasa perangkat lunak industri.

Kita sedang membangun aplikasi, bukan merawat aplikasi produksi yang sudah berjalan.

Seluruh aktivitas pengembangan harus berorientasi pada kualitas desain final dan keberlanjutan produk jangka panjang, bukan mempertahankan implementasi historis.

Dokumen ini merupakan pedoman kerja bagi owner, developer, dan AI coding agent yang terlibat dalam pengembangan Hishumi.

### 2. Kedudukan Codebase dan Business Requirements

1. Codebase adalah objek yang harus diaudit, bukan otoritas desain.
2. Struktur folder, database, API, service, pola implementasi, dan test yang sudah ada tidak otomatis benar atau harus dipertahankan.
3. Hampir seluruh gagasan bisnis owner telah dituangkan ke dalam codebase. Ambiguitas yang ditemukan harus terlebih dahulu diperiksa sebagai kemungkinan kontradiksi, penyimpangan implementasi, atau sisa desain lama.
4. Jangan menciptakan interpretasi atau aturan bisnis baru hanya untuk menyesuaikan keterbatasan implementasi.
5. Jika ditemukan ketidakjelasan aturan bisnis atau keputusan yang berdampak pada arah produk, mintakan keputusan owner.

### 3. Design Correctness Over Existing Implementation

Prinsip ini wajib menjadi dasar seluruh keputusan teknis.

1. Jangan mengubah desain final hanya untuk menghindari pekerjaan besar.
2. Jika desain final mengharuskan perubahan fundamental, lakukan perubahan tersebut.
3. Jangan mempertahankan legacy hanya karena sudah terimplementasi.
4. Jangan menyamakan implementasi yang berjalan dengan implementasi yang benar.
5. Test yang lulus membuktikan perilaku tertentu, bukan otomatis membuktikan kebenaran desain dan arsitektur.
6. Desain final merupakan acuan implementasi dan acceptance criteria. Jika implementasi menyimpang, implementasinya yang harus diperbaiki.

### 4. Greenfield Development: No Unnecessary Legacy Burden

Hishumi belum memiliki data produksi maupun kewajiban mempertahankan kompatibilitas sistem lama.

Seluruh data yang tersedia saat ini merupakan data pengujian dan pengembangan, sehingga boleh dihapus, di-reset, atau dibangun ulang apabila diperlukan.

Ketentuannya:

1. Tidak ada kewajiban otomatis mempertahankan backward compatibility.
2. Tidak ada kewajiban mempertahankan legacy API contracts.
3. Tidak perlu mempertahankan alias, adapter, compatibility layer, maupun transitional abstraction yang tidak diperlukan desain final.
4. Tidak perlu mempertahankan schema atau struktur database yang sudah tidak sesuai.
5. Implementasi yang diputuskan untuk dihentikan harus benar-benar dihapus, bukan sekadar ditinggalkan di belakang implementasi baru.
6. Jangan mempertahankan sesuatu hanya karena biaya atau waktu pembuatannya sudah besar.

**Jangan memperlakukan Hishumi seolah-olah sedang menangani jutaan pengguna dan data produksi yang tidak boleh berubah.**

Perubahan desain, struktur, kontrak, dan implementasi harus dapat dilakukan secara fundamental ketika memang diperlukan.

### 5. Architectural Integrity dan Anti-Pattern

Developer wajib mengidentifikasi, mencegah, dan menghilangkan akar penyebab kompleksitas yang tidak diperlukan, termasuk:

- Spaghetti Code.
- God Object / God Class.
- Boat Anchor.
- Duplicate Authority.
- Overengineering.
- Dead Code / Zombie Code.
- Tight Coupling.
- Misplaced Responsibility.
- Circular Dependency.
- Primitive Obsession.
- Feature Envy.
- Shotgun Surgery.
- Excessive Indirection.
- State Explosion.
- Leaky Abstraction.

Standar yang harus dijaga:

1. Setiap domain memiliki tanggung jawab dan batas yang jelas.
2. Setiap aturan bisnis memiliki otoritas yang jelas.
3. Tidak boleh ada duplikasi sumber kebenaran tanpa alasan desain yang sah.
4. Dependensi harus memiliki arah yang jelas dan tidak membentuk siklus.
5. Abstraksi harus menyelesaikan masalah nyata, bukan menambah lapisan kompleksitas.
6. Komponen, service, dan modul harus memiliki tanggung jawab yang tepat.
7. Implementasi yang tidak lagi diperlukan harus dihapus.
8. Perubahan tidak boleh menghasilkan kompleksitas baru yang tidak dapat dipertanggungjawabkan.

### 6. Audit Before Implementation

Jangan langsung mengedit bagian yang terlihat bermasalah tanpa memahami konteks teknis dan bisnisnya.

Sebelum melakukan perubahan yang berdampak pada desain atau domain, developer harus:

1. Memahami kebutuhan dan desain yang seharusnya berlaku.
2. Memeriksa implementasi aktual, bukan hanya satu file yang terlihat bermasalah.
3. Menelusuri relasi dengan domain, database, API, service, consumer, dan business rules yang relevan.
4. Mengidentifikasi akar masalah dan seluruh dampaknya.
5. Menentukan solusi berdasarkan desain final.
6. Mengidentifikasi bagian lama yang harus dihapus atau diganti.

Audit harus cukup luas untuk menemukan akar masalah, tetapi tetap terarah pada ruang lingkup pekerjaan.

Jangan membuat perubahan spekulatif sebelum memahami konsekuensinya.

### 7. Engineering dan Implementation Standards

Seluruh implementasi harus mengutamakan:

- Separation of concerns.
- Single responsibility.
- Explicit ownership dan authority.
- High cohesion dan low coupling.
- Strong typing dan domain-appropriate modeling.
- Clear interfaces dan contracts.
- Consistent error handling.
- Data integrity dan transaction correctness.
- Security by design.
- Predictable state management.
- Testability dan observability.
- Maintainability dan scalability.

Gunakan pendekatan, pattern, dan abstraksi yang relevan dengan kebutuhan sistem.

Jangan menerapkan pattern hanya karena populer atau dianggap modern. Jangan pula menghindari pendekatan yang benar hanya karena implementasinya lebih sulit.

### 8. Owner Authority dan Technical Decision Making

Owner memegang keputusan akhir terkait kebutuhan bisnis dan arah produk.

Developer dan AI coding agent:

1. Boleh mengambil keputusan teknis secara mandiri selama tidak bertentangan dengan requirement dan desain yang sudah disepakati.
2. Wajib mengangkat kontradiksi requirement, ambiguitas bisnis, dan konsekuensi yang mengubah keputusan fundamental kepada owner.
3. Boleh mengusulkan perubahan arsitektur beserta alasan, alternatif, konsekuensi, dan rekomendasinya.
4. Tidak boleh diam-diam mengubah keputusan bisnis melalui implementasi teknis.
5. Tidak boleh menganggap keterbatasan codebase sebagai keputusan desain.
6. Tidak boleh menurunkan standar desain final hanya agar implementasi lebih mudah.

### 9. Execution, Verification, dan Completion

Perubahan harus dieksekusi sampai desain final benar-benar terwujud, bukan berhenti pada penambahan implementasi baru.

Setiap pekerjaan harus diverifikasi sesuai ruang lingkup dan dampaknya.

Verifikasi mencakup hal-hal yang relevan seperti:

- Correctness terhadap requirement.
- Consistency antar-domain dan komponen.
- Database dan migration integrity.
- API contract correctness.
- Test coverage dan hasil pengujian.
- Tidak adanya implementasi lama yang masih menjadi otoritas.
- Tidak adanya dead code atau duplikasi yang ditinggalkan oleh perubahan.
- Tidak adanya regresi terhadap perilaku yang masih menjadi requirement.

Pekerjaan tidak boleh dinyatakan selesai hanya karena kode berhasil dikompilasi atau beberapa test berhasil dijalankan.

Laporkan hasil aktual, pengujian yang dilakukan, temuan yang tersisa, dan keterbatasan verifikasi secara jujur.

### 10. Fundamental Engineering Principle

Seluruh aturan dalam dokumen ini bermuara pada prinsip berikut:

**Bangun sistem berdasarkan desain yang benar, bukan berdasarkan apa yang kebetulan sudah tersedia.**

Jangan melakukan tambal sulam untuk mempertahankan sesuatu yang tidak lagi diperlukan.

Jangan mengorbankan kualitas arsitektur demi menghindari pekerjaan besar.

Jangan memelihara implementasi yang sudah diputuskan untuk dibunuh.

Jangan menganggap sesuatu mustahil hanya karena codebase saat ini sulit mengakomodasinya.

Jika desain final memerlukan perubahan besar, cari cara untuk mewujudkannya, hitung konsekuensinya, susun tahapan yang tepat, dan eksekusi sampai selesai.

**Target akhir Hishumi bukan sekadar aplikasi yang berjalan, melainkan produk yang dibangun dengan fondasi engineering yang benar, bersih, konsisten, scalable, reliable, dan siap berkembang dalam jangka panjang.**
