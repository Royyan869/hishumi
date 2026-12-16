import type { Metadata } from 'next';
import Link from 'next/link';

// Batch 5 — Seller Policy (Indonesian).
//
// Every rule below mirrors proven backend behavior (no figures invented):
// - seller profile vs market authority are separate concepts; authority =
//   active account + seller profile + in-window subscription
//   (`backend/internal/platform/capability/market_authority.go:6-31`)
// - registration prerequisites are strict: verified email, username,
//   phone, primary address, seller profile
//   (`subscription/application/seller_onboarding_service.go:70-80`)
// - purchase/renewal is paid via Midtrans Snap with async webhook
//   activation; the subscription payment window is 24 jam
//   (`seller/delivery/http/seller_handler.go:607-652,796-815`)
// - renewal stacks onto the chain end; no window gate at initiate
//   (`subscription_payment_service.go:198-223`)
// - NO grace period: expired = expires_at <= now
//   (`subscription_repository_impl.go:436-460`)
// - expiry effects: scheduled auctions lapse, For Sale hides read-side,
//   running auctions continue, new checkout is blocked by Guard 6
//   (`seller_subscription_expired_handler.go:60-107`,
//   `order_creation_service.go:584-591`)
// - expiry scheduler ticks hourly with an H-7 reminder
//   (`seller_subscription_expiry_worker.go:17-20,176-178`)
// - subscription is non-refundable and revenue-backed
//   (`subscription/entity/subscription.go:21-30`)
// - shipping is seller-managed, ALL-IN tariff, proof required at ship time
//   (`seller_shipping_service.go:15-33`, `order.go:334-382`); no
//   courier-API tracking exists
// - payout: SELLER_PAYABLE -> withdrawal REQUESTED -> admin approve ->
//   PROCESSING -> settlement; reject -> FAILED with funds returned
//   (`withdraw_repository.go:17-36,83-133`); bank account must be
//   reviewed and default (`bank_account_repository.go:229-279`)
// - promotion mechanism exists (review-before-payment, 24h funding,
//   one slot per kind) but delivery gating and pricing are runtime
//   configuration — no CPM/budget figures are published here.
//
// Deliberately absent: the seed fee/duration figures as production
// pricing (the amount follows the active configuration shown in-app),
// payout timelines, courier tracking, insurance, SLA promises.

export const metadata: Metadata = {
  title: 'Kebijakan Penjual',
  description:
    'Kebijakan Penjual HiShumi: menjadi seller, langganan, listing, pesanan, pengiriman, payout, promosi, dan penindakan.',
  alternates: { canonical: '/seller-policy' },
  openGraph: {
    type: 'website',
    url: '/seller-policy',
    title: 'Kebijakan Penjual — HiShumi',
    description:
      'Kebijakan Penjual HiShumi: menjadi seller, langganan, listing, pesanan, pengiriman, payout, promosi, dan penindakan.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Kebijakan Penjual — HiShumi',
    description:
      'Kebijakan Penjual HiShumi: menjadi seller, langganan, listing, pesanan, pengiriman, payout, promosi, dan penindakan.',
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

export default function SellerPolicyPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Kebijakan Penjual</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Aturan berjualan di HiShumi mengikuti cara kerja sistem yang sebenarnya. Membuat profil
        penjual saja belum berarti Anda memegang hak berjualan: hak berjualan (market authority)
        berlaku bila akun Anda aktif, profil penjual tersedia, dan langganan berada dalam masa
        aktif.
      </p>

      <section aria-labelledby="seller-become" className="mt-8">
        <h2 id="seller-become" className="text-lg font-semibold text-ink">
          1. Menjadi Penjual
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pendaftaran penjual dilakukan melalui aplikasi. Sebelum membayar langganan, akun Anda
          harus memenuhi seluruh prasyarat: surel terverifikasi, username, nomor telepon, alamat
          utama, dan profil penjual (data toko). Pendaftaran yang belum lengkap tidak dapat
          melanjutkan ke pembayaran.
        </p>
      </section>

      <section aria-labelledby="seller-activation" className="mt-8">
        <h2 id="seller-activation" className="text-lg font-semibold text-ink">
          2. Aktivasi Hak Berjualan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Langganan dibayar melalui Midtrans dan diaktifkan setelah pembayaran terkonfirmasi oleh
          sistem (aktivasi tidak terjadi seketika saat tombol bayar ditekan). Pembayaran langganan
          memiliki batas waktu 24 jam. Hak berjualan aktif setelah langganan tercatat aktif pada
          akun yang memenuhi seluruh prasyarat.
        </p>
      </section>

      <section aria-labelledby="seller-subscription" className="mt-8">
        <h2 id="seller-subscription" className="text-lg font-semibold text-ink">
          3. Langganan dan Masa Aktif
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Langganan berlaku 365 hari. Biaya langganan mengikuti ketentuan aktif yang ditampilkan
          di aplikasi pada saat pembelian dan dapat berubah; biaya yang sudah dibayarkan tidak
          dapat dikembalikan (non-refundable). Sistem mengingatkan sebelum masa aktif berakhir.
        </p>
      </section>

      <section aria-labelledby="seller-renewal" className="mt-8">
        <h2 id="seller-renewal" className="text-lg font-semibold text-ink">
          4. Perpanjangan dan Kedaluwarsa
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Perpanjangan menumpuk di ujung masa aktif yang sedang berjalan, sehingga memperpanjang
          lebih awal tidak menghilangkan sisa masa aktif. Tidak ada masa tenggang: begitu masa
          aktif berakhir, hak berjualan berhenti. Lelang terjadwal ikut kedaluwarsa, produk For
          Sale disembunyikan dari katalog, dan checkout baru diblokir; lelang yang sedang berjalan
          tetap berlanjut sampai selesai.
        </p>
      </section>

      <section aria-labelledby="seller-honesty" className="mt-8">
        <h2 id="seller-honesty" className="text-lg font-semibold text-ink">
          5. Kejujuran Informasi Produk
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Cantumkan deskripsi, foto, dan kondisi ikan sejujur-jujurnya. Informasi yang
          menyesatkan dapat dilaporkan pembeli, ditindak melalui moderasi, dan berujung pada
          pembatasan hingga pemblokiran akun setelah peninjauan.
        </p>
      </section>

      <section aria-labelledby="seller-listing" className="mt-8">
        <h2 id="seller-listing" className="text-lg font-semibold text-ink">
          6. Harga, Ketersediaan, dan Listing
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Patuhi harga dan ketersediaan yang tercantum pada setiap listing. Satu produk hanya
          dapat ditawarkan pada satu permukaan dalam satu waktu (For Sale atau lelang). Jaga
          listing tetap mutakhir; produk yang tidak lagi tersedia wajib dinonaktifkan agar tidak
          dapat dipesan.
        </p>
      </section>

      <section aria-labelledby="seller-orders" className="mt-8">
        <h2 id="seller-orders" className="text-lg font-semibold text-ink">
          7. Pemrosesan Pesanan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Siapkan barang sesuai estimasi pada produk (batas atas 3, 7, atau 15 hari) ditambah
          toleransi 2 hari. Bila melewati batas siap kirim ditambah toleransi, pembeli atau sistem
          dapat membatalkan pesanan dan dana dikembalikan kepada pembeli. Tanggapi kasus
          penyelesaian dalam 24 jam: menyetujui berarti refund penuh kepada pembeli; menolak atau
          tidak menanggapi meneruskan kasus ke admin.
        </p>
      </section>

      <section aria-labelledby="seller-shipping" className="mt-8">
        <h2 id="seller-shipping" className="text-lg font-semibold text-ink">
          8. Pengiriman dan Bukti Pengiriman
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pengiriman dikelola penjual dengan tarif all-in (ongkir dan pengemasan sudah termasuk).
          Saat mengirim, cantumkan bukti yang valid: nomor resi untuk pengiriman kurir, atau
          bukti pengiriman untuk pengiriman manual. HiShumi tidak menyediakan pelacakan kurir
          otomatis; pembeli melacak melalui situs atau aplikasi kurir yang tertera pada resi.
        </p>
      </section>

      <section aria-labelledby="seller-payout" className="mt-8">
        <h2 id="seller-payout" className="text-lg font-semibold text-ink">
          9. Penyelesaian Transaksi dan Payout
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Dana transaksi yang selesai masuk ke saldo penjual. Penarikan diajukan melalui aplikasi
          ke rekening bank yang sudah terverifikasi dan dijadikan utama; pengajuan ditinjau admin
          sebelum diteruskan ke penyedia payout. Pengajuan yang ditolak mengembalikan dana ke
          saldo. Penarikan yang gagal karena kendala teknis dapat dicoba ulang sesuai statusnya.
        </p>
      </section>

      <section aria-labelledby="seller-enforcement" className="mt-8">
        <h2 id="seller-enforcement" className="text-lg font-semibold text-ink">
          10. Pelanggaran, Moderasi, dan Banding
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pelanggaran — termasuk informasi palsu, penipuan, dan pelanggaran hak kekayaan
          intelektual — ditindak melalui laporan, moderasi, pembatasan layanan, penangguhan, atau
          pemblokiran akun. Keputusan penindakan moderasi dapat diajukan banding melalui
          mekanisme banding yang tersedia.
        </p>
      </section>

      <section aria-labelledby="seller-promotion" className="mt-8">
        <h2 id="seller-promotion" className="text-lg font-semibold text-ink">
          11. Promosi
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          HiShumi menyediakan fitur promosi berbayar melalui aplikasi. Setiap promosi melewati
          peninjauan admin sebelum dapat didanai dan ditayangkan; detail biaya, masa tayang, dan
          ketersediaan mengikuti informasi pada aplikasi saat pengajuan. Promosi yang ditolak
          tidak menempati slot dan dapat diajukan ulang sebagai pengajuan baru.
        </p>
      </section>

      <section aria-labelledby="seller-help" className="mt-8">
        <h2 id="seller-help" className="text-lg font-semibold text-ink">
          12. Bantuan dan Pengaduan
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

      <section aria-labelledby="seller-see-also" className="mt-8">
        <h2 id="seller-see-also" className="text-lg font-semibold text-ink">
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
          menjelaskan sisi pembeli, dan{' '}
          <Link href="/privacy" className="font-medium text-ink underline transition hover:decoration-ink">
            Kebijakan Privasi
          </Link>{' '}
          menjelaskan pengelolaan data Anda.
        </p>
      </section>
    </main>
  );
}
