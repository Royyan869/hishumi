import type { Metadata } from 'next';
import Link from 'next/link';

// Batch 6 — Auction Rules (Indonesian).
//
// Every rule below mirrors proven backend behavior (no figures invented):
// - one product, one surface (for_sale XOR auction)
//   (`direct_sql_selling_surface_exclusivity_test.go:67-71`)
// - lifecycle scheduled->active->waiting_settlement->ended; cancelled
//   terminal; lapsed; ended->scheduled only via relist
//   (`auction/entity/auction.go:59-96,127-145,702-729`)
// - open bid = start_price >= 0; increment > 0; minimum = start_price with
//   no bids else current_bid + increment
//   (`000001_canonical_schema.up.sql:679-680`, `auction.go:832-840,867-870`)
// - bids only when active and before end_at; seller cannot bid
//   (`auction.go:850-864`)
// - Buy Now optional (NULL = none); floor >= start + increment
//   (`000001_canonical_schema.up.sql:681`, `auction_service.go:489-493`);
//   BIN checkout -> waiting_settlement with settlement_method=buy_now
//   (`order_handler.go:1351-1405`, `auction.go:554-563`)
// - seller-chosen end_at; duration 1 minute .. 96 hours
//   (`auction_timing_policy.go:8-17,111-134`); scheduled start in the
//   future within 30 days (`:28-39,140-171`)
// - anti-sniping: bid in the last 5 minutes extends EndAt by 5 minutes,
//   total at most 30 minutes, never past StartAt + 96 hours
//   (`auction_timing_policy.go:19-26`, `auction.go:889-919`)
// - winner = highest bidder (current_winner_id); BIN records no winner;
//   settlement_method tells them apart (`auction.go:98-117`)
// - winner must check out via POST /orders source_type=auction; the order
//   price token must equal the winning bid
//   (`order_handler.go:1274-1347`, `auction.go:345-346`)
// - canonical settlement deadline = end_at + 24 hours, derived
//   (`auction.go:565-577`); after winner checkout the order's own payment
//   window applies (`order_creation_service.go:809-849`)
// - missed settlement reschedules automatically: bids/winner/order reset,
//   bid history kept (`auction_settlement_worker.go:333-437`,
//   `auction.go:618-645`)
// - post-shipping payment failure records buyer_bnr + restriction and
//   reschedules; failed BIN only releases back to market
//   (`order_completion_service.go:1527-1608`)
// - penalties are account restrictions only (escalating durations),
//   no money fines
//   (`commercegov.go:8-12,60-71,136-198`)
// - seller cancel: scheduled always; active only with zero bids; never
//   from waiting_settlement/ended/lapsed (`auction.go:789-801,921-932`)
// - mobile labels reused: Bid Terbuka, Kenaikan Bid, Beli Sekarang,
//   Pasang Bid, Bid Menang (`app_id.arb:3243-3246,3253,3368`)
//
// Deliberately absent: bid-as-purchase claims, bid/KYC-accumulation
// claims, money fines, auction fees or guarantees, BIN on every auction,
// invented durations/deadlines, refunds or cancellations outside the
// state machine.

export const metadata: Metadata = {
  title: 'Aturan Lelang',
  description:
    'Aturan Lelang HiShumi: cara menawar, kenaikan bid, Beli Sekarang, penutupan, pemenang, pembayaran, dan pelanggaran.',
  alternates: { canonical: '/auction-rules' },
  openGraph: {
    type: 'website',
    url: '/auction-rules',
    title: 'Aturan Lelang — HiShumi',
    description:
      'Aturan Lelang HiShumi: cara menawar, kenaikan bid, Beli Sekarang, penutupan, pemenang, pembayaran, dan pelanggaran.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Aturan Lelang — HiShumi',
    description:
      'Aturan Lelang HiShumi: cara menawar, kenaikan bid, Beli Sekarang, penutupan, pemenang, pembayaran, dan pelanggaran.',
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

export default function AuctionRulesPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Aturan Lelang</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Lelang HiShumi mempertemukan penawaran para pembeli atas satu produk dalam waktu yang
        ditentukan. Satu produk hanya dapat berada pada satu permukaan dalam satu waktu: For Sale
        atau lelang, tidak keduanya. Memasang bid bukan pembelian yang selesai — pemenang wajib
        menyelesaikan checkout dan pembayaran agar transaksi terjadi.
      </p>

      <section aria-labelledby="auction-how" className="mt-8">
        <h2 id="auction-how" className="text-lg font-semibold text-ink">
          1. Cara Kerja Lelang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Penjual membuka lelang dengan harga pembuka (Bid Terbuka), kelipatan kenaikan (Kenaikan
          Bid), dan waktu berakhir. Peserta memasang bid selama lelang berstatus aktif dan sebelum
          waktu berakhir. Saat berakhir, penawar tertinggi menjadi pemenang dan wajib
          menyelesaikan pembayaran; bila tidak, lelang dijadwalkan ulang ke pasar.
        </p>
      </section>

      <section aria-labelledby="auction-who" className="mt-8">
        <h2 id="auction-who" className="text-lg font-semibold text-ink">
          2. Mengikuti Lelang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Lelang dapat dilihat siapa pun, tetapi memasang bid memerlukan akun yang login.
          Penjual tidak dapat menawar lelangnya sendiri. Pastikan akun Anda dalam keadaan baik
          karena pelanggaran berulang membatasi akses lelang Anda.
        </p>
      </section>

      <section aria-labelledby="auction-price" className="mt-8">
        <h2 id="auction-price" className="text-lg font-semibold text-ink">
          3. Harga Pembukaan dan Kenaikan Bid
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Setiap lelang mencantumkan Bid Terbuka dan Kenaikan Bid yang ditetapkan penjual. Bid
          terendah yang diterima mengikuti aturan minimum yang tampil pada lelang: sebesar harga
          pembuka bila belum ada bid, atau sebesar bid tertinggi saat ini ditambah Kenaikan Bid
          bila sudah ada bid. Bid di bawah minimum ditolak sistem.
        </p>
      </section>

      <section aria-labelledby="auction-bid" className="mt-8">
        <h2 id="auction-bid" className="text-lg font-semibold text-ink">
          4. Penawaran dan Validasi
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Bid hanya diterima selama lelang aktif dan sebelum waktu berakhir. Setiap bid tercatat
          dalam Riwayat Bid beserta penawarnya. Bid yang masuk menempatkan Anda sebagai calon
          pemenang sampai ada bid yang lebih tinggi; posisi tertinggi dapat berubah sewaktu-waktu
          selama lelang berjalan.
        </p>
      </section>

      <section aria-labelledby="auction-bin" className="mt-8">
        <h2 id="auction-bin" className="text-lg font-semibold text-ink">
          5. Beli Sekarang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Sebagian lelang menyediakan harga Beli Sekarang; sebagian lainnya tidak. Bila tersedia,
          harga Beli Sekarang sekurang-kurangnya sebesar harga pembuka ditambah Kenaikan Bid.
          Mengambil Beli Sekarang langsung mengakhiri perebutan dan membawa Anda ke checkout
          tanpa melalui penentuan pemenang bid.
        </p>
      </section>

      <section aria-labelledby="auction-close" className="mt-8">
        <h2 id="auction-close" className="text-lg font-semibold text-ink">
          6. Durasi dan Anti-Sniping
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Durasi lelang ditetapkan penjual antara 1 menit sampai 96 jam, dengan jadwal mulai yang
          dapat langsung tayang atau dijadwalkan paling lambat 30 hari ke depan. Bid yang masuk
          pada 5 menit terakhir memperpanjang waktu berakhir selama 5 menit, dengan total
          perpanjangan maksimal 30 menit dan tidak pernah melewati batas 96 jam sejak mulai.
        </p>
      </section>

      <section aria-labelledby="auction-winner" className="mt-8">
        <h2 id="auction-winner" className="text-lg font-semibold text-ink">
          7. Penentuan Pemenang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pemenang adalah penawar tertinggi (Bid Menang) saat waktu berakhir. Lelang yang
          berakhir tanpa bid yang memenuhi syarat dinyatakan tanpa pemenang.
        </p>
      </section>

      <section aria-labelledby="auction-obligation" className="mt-8">
        <h2 id="auction-obligation" className="text-lg font-semibold text-ink">
          8. Kewajiban Pemenang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pemenang wajib menyelesaikan checkout melalui pesanan lelang dengan nilai persis
          sebesar bid kemenangannya. Bid yang menang tanpa penyelesaian pembayaran dicatat
          sebagai pelanggaran dan berujung pada pembatasan akun.
        </p>
      </section>

      <section aria-labelledby="auction-deadline" className="mt-8">
        <h2 id="auction-deadline" className="text-lg font-semibold text-ink">
          9. Batas Waktu Pembayaran
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Setelah lelang berakhir, pemenang memiliki waktu sampai 24 jam setelah waktu berakhir
          untuk menyelesaikan pembayaran. Setelah checkout dibuat, berlaku batas waktu bayar
          pesanan tersebut. Kegagalan membayar berarti transaksi tidak terjadi.
        </p>
      </section>

      <section aria-labelledby="auction-reschedule" className="mt-8">
        <h2 id="auction-reschedule" className="text-lg font-semibold text-ink">
          10. Penjadwalan Ulang
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Bila pemenang tidak menyelesaikan pembayaran dalam batas waktu, lelang otomatis
          dijadwalkan ulang ke pasar: bid, pemenang, dan pesanan sebelumnya dihapus, sedangkan
          riwayat bid terdahulu tetap tersimpan sebagai catatan. Kegagalan mengambil Beli
          Sekarang hanya mengembalikan lelang ke pasar tanpa penalti.
        </p>
      </section>

      <section aria-labelledby="auction-cancel" className="mt-8">
        <h2 id="auction-cancel" className="text-lg font-semibold text-ink">
          11. Pembatalan dan Kondisi Khusus
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Penjual dapat membatalkan lelang terjadwal kapan saja, dan lelang aktif hanya selama
          belum ada bid yang masuk. Lelang yang sudah memasuki penyelesaian pembayaran,
          berakhir, atau kedaluwarsa tidak dapat dibatalkan melalui jalur penjual. Lelang yang
          tidak pernah tayang dinyatakan kedaluwarsa.
        </p>
      </section>

      <section aria-labelledby="auction-penalty" className="mt-8">
        <h2 id="auction-penalty" className="text-lg font-semibold text-ink">
          12. Pelanggaran dan Pembatasan Akun
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pemenang yang gagal membayar dicatat sebagai pelanggaran dan dikenai pembatasan akun
          yang bertingkat dan bertambah berat pada pelanggaran berulang. HiShumi tidak mengenakan
          denda uang atas pelanggaran lelang.
        </p>
      </section>

      <section aria-labelledby="auction-help" className="mt-8">
        <h2 id="auction-help" className="text-lg font-semibold text-ink">
          13. Bantuan dan Pengaduan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Kelola tiket bantuan melalui aplikasi HiShumi (Pengaturan → Dukungan &amp; Hukum →
          Tiket Saya), kirim pertanyaan dan pengaduan ke{' '}
          <MailLink address="support@hishumi.com" />, atau baca panduan di{' '}
          <Link href="/support" className="font-medium text-ink underline transition hover:decoration-ink">
            Pusat Bantuan
          </Link>
          . Permintaan privasi dan data pribadi: <MailLink address="privacy@hishumi.com" />.
        </p>
      </section>

      <section aria-labelledby="auction-see-also" className="mt-8">
        <h2 id="auction-see-also" className="text-lg font-semibold text-ink">
          Lihat juga
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          <Link href="/terms" className="font-medium text-ink underline transition hover:decoration-ink">
            Syarat &amp; Ketentuan
          </Link>{' '}
          mengatur hubungan umum,{' '}
          <Link href="/buyer-policy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Pembeli
          </Link>{' '}
          menjelaskan sisi pembeli,{' '}
          <Link href="/seller-policy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Penjual
          </Link>{' '}
          menjelaskan sisi penjual, dan{' '}
          <Link href="/privacy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Privasi
          </Link>{' '}
          menjelaskan pengelolaan data Anda.
        </p>
      </section>
    </main>
  );
}
