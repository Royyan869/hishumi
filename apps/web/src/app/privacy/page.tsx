import type { Metadata } from 'next';
import Link from 'next/link';

// Batch 3C — public Privacy Policy (Indonesian).
//
// Copy authority: the canonical in-app document
// (`apps/mobile/lib/l10n/app_id.arb`, keys `privacy*`, version 2026-12-16).
// This page renders the same section copy; parity is enforced by
// `test/legal-parity.test.mjs` (web TSX vs mobile ARB, normalized).
// Document version: 2026-12-16 ("Versi 2026-12-16"), mirrored in-app.
// Only practices actually implemented are stated: no retention figures,
// no automatic export/withdrawal/objection claims, no compliance claims,
// no age gate, no anti-fraud internals.

export const metadata: Metadata = {
  title: 'Kebijakan Privasi',
  description:
    'Kebijakan Privasi HiShumi: data yang dikumpulkan, tujuan, pembagian, keamanan, retensi, penghapusan akun, hak Anda, dan kontak.',
  alternates: { canonical: '/privacy' },
  openGraph: {
    type: 'website',
    url: '/privacy',
    title: 'Kebijakan Privasi — HiShumi',
    description:
      'Kebijakan Privasi HiShumi: data yang dikumpulkan, tujuan, pembagian, keamanan, retensi, penghapusan akun, hak Anda, dan kontak.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Kebijakan Privasi — HiShumi',
    description:
      'Kebijakan Privasi HiShumi: data yang dikumpulkan, tujuan, pembagian, keamanan, retensi, penghapusan akun, hak Anda, dan kontak.',
  },
};

function MailLink({ address }: { address: 'support@hishumi.com' | 'privacy@hishumi.com' }) {
  return (
    <a
      href={`mailto:${address}`}
      className="font-medium text-ink underline decoration-outline transition hover:decoration-ink"
    >
      {address}
    </a>
  );
}

export default function PrivacyPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Kebijakan Privasi</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Versi 2026-12-16 — Terakhir diperbarui: 16 Desember 2026
      </p>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Kebijakan ini menjelaskan data apa yang dikumpulkan HiShumi (PT LABUDA),
        untuk apa digunakan, dan hak Anda. Hanya praktik yang benar-benar kami lakukan yang
        dicantumkan di sini.
      </p>

      <section aria-labelledby="privacy-collect" className="mt-8">
        <h2 id="privacy-collect" className="text-lg font-semibold text-ink">
          1. Data yang Kami Kumpulkan
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>Data yang kami kumpulkan meliputi:</p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Identitas akun (nama, surel, nomor telepon, status verifikasi)</li>
            <li>Profil (avatar, bio, lokasi)</li>
            <li>
              Verifikasi identitas bila diperlukan (foto KTP dan swafoto; NIK disimpan
              terenkripsi)
            </li>
            <li>Rekening pembayaran (nama bank, nomor rekening, nama pemilik)</li>
            <li>Alamat dan koordinat</li>
            <li>Transaksi, pesan, dan ulasan</li>
            <li>Perangkat dan notifikasi (token perangkat, info aplikasi)</li>
            <li>Log sesi (jejak IP dan info agen-pengguna untuk keamanan)</li>
          </ul>
        </div>
      </section>

      <section aria-labelledby="privacy-use" className="mt-8">
        <h2 id="privacy-use" className="text-lg font-semibold text-ink">
          2. Tujuan Penggunaan Data
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>Kami menggunakan data untuk:</p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Mengoperasikan dan memelihara layanan</li>
            <li>Memproses transaksi dan menyampaikan informasi terkait</li>
            <li>Mengirim pemberitahuan teknis dan pesan dukungan</li>
            <li>Menanggapi pertanyaan dan pengaduan Anda</li>
            <li>Keamanan serta pencegahan penyalahgunaan</li>
            <li>Menjaga stabilitas aplikasi (termasuk pelaporan crash pada perangkat)</li>
          </ul>
        </div>
      </section>

      <section aria-labelledby="privacy-sharing" className="mt-8">
        <h2 id="privacy-sharing" className="text-lg font-semibold text-ink">
          3. Pembagian Data
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Data tampil kepada pengguna lain sesuai pengaturan publik (profil, produk, ulasan).
          Data diproses oleh kategori penyedia: penyimpanan cloud, notifikasi push, pembayaran,
          dan peta. Data dapat diungkap kepada penegak hukum bila diwajibkan peraturan
          perundang-undangan.
        </p>
      </section>

      <section aria-labelledby="privacy-security" className="mt-8">
        <h2 id="privacy-security" className="text-lg font-semibold text-ink">
          4. Keamanan Data
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          NIK disimpan terenkripsi; dokumen verifikasi disimpan di penyimpanan privat dengan
          akses terbatas; sesi akun yang dihapus dicabut. Namun, tidak ada sistem yang 100% aman.
        </p>
      </section>

      <section aria-labelledby="privacy-retention" className="mt-8">
        <h2 id="privacy-retention" className="text-lg font-semibold text-ink">
          5. Penyimpanan Data
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Data disimpan selama akun aktif dan selama diperlukan untuk layanan, transaksi,
          keuangan, hukum, atau keamanan. Kami tidak menetapkan batas waktu umum; bila ketentuan
          retensi spesifik ditetapkan, akan dicantumkan di sini.
        </p>
      </section>

      <section aria-labelledby="privacy-rights" className="mt-8">
        <h2 id="privacy-rights" className="text-lg font-semibold text-ink">
          6. Hak Anda
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Melalui aplikasi Anda dapat melihat dan mengoreksi profil serta menghapus akun.
          Permintaan terkait data pribadi dapat disampaikan ke{' '}
          <MailLink address="privacy@hishumi.com" />. Layanan ekspor portabel, penarikan
          persetujuan, dan keberatan pemrosesan otomatis belum tersedia. Menghapus akun akan
          menonaktifkan akun dan mencabut sesi; salinan data transaksi, identitas, dan keuangan
          dapat tersimpan selama diperlukan untuk kewajiban hukum, keuangan, atau keamanan.
        </p>
      </section>

      <section aria-labelledby="privacy-cookies" className="mt-8">
        <h2 id="privacy-cookies" className="text-lg font-semibold text-ink">
          7. Cookie &amp; Pelacakan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Website publik HiShumi tidak memakai cookie pelacakan dan tidak menyimpan sesi login;
          hanya preferensi tampilan yang tersimpan di perangkat Anda. Aplikasi memakai analitik
          dan pelaporan crash pada perangkat untuk stabilitas layanan.
        </p>
      </section>

      <section aria-labelledby="privacy-third-party" className="mt-8">
        <h2 id="privacy-third-party" className="text-lg font-semibold text-ink">
          8. Layanan Pihak Ketiga
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Tautan atau layanan pihak ketiga tunduk pada kebijakan masing-masing. Kategori penyedia
          yang memproses data tercantum pada pasal 3.
        </p>
      </section>

      <section aria-labelledby="privacy-children" className="mt-8">
        <h2 id="privacy-children" className="text-lg font-semibold text-ink">
          9. Layanan &amp; Anak
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          HiShumi ditujukan untuk pengguna umum dan tidak menyediakan verifikasi usia. Bila Anda
          mengetahui data anak diberikan tanpa dasar yang sah, hubungi{' '}
          <MailLink address="privacy@hishumi.com" />.
        </p>
      </section>

      <section aria-labelledby="privacy-transfers" className="mt-8">
        <h2 id="privacy-transfers" className="text-lg font-semibold text-ink">
          10. Transfer Lintas Negara
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Data dapat diproses di luar Indonesia, termasuk region penyimpanan ap-southeast-1
          (Singapura). Mekanisme pengamanan transfer tambahan belum ditetapkan; bagian ini
          diperbarui setelah peninjauan hukum.
        </p>
      </section>

      <section aria-labelledby="privacy-changes" className="mt-8">
        <h2 id="privacy-changes" className="text-lg font-semibold text-ink">
          11. Perubahan Kebijakan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Perubahan dipublikasikan di halaman ini beserta versi dan tanggalnya.
        </p>
      </section>

      <section aria-labelledby="privacy-contact" className="mt-8">
        <h2 id="privacy-contact" className="text-lg font-semibold text-ink">
          12. Hubungi Kami
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pengendali data: PT LABUDA CIPTA ABADI, Bojonegoro, Kedu, Temanggung, Jawa Tengah.
          Privasi: <MailLink address="privacy@hishumi.com" />. Bantuan umum:{' '}
          <MailLink address="support@hishumi.com" />.
        </p>
      </section>

      <section aria-labelledby="privacy-see-also" className="mt-8">
        <h2 id="privacy-see-also" className="text-lg font-semibold text-ink">
          Lihat juga
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          <Link href="/terms" className="font-medium text-ink underline transition hover:decoration-ink">
            Syarat &amp; Ketentuan
          </Link>{' '}
          mengatur penggunaan layanan. Butuh bantuan? Kunjungi{' '}
          <Link href="/support" className="font-medium text-ink underline transition hover:decoration-ink">
            Pusat Bantuan
          </Link>
          .
        </p>
      </section>
    </main>
  );
}
