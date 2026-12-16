import type { Metadata } from 'next';
import Link from 'next/link';

// Batch 4 — Buyer Policy (Indonesian).
//
// Every rule below mirrors proven backend behavior (no promises invented):
// - roles: order rows are buyer<->seller with product snapshots
//   (`backend/internal/commerce/order/entity/order.go:63-85`)
// - payment windows per method class (`order_creation_service.go:190-224`):
//   instant (QRIS, e-wallet, kartu kredit) 15 mnt; VA bank 1 jam;
//   retail 6 jam; default 30 mnt; `payment_expires_at` is canonical
// - escrow = buyer-funded product+shipping base
//   (`canonical_finalization_service.go:117-123`); released on buyer
//   confirmation or auto-release 5 hari (`order.go:300`); one 3-day
//   extension inside the last 24 jam (`order.go:858-912`); an active case
//   only blocks completion/auto-release — escrow is NOT frozen
//   (`order/README.md:147-164`); release is final, no post-release refund
//   (`order/README.md:53-84`, `resolution_refund_recovery.go:196-201`)
// - shipping is seller-managed, ALL-IN tariff
//   (`seller_shipping_service.go:15-33`); ship deadline = paid_at +
//   preparation upper bound 3/7/15 hari (`order.go:406-438`) + 2-day grace
//   (`order.go:296`); proof required at ship time (`order.go:334-382`);
//   no courier-API tracking exists
// - cancel: pending->cancelled only; paid->cancelled forbidden
//   (`order.go:751-771`); overdue cancel by buyer/system past
//   ready_to_ship_by + grace with gateway refund
//   (`order_completion_service.go:959-1130`)
// - refund: shipped + escrow holding + no active case, nominal <= PD+S,
//   commission excluded (`refund_service.go:163-303`,
//   `refund_policy.go:1-68`); reversal via gateway
// - dispute: one case per order lifetime; buyer opens on shipped+holding
//   with >=1 evidence media of any kind (`resolution_service.go:165-235`);
//   seller has 24 jam (`resolution_case.go:170`); seller accept is always
//   full; reject/timeout goes to admin; admin decides full refund,
//   product-only refund, or release (`resolution_case.go:209-316`)
// - help: in-app tickets + support@hishumi.com; privacy@hishumi.com
//
// Deliberately absent: courier tracking, shipping insurance, refund
// timelines, escrow-freeze claims, mandatory unboxing video, refund->appeal
// claims, post-release refunds, fees, compensation.

export const metadata: Metadata = {
  title: 'Kebijakan Pembeli',
  description:
    'Kebijakan Pembeli HiShumi: memesan, membayar, escrow, pengiriman, pembatalan, refund, dan penyelesaian sengketa.',
  alternates: { canonical: '/buyer-policy' },
  openGraph: {
    type: 'website',
    url: '/buyer-policy',
    title: 'Kebijakan Pembeli — HiShumi',
    description:
      'Kebijakan Pembeli HiShumi: memesan, membayar, escrow, pengiriman, pembatalan, refund, dan penyelesaian sengketa.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Kebijakan Pembeli — HiShumi',
    description:
      'Kebijakan Pembeli HiShumi: memesan, membayar, escrow, pengiriman, pembatalan, refund, dan penyelesaian sengketa.',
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

export default function BuyerPolicyPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Kebijakan Pembeli</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Aturan pembelian di HiShumi mengikuti cara kerja sistem yang sebenarnya. HiShumi adalah
        platform jual beli ikan hias, khususnya ikan koi: jual beli terjadi antara pembeli dan
        penjual, dan HiShumi menyediakan platform beserta mekanisme pembayaran, pengiriman, dan
        penyelesaian sengketa di bawah ini.
      </p>

      <section aria-labelledby="buyer-roles" className="mt-8">
        <h2 id="buyer-roles" className="text-lg font-semibold text-ink">
          1. Peran Pembeli, Penjual, dan HiShumi
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Penjual menawarkan produk beserta harga, ketersediaan, dan estimasi persiapan. Pembeli
          memesan, membayar, dan mengonfirmasi penerimaan. HiShumi memfasilitasi transaksi melalui
          pembayaran pihak ketiga, penahanan dana (escrow), pencatatan pengiriman, serta mekanisme
          refund dan sengketa.
        </p>
      </section>

      <section aria-labelledby="buyer-order-pay" className="mt-8">
        <h2 id="buyer-order-pay" className="text-lg font-semibold text-ink">
          2. Memesan dan Membayar
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <p>
            Setelah checkout, selesaikan pembayaran melalui Midtrans sebelum batas waktu metode
            yang Anda pilih. Batas waktu dihitung sejak pesanan dibuat:
          </p>
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>QRIS, e-wallet, dan kartu kredit: 15 menit</li>
            <li>Transfer bank (virtual account): 1 jam</li>
            <li>Gerai retail: 6 jam</li>
            <li>Metode lain: 30 menit</li>
          </ul>
          <p className="mt-2">
            Pesanan yang melewati batas waktu batal otomatis dan tidak dapat dibayar lagi. Silakan
            buat pesanan baru bila masih membutuhkan produknya.
          </p>
        </div>
      </section>

      <section aria-labelledby="buyer-escrow" className="mt-8">
        <h2 id="buyer-escrow" className="text-lg font-semibold text-ink">
          3. Penahanan Dana (Escrow)
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Dana yang Anda bayarkan (pokok produk ditambah ongkos kirim) ditahan sistem sampai
          transaksi selesai. Dana dilepas kepada penjual ketika Anda menekan Terima Barang, atau
          otomatis 5 hari setelah barang dikirim. Anda dapat meminta satu kali perpanjangan 3
          hari bila diajukan pada 24 jam terakhir sebelum pelepasan otomatis. Selama sengketa
          (resolution case) aktif, penyelesaian otomatis ditunda sampai ada keputusan; dana tidak
          berpindah ke siapa pun sampai keputusan tersebut. Setelah dana dilepas, transaksi
          selesai dan tidak dapat di-refund.
        </p>
      </section>

      <section aria-labelledby="buyer-duties" className="mt-8">
        <h2 id="buyer-duties" className="text-lg font-semibold text-ink">
          4. Kewajiban Pembeli
        </h2>
        <div className="mt-2 text-sm leading-relaxed text-ink-variant">
          <ul className="mt-1 list-disc space-y-1 pl-5">
            <li>Cantumkan alamat pengiriman yang benar dan lengkap.</li>
            <li>Selesaikan pembayaran sebelum batas waktu metode yang dipilih.</li>
            <li>Periksa barang saat tiba dan tekan Terima Barang sebagai tanda persetujuan final.</li>
          </ul>
        </div>
      </section>

      <section aria-labelledby="buyer-shipping" className="mt-8">
        <h2 id="buyer-shipping" className="text-lg font-semibold text-ink">
          5. Pengiriman oleh Penjual
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pengiriman dikelola penjual dengan tarif all-in (ongkir dan pengemasan sudah termasuk).
          Penjual menyiapkan barang sesuai estimasi pada produk (1–3 hari, 4–7 hari, atau 8–15
          hari, dihitung batas atasnya) ditambah toleransi 2 hari, dan wajib mencantumkan bukti
          kirim yang valid (nomor resi, atau bukti manual) saat mengirim. Lacak status kiriman
          melalui situs atau aplikasi kurir yang tertera pada resi. HiShumi tidak menyediakan
          pelacakan kurir otomatis.
        </p>
      </section>

      <section aria-labelledby="buyer-cancel" className="mt-8">
        <h2 id="buyer-cancel" className="text-lg font-semibold text-ink">
          6. Pembatalan Pesanan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pesanan yang belum dibayar batal otomatis setelah melewati batas waktu pembayaran.
          Pesanan yang sudah dibayar tidak dapat dibatalkan sepihak. Bila penjual melewati batas
          siap kirim ditambah toleransi 2 hari, Anda (atau sistem) dapat membatalkan pesanan
          tersebut dan dana dikembalikan melalui mekanisme pembayaran.
        </p>
      </section>

      <section aria-labelledby="buyer-refund" className="mt-8">
        <h2 id="buyer-refund" className="text-lg font-semibold text-ink">
          7. Pengajuan Refund
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Refund hanya dapat diajukan untuk pesanan yang sudah dikirim, selama dana masih
          ditahan, dan tidak ada sengketa aktif atas pesanan tersebut. Nilai refund mencakup
          harga produk (ditambah ongkos kirim bila refund penuh); komisi platform bukan bagian
          refund. Dana dikembalikan melalui mekanisme pembayaran yang sama.
        </p>
      </section>

      <section aria-labelledby="buyer-dispute" className="mt-8">
        <h2 id="buyer-dispute" className="text-lg font-semibold text-ink">
          8. Penyelesaian Sengketa
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Bila ada masalah pada pesanan yang sudah dikirim dan dana masih ditahan, Anda dapat
          membuka satu kasus penyelesaian (resolution case) untuk pesanan tersebut, dengan
          melampirkan minimal satu bukti berupa foto atau video. Penjual memiliki waktu 24 jam
          untuk menanggapi: menyetujui refund penuh, atau menolak sehingga kasus diteruskan ke
          admin. Bila penjual tidak menanggapi, kasus otomatis diteruskan ke admin. Admin
          memutuskan salah satu dari: refund penuh (produk dan ongkir), refund harga produk saja,
          atau dana tetap dilepas kepada penjual. Keputusan admin bersifat final untuk pesanan
          tersebut.
        </p>
      </section>

      <section aria-labelledby="buyer-finality" className="mt-8">
        <h2 id="buyer-finality" className="text-lg font-semibold text-ink">
          9. Batasan Setelah Transaksi Selesai
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Transaksi yang sudah selesai — dana dilepas setelah konfirmasi, pelepasan otomatis,
          atau keputusan sengketa — bersifat final dan tidak dapat dibuka kembali.
        </p>
      </section>

      <section aria-labelledby="buyer-help" className="mt-8">
        <h2 id="buyer-help" className="text-lg font-semibold text-ink">
          10. Bantuan dan Pengaduan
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

      <section aria-labelledby="buyer-see-also" className="mt-8">
        <h2 id="buyer-see-also" className="text-lg font-semibold text-ink">
          Lihat juga
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          <Link href="/terms" className="font-medium text-ink underline transition hover:decoration-ink">
            Syarat &amp; Ketentuan
          </Link>{' '}
          mengatur hubungan umum, dan{' '}
          <Link href="/privacy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Privasi
          </Link>{' '}
          menjelaskan pengelolaan data Anda.
        </p>
      </section>
    </main>
  );
}
