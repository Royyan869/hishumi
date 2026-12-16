import 'dart:convert';
import 'dart:io';

/// A catalog message whose Indonesian template still reads as English.
class IdCatalogLanguageCandidate {
  const IdCatalogLanguageCandidate({required this.key, required this.value});

  final String key;
  final String value;
}

/// Reviewed values that are intentionally identical across locales.
///
/// Every entry is an explicit product decision (brand, acronym, canonical
/// resource noun, or a genuinely shared loanword). Anything not listed here
/// must read as Indonesian in `app_id.arb`.
const Map<String, String> idCatalogLanguageExemptions = <String, String>{
  // Canonical product vocabulary: these nouns are intentionally identical in
  // both locales (locked by the resource/share/report contract tests).
  'chat': 'canonical feature noun',
  'chatDetailTitle': 'canonical feature noun',
  'chatSupportLabel': 'canonical support noun',
  'creationTaskKindForSale': 'canonical resource noun',
  'discountAppliesAuction': 'canonical resource noun',
  'discountAppliesForSale': 'canonical resource noun',
  'discountSalesTypeForSale': 'canonical resource noun',
  'resourceTypeForSale': 'canonical resource noun',
  'sellerAnalyticsForSale': 'canonical resource noun',
  'marketplaceTabAuction': 'canonical marketplace tab noun',
  'auctionSettlementBid': 'canonical Bid noun',
  'paymentResultSupportAction': 'canonical support noun',
  'searchAuctionBidPrice': 'canonical Bid noun with placeholder',
  'shareDestinationInstagramStory': 'Instagram feature name',
};

/// Indonesian vocabulary markers. A value containing any of these is treated
/// as Indonesian, even when it also contains a loanword (e.g. "Beri Rating").
final RegExp _indonesianMarker = RegExp(
  r'\b(yang|dan|atau|tidak|belum|sudah|anda|saya|kami|kita|dia|mereka|dengan|'
  r'untuk|dari|pada|akan|harus|bisa|dapat|gagal|berhasil|silakan|mohon|tolong|'
  r'tunggu|memuat|kembali|tutup|buka|kirim|ubah|tambah|pilih|hapus|simpan|'
  r'batal|alamat|pesanan|pembayaran|pengiriman|produk|penawaran|harga|stok|'
  r'kategori|laporan|bantuan|akun|profil|pengaturan|notifikasi|pesan|unggah|'
  r'unduh|sedang|telah|masih|jika|apabila|karena|agar|saat|ketika|wajib|'
  r'diperlukan|kedaluwarsa|kadaluarsa|tersedia|terdaftar|terverifikasi|ditolak|'
  r'lokasi|izin|aktifkan|gunakan|fitur|coba|terjadi|kesalahan|jaringan|'
  r'terduga|dimuat|ambil|dapatkan|mendapatkan|melebihi|minimal|maksimal|jumlah|'
  r'saldo|rekening|penarikan|verifikasi|penerima|pengguna|pembatalan|'
  r'pengembalian|belanja|toko|penjual|pembeli|nomor|resi|bahasa|hari|jam|menit|'
  r'detik|minggu|bulan|tahun|tanggal|waktu|beranda|tawar|lelang|diskon|kupon|'
  r'pajak|biaya|ongkir|kurir|provinsi|kota|kecamatan|kelurahan|kode|pos|'
  r'telepon|surel|sandi|kata|nama|foto|dokumen|kamera|galeri|ulasan|peringkat|'
  r'komentar|bagikan|laporan|blokir|tarik|dompet|transaksi|banding|syarat|'
  r'privasi|kebijakan|versi|panduan|komunitas|pasar|katalog|beri|lihat|masuk|'
  r'keluar|daftar|lanjut|mulai|selesai|terima|tolak|pasang|atur|kelola|riwayat|'
  r'favorit|keranjang|beli|jual|lacak|balas|salin|ikuti|berhenti|suka|'
  r'penilaian|metode|rincian|halaman|tombol|menu|pilih|setiap|semua|beberapa|'
  r'lebih|paling|secara|sebagai|oleh|sampai|hingga|selama|sebelum|setelah|'
  r'supaya|kalau|tetapi|tapi|juga|serta|adalah|ada|ini|itu|atas|bawah|di|ke|'
  r'tentang|tambahan|opsional|kustom|contoh|keamanan|lanjutan|preferensi|'
  r'aplikasi|cara|membuat|berapa|lama|proses|meminta|menempatkan|klaim|sekarang|'
  r'koneksi|bermasalah|berakhir|tanpa|pemenang|tayangkan|menunggu|penyelesaian|'
  r'kamu|kenaikan|buat|publikasikan|perpanjang|langganan|jadi|dulu|habis|ganti|'
  r'tema|tawaran|negosiasi|terkirim|konfirmasi|lengkapi|muat|ulang|amankan|'
  r'kemenangan|keturunan|berdasarkan|pernyataan|jenis|kelamin|ukuran|diisi|'
  r'angka|bulat|melakukan|aktivitas|dibatasi|informasi|kontak|identitas|hubungi|'
  r'tim|tiket|mengunggah|tipe|penjualan|bukan|kepada|dalam|luar|antara|melalui|'
  r'terhadap|seperti|bagi|sebab|sementara|selagi|sejak|sesudah|kemudian|akhirnya|'
  r'namun|meskipun|walaupun|bahkan|hanya|saja|pula|pernah|segera|baru|sering|'
  r'jarang|selalu|biasanya|mungkin|pasti|boleh|mampu|perlu|penting|utama|khusus|'
  r'umum|pribadi|publik|resmi|beri|lihat|masuk|keluar|daftar|lanjut|mulai|'
  r'selesai|terima|tolak|pasang|atur|kelola|riwayat|favorit|keranjang|beli|jual|'
  r'lacak|balas|salin|ikuti|berhenti|suka|penilaian|metode|rincian|halaman|'
  r'tombol|menu|setiap|semua|beberapa|lebih|paling|secara|sebagai|oleh|sampai|'
  r'hingga|selama|sebelum|setelah|supaya|kalau|tetapi|tapi|juga|serta|adalah|ada|'
  r'bisa|dapat|akan|sudah|belum|tidak|harus|wajib|silakan|mohon|tolong|tunggu|'
  r'memuat|kembali|tutup|buka|kirim|ubah|tambah|pilih|hapus|simpan|batal|'
  r'disimpan|terakhir|sesi|artikel|populer|seluruh|antrian|kosong|penuh|target|'
  r'wilayah|kredit|menutup|langsung|aktif|hentikan|dihentikan|bayar|ceritakan|'
  r'pengalamanmu|alasan|nonaktivasi|berubah|pikiran|ikan|mati|sakit|rusak|cacat|'
  r'disetujui|dana|dikembalikan|butuh|tindakan|siap|ditarik|penghasilan|'
  r'pencairan|tingkat|pemenuhan|aksi|cepat|pastikan|terbaca|jelas|aktivasi|'
  r'pendaftaran|permintaan|ditugaskan|dilepas|prioritas|dukungan|hukum|tulis|'
  r'balasan|mengambil|istirahat|masalah|teknis|matikan|nyalakan|senter|layar|'
  r'kecepatan|putar|suara|berlaku|sisa|cek|lagi|apa|selanjutnya|pesan|obrolan|'
  r'pengalaman|ulasan|penilaian|terbaru|terlama|urutkan|saring|filter|semua|'
  r'terbuka|dihapus|cari|memeriksa|buang|perubahan|persentase|nilai|detail|'
  r'terlewati|sediakan|bukti|ajukan|sengketa|sangat|terlambat|melewati|estimasi|'
  r'lewat|pendapatan|bersih|setujui|tambahkan|catatan|dibatalkan|hp|dasbor|'
  r'ceritakan|sampul|kebun|avatar|permanen|lihat|selengkapnya|jelajahi|ditolak|'
  r'izinkan|menginisialisasi|kesalahan|gambar|lokasi|default|pangkas|cubit|'
  r'memperbesar|seret|menggeser|pemutaran|memutar|anggota|mencari|ketik|'
  r'pemeliharaan|sistem|eksternal|deskripsi|singkat|disetujui|visibilitas|publik|'
  r'peninjauan|keamanan|informasi|ketuk|terlampir|ditemukan|terlihat|judul|wajib|'
  r'memperbarui|ditandai|aman|pengikut|mengikuti|akses|kamera|pengaturan|pilihan|'
  r'konfirmasi|tanggal|kedaluwarsa|obrolan|percakapan|memulai|pratinjau|isi|'
  r'membalas|laporkan|tandai|kemarin|lampirkan|postingan|dipulihkan|pikirkan|'
  r'bagikan|tagar|masukkan|orang|peta|batalkan|pembukaan|paket|tertunda|dikirim|'
  r'dibayar|tayangan|perkiraan|anggaran|metode|pribadi|nomor|telepon|pegang|'
  r'pencarian|sebagian|pelecehan|penyalahgunaan|konten|terlarang|penipuan|'
  r'pelanggaran|terkonfirmasi|pindai|stan|cetak|kartu|sosial|pembelian|jadilah|'
  r'pertama|memberi|pengukuran|jujur|performa|metrik|klien|paparan|ditempatkan|'
  r'respons|analitik|kunjungi|simpan|kebijakan|privasi|data|pihak|ketiga|konteks|'
  r'masalahnya|sertakan|mencegah|pedoman|membutuhkan|membantu|menjaga|ditinjau|'
  r'penindakan|memerlukan|mengakibatkan|penghapusan|varietas|hasil|nonaktifkan|'
  r'menerima|maksimum|minimum|memproses|prasyarat|lanjutkan|mengisi|terautentikasi|'
  r'diaktifkan|melanjutkan|operasional|peningkatan|ringkasan|diarahkan|penyedia|'
  r'dinonaktifkan|konfigurasi|memahami|wewenang|dimulai|diblokir|tampilan|'
  r'pemasaran|statusnya|lahir|pengelolaan|tautan|disalin|tertaut|agen|melihat|'
  r'gagal|berhasil|dipilih|diubah|dihapus|ditambahkan|diperbarui|dikirim|diterima|'
  r'tersimpan|diunggah|diunduh|dibuka|ditutup|dibatalkan|ditolak|disetujui|bid|'
  r'status|email|terendah|kekayaan|intelektual|batasan|tanggung|jawab|lisensi|'
  r'penggunaan|marketplace|perdagangan|lengkap)\b',
  caseSensitive: false,
);

/// Strong English phrases. Checked BEFORE the Indonesian-marker exemption so a
/// mixed label such as "Buy Now Price (opsional)" is still caught.
final RegExp _strongEnglishPhrases = RegExp(
  r'\b(please|buy now|coming soon|are you sure|failed to|sign in|'
  r'sign out|log in|log out|view details|order details|total payment|'
  r'set as primary|add another|no bank account|no active|no expired|no inactive|'
  r'no messages|no items|no blocked|no categories)\b',
  caseSensitive: false,
);

/// English function words — the strongest signal that a value is a sentence.
final RegExp _englishFunctionWords = RegExp(
  r'\b(the|a|an|please|your|you|not|and|or|for|with|this|that|these|those|is|'
  r'are|was|were|to|of|in|on|from|by|at|as|if|it|its|be|been|has|have|had|'
  r'will|would|can|could|should|must|may|might|do|does|did|than|then|there|'
  r'here|when|where|which|who|what|how|why|all|any|some|yes|no|up|down|out|'
  r'over|under|again|more|most|other|such|only|own|same|so|too|very|just|now|'
  r'later|first|last)\b',
  caseSensitive: false,
);

/// English UI vocabulary that has a distinct Indonesian rendering. Shared
/// loanwords (status, email, total, info, detail, promo, bank, katalog,
/// subtotal, data, admin) are deliberately absent — they are legitimate.
const Set<String> _englishCoreWords = <String>{
  'settings',
  'profile',
  'order',
  'orders',
  'account',
  'payment',
  'payments',
  'seller',
  'buyer',
  'support',
  'search',
  'save',
  'cancel',
  'delete',
  'edit',
  'view',
  'loading',
  'failed',
  'failure',
  'success',
  'error',
  'next',
  'back',
  'close',
  'open',
  'done',
  'home',
  'feed',
  'chat',
  'message',
  'messages',
  'review',
  'reviews',
  'rating',
  'ratings',
  'follow',
  'following',
  'followers',
  'block',
  'report',
  'share',
  'upload',
  'download',
  'camera',
  'gallery',
  'address',
  'product',
  'products',
  'price',
  'quantity',
  'stock',
  'shipping',
  'courier',
  'wallet',
  'balance',
  'refund',
  'dispute',
  'auction',
  'bid',
  'promotion',
  'discount',
  'coupon',
  'tax',
  'fee',
  'store',
  'market',
  'community',
  'help',
  'guide',
  'terms',
  'privacy',
  'policy',
  'version',
  'notification',
  'notifications',
  'verification',
  'document',
  'documents',
  'photo',
  'photos',
  'username',
  'password',
  'phone',
  'item',
  'items',
  'none',
  'new',
  'active',
  'inactive',
  'pending',
  'approved',
  'rejected',
  'expired',
  'paid',
  'unpaid',
  'completed',
  'processing',
  'shipped',
  'delivered',
  'returned',
  'refunded',
  'today',
  'yesterday',
  'tomorrow',
  'week',
  'month',
  'year',
  'day',
  'days',
  'hour',
  'hours',
  'minute',
  'minutes',
  'second',
  'seconds',
  'ago',
  'update',
  'updates',
  'create',
  'add',
  'remove',
  'change',
  'choose',
  'select',
  'enter',
  'continue',
  'submit',
  'retry',
  'refresh',
  'copy',
  'sale',
  'details',
  'information',
  'available',
  'required',
  'unavailable',
  'configuration',
  'missing',
  'contact',
  'log',
  'sign',
  'incoming',
  'outgoing',
};

final RegExp _letters = RegExp(r'[A-Za-z]');
final RegExp _wordPattern = RegExp(r"[A-Za-z][A-Za-z'’-]*");

String _stripDynamicParts(String value) {
  return value
      .replaceAll(RegExp(r'\{[^}]*\}'), ' ')
      .replaceAll(RegExp(r'\$[A-Za-z_][A-Za-z0-9_]*'), ' ')
      .replaceAll(RegExp(r'https?://\S+'), ' ')
      .replaceAll(RegExp(r'[\w.+-]+@[\w.-]+'), ' ')
      .replaceAll('_', ' ')
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
}

/// True when a catalog value reads as English rather than Indonesian.
///
/// Deliberately conservative: a value with any Indonesian marker is accepted,
/// because mixed labels such as "Beri Rating" are valid Indonesian UI copy.
bool looksLikeEnglishValue(String raw) {
  final stripped = _stripDynamicParts(raw);
  if (stripped.isEmpty || !_letters.hasMatch(stripped)) return false;
  if (_strongEnglishPhrases.hasMatch(stripped)) return true;
  if (_indonesianMarker.hasMatch(stripped)) return false;

  final words = _wordPattern
      .allMatches(stripped)
      .map((match) => match.group(0)!)
      .toList();
  if (words.isEmpty) return false;
  // Acronyms / initialisms (KTP, NIK, COD, SKU) are not English sentences.
  if (words.every((word) => word == word.toUpperCase())) return false;

  final lower = stripped.toLowerCase();
  if (words.length == 1) {
    return _englishCoreWords.contains(lower);
  }
  if (words.length > 6) {
    // Long Indonesian paragraphs may legitimately carry canonical loanwords
    // ("Support", "For Sale", "Bid"). Only a real English function word marks
    // the value as untranslated.
    return _englishFunctionWords.hasMatch(lower);
  }
  if (_englishFunctionWords.hasMatch(lower)) return true;
  if (words.any((word) => _englishCoreWords.contains(word.toLowerCase()))) {
    return true;
  }
  // Multi-word values with no Indonesian marker and no known English token are
  // usually proper-noun phrases (courier/bank names). Flag them for an explicit
  // exemption decision rather than silently accepting them.
  return true;
}

List<IdCatalogLanguageCandidate> censusIdCatalogLanguage({String root = '.'}) {
  final raw = File('$root/lib/l10n/app_id.arb').readAsStringSync();
  final arb = jsonDecode(raw) as Map<String, dynamic>;
  final candidates = <IdCatalogLanguageCandidate>[];
  for (final entry in arb.entries) {
    if (entry.key.startsWith('@')) continue;
    if (idCatalogLanguageExemptions.containsKey(entry.key)) continue;
    final value = entry.value;
    if (value is! String) continue;
    if (!looksLikeEnglishValue(value)) continue;
    candidates.add(IdCatalogLanguageCandidate(key: entry.key, value: value));
  }
  candidates.sort((a, b) => a.key.compareTo(b.key));
  return candidates;
}
