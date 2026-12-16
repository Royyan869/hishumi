# Critical Review — KYC Data Retention Policy Proposal

**Mode:** READ-ONLY. Tidak ada file/kode/DB/migration/konfigurasi yang diubah selain laporan ini.
**Sasaran review:** `docs/audit/KYC_DATA_RETENTION_POLICY_PROPOSAL.md` (11 bagian, diverifikasi §§1-11 pada revisi ini).
**Prinsip Owner yang dipertahankan:** KYC tidak wajib saat registrasi; ambang = akumulasi pembelian terselesaikan ≥ Rp1jt (CONFIRMED, bukan per transaksi); withdrawal seller-only; KYC sebelum withdrawal seller; buyer di bawah ambang bebas KYC; informasi minimum pelanggar dipertahankan pasca-hapus. Ambang tidak diubah; identitas pelanggar tidak dihapus total.
**Keterbatasan:** file di `backend/internal/commerce` (+ sebagian checkout/order) kotor oleh pekerjaan paralel — kutipan ambang dicatat apa-adanya dan harus diverifikasi ulang pasca-merge.

---

## 1. Executive Verdict: APPROVE WITH CONDITIONS

Proposal **layak dibawa ke Owner dan penasihat hukum sebagai draf kebijakan**, dan **BELUM boleh diimplementasikan** sampai temuan Critical selesai. Fondasi faktualnya kuat (inventarisasi + kutipan kode terverifikasi ulang), dasar hukumnya jujur (tidak mengklaim angka UU yang tidak ada), dan arahnya benar (grace-then-delete + binding minimal). Namun ada 5 blocker yang masing-masing dapat menyebabkan bukti terhapus terlalu cepat, data tertahan selamanya, atau status tidak konsisten jika diterjemahkan menjadi worker.

**Ringkas temuan:** Critical 5 | High 6 | Medium 4 | Low 3.

---

## 2. Critical Findings — blocker sebelum persetujuan implementasi

### CR-1. Jam retensi tidak terdefinisi untuk kasus tanpa "keputusan final"
- **Severity:** Critical. **Lokasi:** §4.1, §4.2, §6 (baris "KYC gagal"), §7.
- **Bukti:** Proposal memicu grace dari "keputusan final", tetapi lifecycle aktual mengenal status tanpa final: `pending_review` yang ditinggalkan (abandoned) tidak pernah bertransisi (`entity/user_verification.go:15-35` — tidak ada transisi timeout; tidak ada worker penyapu); `needs_resubmission` dapat mengendap selamanya; resubmit menimpa NIK pending (`SetPendingNIKTx`, `user_verification_repository.go:490-516`).
- **Dampak nyata:** (a) KYC yang ditinggalkan retensinya tidak pernah mulai → gambar+ciphertext tersimpan selamanya, tepat yang ingin dihindari proposal; (b) resubmit di hari ke-89 tidak jelas me-reset jam atau tidak → risiko hapus bukti perkara *aktif*.
- **Koreksi:** definisikan `retention_started_at` per BARIS bukti/keputusan, bukan per akun: submit awal → clock dari submit; setiap resubmit me-reset clock baris baru; keputusan final mengunci clock; status `pending`/`needs_resubmission` tanpa aktivitas > N hari (rekomendasi: 180 hari, sejalan grace 2x) diperlakukan sebagai *abandoned* lalu masuk antrean hapus. Jangan implementasikan sebelum definisi ini dikunci.

### CR-2. Arsip 2 tahun bertentangan dengan ban permanen yang masih ditegakkan
- **Severity:** Critical. **Lokasi:** §4.5, §5 butir 5, §9.
- **Bukti:** `banned` permanen kecuali `UnbanUser` berkapabilitas (`admin_service.go:214,221-256,336-370`); restore banding ditolak (`moderation_event_handler.go:969-979`); `revoked` KYC terminal. Sanksi semacam ini tidak pernah "kedaluwarsa".
- **Dampak nyata:** dibaca harfiah, "arsip ringkas 2 tahun pasca-penutupan" dapat menghapus dasar penegakan ban yang masih berlaku.
- **Koreksi:** nyatakan eksplisit — aturan 2 tahun HANYA untuk sanksi yang sudah berakhir/ditutup; sanksi aktif (ban berjalan, suspend berjalan, restriction berlaku, investigasi terbuka) dipertahankan penuh selama penegakan + hold, tanpa batas arsip. Tambahkan kalimat ini ke §4.5 dan §11 butir 4.

### CR-3. Status "final" ganda di §10-B vs §10-C1
- **Severity:** Critical (governance). **Lokasi:** §10-B ("Rekomendasi teknis final (Owner menyetujui paket)") vs §10-C1 (persetujuan paket masih diminta).
- **Bukti:** redaksional di dokumen; ini temuan yang sudah diantisipasi tugas review dan TERBUKTI ADA.
- **Dampak nyata:** pembaca dapat menyimpulkan parameter sudah disetujui lalu membangun worker — tepat yang dilarang batasan tugas.
- **Koreksi:** ganti label §10-B menjadi "REKOMENDASI TEKNIS PROPOSED-FINAL (belum disetujui — menunggu C1)"; tambahkan di §11: "dokumen ini bukan persetujuan". Satu baris, tanpa perubahan substansi.

### CR-4. Kegagalan parsial S3/DB dan race worker tak dispesifikasi
- **Severity:** Critical. **Lokasi:** §7 (implikasi), §11 butir 3.
- **Bukti:** tidak ada deleter KYC di kode (fakta §2.4 proposal), sehingga tidak ada preseden two-phase; orphan worker umum tidak mencakup `kyc/` (`media_orphan_reconciliation_worker.go:34-53` + tes pengunci `:78-103`).
- **Dampak nyata:** (a) S3 terhapus + DB gagal → kunci yatim + status "sudah dihapus" yang bohong; (b) DB terhapus + S3 gagal → kebocoran gambar yang dikira sudah musnah (pelanggaran Psl 44); (c) worker re-run / eksekusi ganda / resubmit bersamaan → hapus bukti perkara aktif.
- **Koreksi:** wajibkan pola aman sebelum implementasi: tandai kandidat (`pending_purge`) → hapus S3 → verifikasi `HEAD 404` → hapus DB dalam satu transaksi log → audit; guard `status NOT IN (pending_review, under_investigation)` + cek hold dalam transaksi yang sama dengan eksekusi; idempotency key per baris; kunci mutex per user. Tanpa ini, §11 butir 3 tidak boleh dikerjakan.

### CR-5. Urutan hold-vs-antrean + rilis tidak didefinisikan
- **Severity:** Critical. **Lokasi:** §4.1, §4.2, §7 ("hold otomatis").
- **Bukti:** tidak ada kolom/mekanisme hold di kode (grep `legal_hold|LegalHold` nihil — fakta proposal §2.4, terverifikasi ulang).
- **Dampak nyata:** (a) hold dibuat SETELAH baris masuk antrean/worker sedang berjalan → balapan; (b) hold dirilis lama setelah retensi lewat → hapus seketika atau grace baru? tak-terjawab; (c) "otomatis" tanpa daftar pemicu yang tertutup → over-hold selamanya.
- **Koreksi:** kunci urutan: cek-hold → tandai → eksekusi dalam satu transaksi; hold hanya dari pemicu tertutup (sengketa terbuka, investigasi, sanksi aktif, permintaan aparat — daftar di kebijakan); rilis = mulai grace 90 hari baru (bukan hapus seketika, memberi jendela banding); setiap hold/release/audit tercatat (Psl 31).

---

## 3. High Findings

### H-1. `last4` dipertahankan tanpa fungsi anti-evasion — langgar minimisasi
- **Severity:** High. **Lokasi:** §4.4 ("fingerprint+binding+last4"), §11 butir 2.
- **Bukti:** uniqueness hanya butuh fingerprint (`BindNIKTx` pada kolom fingerprint; tampilan admin hanya butuh last4 saat review — `admin_verification_handler.go:286`; tidak ada query operasional memakai last4).
- **Dampak:** 4 digit + konteks = mempermudah penebakan/korelasi NIK tanpa menambah kemampuan anti-evasion.
- **Koreksi:** hapus `last4` bersama ciphertext/gambar (satu paket bukti); simpan hanya selama pending/under-review. Jangan samakan kebutuhan fingerprint dengan kebutuhan last4.

### H-2. DPIA dinyatakan sebagai kemungkinan, padahal pemicunya terpenuhi di atas kertas
- **Severity:** High. **Lokasi:** §8.1 baris Psl 34, §10-D5.
- **Bukti (JDIH resmi):** Psl 34(1) UU 27/2022 mewajibkan penilaian dampak bila berisiko tinggi; Psl 34(2)b menyebut eksplisit "pemrosesan atas Data Pribadi yang bersifat spesifik"; penjelasan Psl 4(2)b menetapkan "gambar wajah" sebagai biometrik. Selfie KYC = keduanya sekaligus.
- **Dampak:** proposal terkesan menunda kewajiban yang hampir pasti sudah berlaku.
- **Koreksi:** ubah redaksi menjadi "wajib dinilai; berdasarkan teks pasal, pemicu terpenuhi (data spesifik + pencocokan) sehingga DPIA hampir pasti wajib — penasihat hukum mengonfirmasi ruang lingkup dan tenggat". Tetap D5, tetapi dengan posisi awal yang benar.

### H-3. Klaim dasar "penegakan hukum" untuk binding perlu dilembutkan
- **Severity:** High. **Lokasi:** §4.4 (Dasar), §8.1 baris Psl 15(2)/50.
- **Bukti:** Psl 15(2)/50 mengatur pengecualian kewajiban untuk kepentingan penegakan hukum/penyelenggaraan negara — frasa yang lazim dibaca sebagai penegakan oleh aparat, bukan anti-fraud swasta. Proposal sudah menandai LEGAL REVIEW (benar), tetapi menampilkannya sebagai dasar terlebih dahulu.
- **Dampak:** pembaca dapat mengira dasarnya sudah mapan.
- **Koreksi:** jadikan dasar utama "kepentingan sah" Psl 20(2)f + uji keseimbangan terdokumentasi; Psl 15(2)/50 turunkan menjadi "kandidat yang dikonfirmasi counsel". Tidak mengubah rekomendasi, mengubah urutan klaim.

### H-4. Tinjauan 2 tahunan tanpa keluaran keputusan = tidak akuntabel
- **Severity:** High. **Lokasi:** §4.4, §11 butir 2.
- **Bukti:** Psl 47 menuntut pertanggungjawaban yang dapat dibuktikan; proposal tidak mendefinisikan produk tinjauan.
- **Dampak:** ritual tanpa konsekuensi; auditor menganggap controle mati.
- **Koreksi:** setiap tinjauan wajib menghasilkan satu dari: pertahankan + alasan tertulis / persempit (mis. hapus last4/status lama) / hapus binding (dengan syarat pelepasan yang ditetapkan counsel) — dicatat dan ditandatangani.

### H-5. Tidak ada SLA penghapusan di UU untuk DSR hapus/musnah
- **Severity:** High (desain DSR). **Lokasi:** §8.1 baris Psl 31/32/45/47; §11 butir 5.
- **Bukti (teks JDIH):** 3x24 jam mengikat perbaikan (Psl 30), akses (Psl 32), tarik persetujuan (Psl 40), batasi (Psl 41) — TIDAK untuk hapus/musnah (Psl 43/44) dan portabilitas. Proposal tidak membuat klaim keliru (bagus), tetapi desain kanal DSR di §11 butir 5 belum membedakan SLA-per-hak.
- **Dampak:** kanal tunggal tanpa triase = risiko wanprestasi SLA untuk hak yang ber-SLA + ekspektasi keliru untuk hapus.
- **Koreksi:** DSR mentriase per jenis hak (3x24 jam untuk perbaiki/akses/tarik/batasi; hapus/musnah/portabilitas mengikuti PP pelaksana — D4); catat semua permintaan (PP 71/2019 Psl 18(2)c + UU Psl 31).

### H-6. Status backup/versioning dinyatakan sebagai rekomendasi tanpa status aktual
- **Severity:** High. **Lokasi:** §4 catatan, §10-B6, §2.4.
- **Bukti:** grep versioning/lifecycle/replikasi S3 nihil; backup hanya skrip lokal 7 hari (`scripts/db_backup.sh:1-114`) tanpa scheduler; produksi di luar repo.
- **Dampak:** "S3 versioning OFF" dan "bukti penghapusan" tidak dapat dijanjikan sebelum keadaan aktual diverifikasi.
- **Koreksi:** ubah B6 menjadi instruksi verifikasi ("pastikan versioning mati / lifecycle deny; petakan cakupan backup produksi; definisikan bukti hapus: audit log + HEAD-404 + notifikasi Psl 45") sebagai prasyarat implementasi, bukan klaim keadaan.

---

## 4. Medium/Low Findings

### M-1. Istilah "banding" tanpa proses banding formal (Medium)
- **Lokasi:** §4.1, §4.2, §9. **Bukti:** lifecycle hanya mengenal resubmit (`rejected`/`needs_resubmission` → `pending`, `entity/user_verification.go:26-35,117-174`); tanpa batas percobaan, tanpa sidang banding.
- **Koreksi:** ganti "banding" menjadi "pengajuan ulang/peninjauan ulang" di seluruh dokumen, atau definisikan proses banding formal sebagai keputusan Owner baru (tidak direkomendasikan — resubmit sudah cukup).

### M-2. Sanksi yang dijatuhkan SETELAH akun dihapus tidak diatur (Medium)
- **Lokasi:** §5, §6 baris "Terkena sanksi", §7.
- **Bukti:** baris sanksi tetap dapat ditulis dengan `user_id` lama (tidak ada FK penghalang; query sanksi tanpa filter `deleted_at` — fakta proposal §2.2, terverifikasi ulang polanya).
- **Koreksi:** nyatakan eksplisit — moderasi tetap dapat mencatat sanksi atas akun terhapus (mis. temuan telat atas konten lama); binding membuat putusan itu tetap bermakna saat NIK dicoba dipakai ulang.

### M-3. Blokir username permanen proporsional? (Medium-Low, observasi)
- **Lokasi:** §5 lapis 2. **Bukti:** `SELECT user_id FROM user_profiles WHERE LOWER(username)=$1` tanpa filter `deleted_at` (`auth_handler.go:694`); username unik seumur hidup.
- **Dampak:** squat permanen atas nama — dapat dipersoalkan sebagai tidak minimal. Namun ini perilaku eksisting di luar scope retensi KYC; jangan diubah di sini. Catat untuk review identitas terpisah bila Owner meminta.

### M-4. Caveat worktree vs CONFIRMED perlu satu kalimat pengaman (Low)
- **Lokasi:** header + §2.1. Kutipan ambang dibaca dari tree kotor paralel; Owner mengonfirmasi kebijakan, bukan nomor baris.
- **Koreksi:** tambahkan "kutipan baris §2.1 diverifikasi ulang pasca-merge sebelum implementasi". Tanpa perubahan substansi.

### L-1. Typo karakter asing di §9 (Low, redaksional)
- **Lokasi:** §9 baris "Backup 7 hari vs hapus": "bertahan주기".
- **Koreksi:** ganti menjadi "bertahan mengikuti siklus backup".

### L-2. Konsistensi istilah grace (Low, redaksional)
- **Lokasi:** §4 (G_img/G_cipher), §7 (G_img/G_cipher), §11 (90 hari). Simbol dipakai konsisten — pertahankan; pastikan §11 butir 1 menyebut simbolnya agar dapat dirujuk worker ("90 hari (G_img)"). Sudah ada; tanpa tindakan.

---

## 5. Legal Verification

Sumber resmi: JDIH Komdigi, fiskal Kemenkeu, BPHN. Status diperiksa pada tanggal review.

| Klaim proposal | Sumber resmi | Hasil | Implikasi |
|---|---|---|---|
| UU 27/2022 berlaku penuh sejak 17 Okt 2024 (Psl 74) | JDIH Komdigi, LN 2022 (196): "Tanggal Pengundangan 17-10-2022" + Psl 74 (2 tahun); https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undangundang+nomor+27+tahun+2022 | TERKONFIRMASI | Seluruh kewajiban UU sudah berlaku; tidak ada masa tenggang tersisa |
| Gambar wajah = data biometrik spesifik (Psl 4(2)b) | Penjelasan Psl 4(2)b JDIH: "data biometrik ... seperti gambar wajah ..." | TERKONFIRMASI (kategori melekat pada jenis data, bukan tujuan) | Selfie/foto KTP = data spesifik; proteksi + DPIA lebih tinggi — klaim proposal akurat |
| NIK tidak disebut eksplisit di Psl 4 | Teks Psl 4(1)-(3) JDIH: enumerasi tanpa "NIK" | TERKONFIRMASI (tidak disebut) | Flag LEGAL REVIEW tepat. Tambahan reviewer: UU 23/2006 jo 24/2013 Psl 84 mencantumkan NIK sebagai Data Pribadi Penduduk yang wajib dilindungi + NIK tunggal-seumur-hidup — memperkuat perlakuan hati-hati + mendukung rasional binding; TIDAK otomatis menjadikannya "spesifik" UU PDP. Counsel memutuskan klasifikasi dan dampaknya |
| DPIA wajib bila pemicu terpenuhi (Psl 34) | JDIH Psl 34(1): "wajib melakukan penilaian dampak ... potensi risiko tinggi"; 34(2)b: data spesifik; 34(2)e: pencocokan/penggabungan | TERKONFIRMASI (kewajiban bersyarat, dan syaratnya terpenuhi di atas kertas) | Proposal terlalu lunak ("kemungkinan") → H-2: perlakukan sebagai hampir-pasti-wajib sampai counsel menyatakan sebaliknya |
| Hak hapus/musnahkan + pengecualian (Psl 8, 42-44; Psl 15(2), 50) | Teks JDIH: Psl 42 (akhiri), 43 (hapus), 44 (musnahkan + penjelasan "tak-dapat-identifikasi-lagi"), 50 (pengecualian termasuk Psl 42, 43(1)a-c, 44(1)b, 45) | TERKONFIRMASI | Fondasi grace-then-delete + hold sah; tetapi frasa "penegakan hukum" lazimnya aparat → H-3 |
| 3x24 jam: Psl 30, 32, 40, 41 saja | Teks JDIH: Psl 30(1), 32(2), 40(2), 41(1) memuat 3x24 jam; Psl 43/44/13 tidak | TERKONFIRMASI | Proposal tidak salah klaim; desain DSR wajib triase → H-5 |
| Wajib info retensi saat berbasis persetujuan (Psl 21(1)d,f) | Teks JDIH Psl 21(1) | TERKONFIRMASI | Pengungkapan retensi di UX/DSR adalah kewajiban, bukan kosmetik — mendukung temuan layar KYC kosong |
| PP 71/2019 masih berlaku; Psl 14, 15-18 | JDIH Komdigi (masih terdaftar, tanpa pengganti; mencabut PP 82/2012); https://jdih.komdigi.go.id/produk_hukum/view/id/695/t/peraturan+pemerintah+nomor+71+tahun+2019 | TERKONFIRMASI (berlaku; redaksi Psl 18(2)a-c sesuai kutipan multi-sumber: saluran, fitur hapus, pendataan) | Kanal DSR + fitur hapus + log = kewajiban PSE → implementasi C2 berdasar kuat |
| UU 8/1997 Psl 11: 10 tahun hanya catatan/bukti pembukuan/data pendukung admin-keuangan | PDF fiskal Kemenkeu + BPHN; Psl 11(1)-(4) | TERKONFIRMASI | Klaim "foto KTP tidak wajib 10 tahun" BENAR; larangan klaim sebaliknya tepat. Psl 11(4) (jadwal retensi pimpinan) layak dipakai sebagai praktik |
| Sanksi admin s.d. 2% + pidana NIK (Psl 57-58, 65-73) | JDIH (struktur bab sanksi/ketentuan pidana); angka 2% via sumber sekunder konsisten | TERKONFIRMASI sebagian (batang tubuh di JDIH; angka denda via sekunder — cukup untuk proposal, counsel validasi final saat drafting sanksi internal) | Insentif kepatuhan; tidak mengubah rekomendasi |
| PP 33/2026: ditetapkan 16 Jul 2026, berlaku 16 Jan 2027 (Psl 225), 225 pasal | Sekunder konsisten (Verihubs, InfoHukum, SIP Law, LEXmedia, MatthewSwong, MitraBerdaya, Linuxhackingid, SW Indonesia): LN 2026 No. 88; mencakup DPIA/DPO/RoPA/breach 3x24 jam/denda 2% | BELUM terverifikasi primer (tidak diambil teks LN dari JDIH/BPK pada review ini) | Status proposal ("dilaporkan") TEPAT dan harus dipertahankan; D4 wajib validasi primer oleh counsel sebelum dipakai merancang SLA/DPIA |

Tidak ditemukan aturan baru yang membatalkan analisis di atas pada tanggal review.

---

## 6. Retention Matrix Review — per kategori

| Kategori | Putusan review |
|---|---|
| Foto KTP + selfie (90 hari + hold) | SETUJU bersyarat — perlu CR-1 (jam untuk abandoned/resubmit), CR-4 (urutan aman), CR-5 (pemicu hold tertutup). Tanpa ketiganya, 90 hari tidak dapat dieksekusi dengan aman |
| Ciphertext + nonce (90 hari, paket dengan gambar) | SETUJU bersyarat — sama dengan di atas; pastikan penghapusan mencakup nonce (ciphertext tanpa nonce tak-terdekripsi, tetapi tetap data) |
| Fingerprint + binding (panjang + tinjau 2 th) | SETUJU bersyarat — perlu H-4 (keluaran tinjauan mengikat) dan H-3 (urutan dasar hukum); proporsionalitas final di counsel (D2) |
| last4 | TOLAK retensi panjang — H-1: hapus bersama paket bukti; simpan hanya selama pending/under-review |
| Status/history/audit/outbox | SETUJU — kewajiban Psl 31/47; pertahankan; pastikan audit purge mencakup baris KYC yang dihapus (jejak "telah dimusnahkan", Psl 31 + 45) |
| Sanksi aktif | SETUJU penuh + hold — tetapi CR-2: kecualikan eksplisit dari arsip 2 tahun |
| Sanksi kedaluwarsa (arsip ringkas 2 th) | SETUJU bersyarat — perlu definisi "kedaluwarsa" per jenis (ban permanen tidak pernah kedaluwarsa; restriction lewat `restricted_until`; warning via `expires_at`/revoke) |
| Backup/versioning | BELUM dapat disetujui — H-6: verifikasi keadaan aktual dulu |

---

## 7. Lifecycle & Edge Cases

| Edge | Status proposal | Penilaian |
|---|---|---|
| `retention_started_at` mulai kapan | Tak-terdefinisi | CR-1: definisikan per baris (submit baru me-reset; final mengunci; abandoned > N hari masuk antrean) |
| KYC ditolak | Grace dari penolakan (implisit) | Perlu eksplisit + samakan dengan §6 (sudah ada) — redaksional |
| Diminta kirim ulang | Menimpa NIK pending (fakta) | CR-1: dokumen append-vs-replace AMBIGU (temuan audit) — purge harus per-baris-umur, bukan per-akun, agar bukti ronde aktif tak-ikut-terhapus |
| Banding | Istilah tanpa proses | M-1: ganti "pengajuan ulang/peninjauan ulang" |
| Investigasi/sengketa aktif | Hold otomatis | CR-5: daftar pemicu tertutup + cek-dalam-transaksi |
| Sanksi aktif + akun dihapus | Bertahan + hold | SETUJU; tambah M-2 (sanksi susulan tetap dapat dicatat) |
| Hold saat antrean/eksekusi berjalan | Tak-diatur | CR-5 |
| Rilis hold setelah retensi lewat | Tak-diatur | CR-5: grace baru 90 hari, bukan hapus seketika |
| S3 ok / DB gagal (dan sebaliknya) | Tak-diatur | CR-4: two-phase + verifikasi + idempoten |
| Worker re-run / ganda / balap resubmit | Tak-diatur | CR-4: guard status + mutex per user + idempotency key |
| Abandoned pending selamanya | Tak-diatur | CR-1: timeout → antrean hapus |

## 8. Anti-Evasion & Proportionality

- **Binding permanen tanpa FK: proporsional DENGAN SYARAT.** Data yang disimpan permanen hanyalah hash tak-terbalikkan + id akun + waktu (bukan NIK, bukan wajah, bukan profil). Ini bentuk paling minimal yang masih mencapai tujuan #6 — alternatif (simpan NIK/ciphertext/gambar permanen) justru lebih invasif. Syarat: H-3 (urutan dasar), H-4 (tinjauan berkeputusan), D2 (counsel).
- **last4/status/sanksi tidak menambah risiko identifikasi yang tidak perlu** selama akses ops-terbatas — KECUALI last4 (H-1).
- **4 lapis blokir berdasar jelas:** NIK (keputusan #5/#6 + kode), UID/email (perilaku hapus-akun eksisting + ACCOUNT_DELETED), username (keunikan eksisting). Cakupan: blokir ≠ retensi data (blokir adalah status/tolak-layanan, bukan penyimpanan konten) — bedakan ini di dokumen agar tidak dibaca sebagai "simpan semuanya".
- **Jika tujuan anti-evasion tidak relevan lagi** (mis. model bisnis berubah, NIK tidak lagi dipakai): tinjauan 2 tahunan (H-4) adalah titik keputusannya — dengan opsi hapus binding yang prosedurnya ditetapkan counsel (termasuk pemberitahuan Psl 45 bila masih memungkinkan).
- Keputusan Owner #6 tidak diubah; yang diuji hanya minimalitas cara — dan cara saat ini (hash + id) sudah minimal.

---

## 9. Implementation Readiness

Prasyarat yang BELUM tersedia (gating, berurutan):

1. C1 + C2 + D (§10 proposal) — pintu masuk mutlak.
2. Definisi jam retensi + semantik abandoned/resubmit (CR-1).
3. Spesifikasi two-phase purge + idempotensi + guard balapan (CR-4) + urutan hold (CR-5).
4. Kolom `retention_started_at`, `legal_hold_*`; jadwal retensi pimpinan (praktik Psl 11(4) UU 8/1997).
5. Verifikasi keadaan S3 (versioning/lifecycle/replikasi) + cakupan backup produksi (H-6).
6. Kanal DSR + triase SLA-per-hak + redaksi retensi di UX KYC (Psl 21) (H-5).
7. DPIA (H-2) — hampir pasti wajib; hasilkan sebelum worker hidup.
8. Uji: integrasi retensi (termasuk abandoned, resubmit-race, partial-failure injection), negative test (binding/sanksi/ledger tak-tersentuh), residue sweep.

Urutan §11 proposal dinilai AMAN dan lengkap sebagai kerangka, dengan tambahan butir 2, 3, 5, 7 di atas sebagai sub-syarat butir 2-4 §11. Risiko jika dilewati: bukti aktif terhapus (CR-1/CR-4), ban aktif kehilangan dasar (CR-2), klaim hapus yang bohong (H-6), wanprestasi SLA DSR (H-5).

---

## 10. Owner Decision Required — hanya bisnis murni

1. **Setujui paket B1-B6** (atau sesuaikan angka 90 hari / 2 tahun / 2 tahunan) — C1.
2. **Tunjuk otoritas legal-hold & DSR** (peran + penasihat hukum) — C2.

Di luar itu TIDAK ada keputusan bisnis tambahan yang perlu Owner ambil: ambang (A1), prinsip anti-evasion (A2), non-pengumuman (A3) sudah final; parameter teknis sudah direkomendasikan profesional; sisanya ranah counsel/teknis.

---

## 11. Legal Counsel Required — tidak untuk diputus agent/Owner sendiri

1. Klasifikasi NIK (umum vs spesifik; efek UU Adminduk Psl 84 + sifat seumur-hidup) — D1.
2. Proporsionalitas binding permanen +entesian kepentingan sah vs pengecualian penegakan hukum — D2.
3. Retensi fiskal/bea atas data transaksi-identitas — D3.
4. Validasi primer PP 33/2026 (teks LN 2026 No. 88; Psl 225; ketentuan peralihan Psl 223) + dampak SLA/DPIA — D4.
5. Ruang lingkup + tenggat DPIA KYC — D5.

---

## 12. Recommended Corrections — redaksi presisi

| # | Lokasi | Kalimat saat ini (inti) | Koreksi |
|---|---|---|---|
| R-1 | §10-B judul | "Rekomendasi teknis final (Owner menyetujui paket)" | "Rekomendasi teknis PROPOSED-FINAL (menunggu persetujuan C1)" + catatan §11 "dokumen ini bukan persetujuan" |
| R-2 | §4.1, §4.2, §7 | Grace dari "keputusan final" tanpa definisi | Tambahkan definisi jam per baris + aturan abandoned + reset-resubmit (CR-1) |
| R-3 | §4.5, §11-4 | Arsip 2 tahun tanpa pengecualian ban aktif | Tambahkan "tidak berlaku untuk sanksi yang masih ditegakkan (ban/suspend/restriction/hold berjalan)" (CR-2) |
| R-4 | §4.4, §11-2 | last4 ikut retensi panjang | Pindahkan last4 ke paket hapus (§4.1-4.2); simpan hanya pending/under-review (H-1) |
| R-5 | §8.1 baris Psl 34 | "kemungkinan memicu DPIA" | "pemicu terpenuhi di atas kertas; DPIA hampir pasti wajib — counsel konfirmasi ruang lingkup" (H-2) |
| R-6 | §4.4 Dasar | "kepentingan sah + pengecualian penegakan hukum" | Balik urutan: kepentingan sah + uji keseimbangan sebagai dasar utama; pengecualian sebagai kandidat (H-3) |
| R-7 | §4.4, §11-2 | Tinjauan 2 tahunan tanpa keluaran | Wajibkan produk keputusan tercatat (H-4) |
| R-8 | §4/§7/§11-3 | Tanpa two-phase/idempotensi/hold-ordering | Sisipkan spesifikasi CR-4 + CR-5 sebagai prasyarat §11-3 |
| R-9 | §11-5 | DSR tanpa triase SLA | Tambahkan triase per-hak 3x24 jam vs mengikuti PP (H-5) |
| R-10 | §10-B6 | "S3 versioning OFF" sebagai keadaan | Ubah menjadi instruksi verifikasi + prasyarat (H-6) |
| R-11 | Seluruh dokumen | "banding" | Ganti "pengajuan ulang/peninjauan ulang" kecuali proses banding formal diputuskan (M-1) |
| R-12 | §9 | "bertahan주기" | "bertahan mengikuti siklus backup" |

---

**Penutup review:** proposal dinilai bekerja dengan benar pada fakta, hukum, dan arah — 12 koreksi di atas membuatnya dapat disetujui bersyarat. Setelah CR-1–CR-5 + H-1–H-6 diserap dan D1–D5 dijawab counsel, kebijakan siap diimplementasikan sesuai §11 (dengan prasyarat §9 review ini).
