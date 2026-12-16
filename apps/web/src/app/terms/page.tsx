import type { Metadata } from 'next';
import Link from 'next/link';

// Batch 3C — public Terms & Conditions (Indonesian).
//
// Copy authority: the canonical in-app document
// (`apps/mobile/lib/l10n/app_id.arb`, keys `terms*`, version 2026-12-16).
// This page renders the same section copy; parity is enforced by
// `test/legal-parity.test.mjs` (web TSX vs mobile ARB, normalized).
// Document version: 2026-12-16 ("Versi 2026-12-16") — identical to the
// bundled in-app text and to `kTermsDocumentVersion` sent at registration.
// Backend acceptance stays dormant until the Owner activates
// `terms_active_version`; nothing on this page claims otherwise.

export const metadata: Metadata = {
  title: 'Syarat & Ketentuan',
  description:
    'Syarat & Ketentuan HiShumi: penerimaan, akun, transaksi, konten, pembayaran, penindakan, perubahan, tanggung jawab, dan kontak.',
  alternates: { canonical: '/terms' },
  openGraph: {
    type: 'website',
    url: '/terms',
    title: 'Syarat & Ketentuan — HiShumi',
    description:
      'Syarat & Ketentuan HiShumi: penerimaan, akun, transaksi, konten, pembayaran, penindakan, perubahan, tanggung jawab, dan kontak.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Syarat & Ketentuan — HiShumi',
    description:
      'Syarat & Ketentuan HiShumi: penerimaan, akun, transaksi, konten, pembayaran, penindakan, perubahan, tanggung jawab, dan kontak.',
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

export default function TermsPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Syarat &amp; Ketentuan</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Versi 2026-12-16 — Terakhir diperbarui: 16 Desember 2026
      </p>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Harap baca Syarat &amp; Ketentuan ini dengan saksama sebelum menggunakan HiShumi. HiShumi
        adalah platform jual beli ikan hias, khususnya ikan koi, yang dioperasikan oleh PT LABUDA.
        Dengan membuat akun atau menggunakan layanan, Anda menyetujui Syarat versi
        ini.
      </p>

      <section aria-labelledby="terms-acceptance" className="mt-8">
        <h2 id="terms-acceptance" className="text-lg font-semibold text-ink">
          1. Penerimaan &amp; Pencatatan Persetujuan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Dengan membuat akun atau menggunakan HiShumi, Anda menyatakan setuju dan terikat pada
          Syarat versi ini. Saat mendaftar, Anda diminta menyetujui Syarat yang ditampilkan;
          persetujuan tersebut dicatat beserta versi dokumennya. Anda dapat membaca dokumen ini
          kapan saja sebelum menyetujui.
        </p>
      </section>

      <section aria-labelledby="terms-use" className="mt-8">
        <h2 id="terms-use" className="text-lg font-semibold text-ink">
          2. Penggunaan Layanan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          HiShumi memberi Anda hak pribadi, terbatas, dan dapat dicabut untuk menggunakan layanan
          sesuai Syarat ini. Dilarang menyalin massal, mengikis (scraping), atau mereproduksi
          konten platform di luar penggunaan wajar, serta dilarang memindahtangankan akun kepada
          pihak lain.
        </p>
      </section>

      <section aria-labelledby="terms-account" className="mt-8">
        <h2 id="terms-account" className="text-lg font-semibold text-ink">
          3. Akun Pengguna
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Anda wajib menjaga kerahasiaan kredensial akun dan segera memberitahu kami bila menduga
          ada akses tanpa izin. Anda bertanggung jawab atas aktivitas yang terjadi pada akun Anda,
          kecuali terbukti terjadi di luar kendali wajar Anda.
        </p>
      </section>

      <section aria-labelledby="terms-content" className="mt-8">
        <h2 id="terms-content" className="text-lg font-semibold text-ink">
          4. Konten Pengguna
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Anda tetap pemilik konten yang Anda unggah. Dengan mengunggah konten, Anda memberi
          HiShumi lisensi non-eksklusif untuk menampilkan, menyimpan, dan memoderasi konten
          tersebut di platform selama konten tersedia. Lisensi ini berakhir bila konten dihapus,
          tunduk pada ketentuan penyimpanan data kami.
        </p>
      </section>

      <section aria-labelledby="terms-prohibited" className="mt-8">
        <h2 id="terms-prohibited" className="text-lg font-semibold text-ink">
          5. Aktivitas yang Dilarang
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>Anda tidak boleh menggunakan HiShumi untuk:</p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Memposting konten ilegal, berbahaya, atau menyinggung</li>
            <li>Meniru orang lain atau memberikan informasi palsu</li>
            <li>Melakukan transaksi penipuan</li>
            <li>Melanggar hak kekayaan intelektual</li>
            <li>Melecehkan atau merugikan pengguna lain</li>
          </ul>
          <p className="mt-2">
            Pelanggaran dapat ditindak melalui laporan pengguna, moderasi, pembatasan layanan,
            penangguhan, atau pemblokiran akun.
          </p>
        </div>
      </section>

      <section aria-labelledby="terms-transactions" className="mt-8">
        <h2 id="terms-transactions" className="text-lg font-semibold text-ink">
          6. Transaksi
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Jual beli di HiShumi terjadi antara pembeli dan penjual; HiShumi menyediakan platform.
          Penjual bertanggung jawab atas kebenaran deskripsi, harga, dan ketersediaan, serta
          pengiriman tepat waktu dengan bukti pengiriman yang valid. Pembeli wajib memberikan data
          yang benar, menyelesaikan pembayaran, dan mengonfirmasi penerimaan. Perselisihan
          diselesaikan melalui mekanisme resolusi dan pelaporan di aplikasi.
        </p>
      </section>

      <section aria-labelledby="terms-payment" className="mt-8">
        <h2 id="terms-payment" className="text-lg font-semibold text-ink">
          7. Syarat Pembayaran
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pembayaran diproses oleh penyedia pihak ketiga (Midtrans). HiShumi tidak meminta atau
          menyimpan data kartu pembayaran pada sistem akun.
        </p>
      </section>

      <section aria-labelledby="terms-seller" className="mt-8">
        <h2 id="terms-seller" className="text-lg font-semibold text-ink">
          8. Kewajiban Penjual
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>Penjual wajib:</p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Memberikan deskripsi produk yang jujur</li>
            <li>Mematuhi harga dan ketersediaan yang tercantum</li>
            <li>Mengirim barang tepat waktu dengan bukti pengiriman yang valid</li>
            <li>Mematuhi hukum dan peraturan yang berlaku</li>
          </ul>
          <p className="mt-2">
            Pelanggaran dapat berujung pada peringatan, pembatasan, penangguhan, atau pemblokiran
            setelah peninjauan.
          </p>
        </div>
      </section>

      <section aria-labelledby="terms-buyer" className="mt-8">
        <h2 id="terms-buyer" className="text-lg font-semibold text-ink">
          9. Kewajiban Pembeli
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>Pembeli wajib:</p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Memberikan informasi pengiriman yang benar</li>
            <li>Menyelesaikan pembayaran atas barang yang dibeli</li>
            <li>Mengonfirmasi penerimaan barang</li>
            <li>Menyampaikan kendala melalui mekanisme resolusi di aplikasi</li>
            <li>Memberikan penilaian sesuai pengalaman bertransaksi</li>
          </ul>
        </div>
      </section>

      <section aria-labelledby="terms-ip" className="mt-8">
        <h2 id="terms-ip" className="text-lg font-semibold text-ink">
          10. Kekayaan Intelektual
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Platform HiShumi (nama, logo, desain, dan tampilan) dilindungi dan tetap milik HiShumi
          atau pemberi lisensinya. Konten yang Anda unggah tetap milik Anda sesuai pasal 4.
        </p>
      </section>

      <section aria-labelledby="terms-liability" className="mt-8">
        <h2 id="terms-liability" className="text-lg font-semibold text-ink">
          11. Batasan Tanggung Jawab
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Sejauh diizinkan oleh hukum yang berlaku, HiShumi tidak bertanggung jawab atas kerugian
          tidak langsung yang timbul dari penggunaan layanan. Tidak ada ketentuan ini yang
          mengesampingkan hak konsumen yang dijamin peraturan perundang-undangan.
        </p>
      </section>

      <section aria-labelledby="terms-changes" className="mt-8">
        <h2 id="terms-changes" className="text-lg font-semibold text-ink">
          12. Perubahan Syarat
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Syarat ini berversi. Perubahan material diumumkan secara wajar beserta versi dan tanggal
          berlakunya; penggunaan lanjutan setelah tanggal berlaku merupakan persetujuan atas versi
          baru.
        </p>
      </section>

      <section aria-labelledby="terms-enforcement" className="mt-8">
        <h2 id="terms-enforcement" className="text-lg font-semibold text-ink">
          13. Penangguhan, Pemblokiran, dan Banding
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          HiShumi dapat membatasi, menangguhkan, atau memblokir akun yang melanggar Syarat ini
          atau merugikan pengguna lain. Keputusan penindakan moderasi dapat diajukan banding
          melalui mekanisme banding yang tersedia.
        </p>
      </section>

      <section aria-labelledby="terms-law" className="mt-8">
        <h2 id="terms-law" className="text-lg font-semibold text-ink">
          14. Hukum yang Berlaku
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Syarat ini diatur dan ditafsirkan menurut hukum Indonesia. Perselisihan diselesaikan
          terlebih dahulu secara musyawarah; bila tidak tercapai, mengikuti ketentuan peraturan
          perundang-undangan yang berlaku.
        </p>
      </section>

      <section aria-labelledby="terms-contact" className="mt-8">
        <h2 id="terms-contact" className="text-lg font-semibold text-ink">
          15. Informasi Kontak
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          PT LABUDA CIPTA ABADI — Bojonegoro, Kedu, Temanggung, Jawa Tengah. Bantuan dan
          pengaduan: <MailLink address="support@hishumi.com" />. Privasi dan data pribadi:{' '}
          <MailLink address="privacy@hishumi.com" />. Anda juga dapat menghubungi kami melalui
          Bantuan &amp; Dukungan di aplikasi.
        </p>
      </section>

      <section aria-labelledby="terms-see-also" className="mt-8">
        <h2 id="terms-see-also" className="text-lg font-semibold text-ink">
          Lihat juga
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          <Link href="/privacy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Privasi
          </Link>{' '}
          menjelaskan data yang kami kumpulkan dan hak Anda. Butuh bantuan? Kunjungi{' '}
          <Link href="/support" className="font-medium text-ink underline transition hover:decoration-ink">
            Pusat Bantuan
          </Link>
          .
        </p>
      </section>
    </main>
  );
}
