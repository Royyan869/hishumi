import type { Metadata } from 'next';

// Batch 2 — public help page (Owner decision, PENGEMBANGAN_WEB.MD §3.2).
//
// Provenance (read-only evidence, nothing invented):
// - Mobile Help Center is anonymous-readable (nullable reader):
//   `apps/mobile/lib/core/src/router/modules/support_module.dart:58-129`
// - Support tickets are login-gated (unauthenticated → sign-in):
//   `apps/mobile/lib/domains/user/profile/presentation/widgets/settings_support_section.dart:55-66`
//   labels: Pengaturan → "Dukungan & Hukum" → "Bantuan & Dukungan" / "Tiket Saya"
//   (`apps/mobile/lib/l10n/app_id.arb:136,140,144,4056`)
// - Report flow is login-gated, immutable, manually reviewed:
//   `backend/cmd/core_server/routes_core.go:1493-1509`,
//   `apps/mobile/lib/l10n/app_id.arb:5073-5078`
//   ("Laporkan" / "Kirim Laporan" / "Laporan Terkirim" / manual review)
// - Backend user ticket contract (login, owner-only):
//   `backend/cmd/core_server/routes_core.go:1528-1538`
//   (POST/GET /support/tickets, events, reopen, messages)
// - No proven app deep link exists for any support surface: the canonical
//   inbound map only admits /post, /for-sale, /auction, /profile
//   (`apps/mobile/lib/core/src/router/deep_link.dart:1-21`), so this page
//   gives honest in-app navigation steps and email channels instead of
//   inventing URLs or custom schemes.
// - Swagger `@contact.url` (value: the apex host + `/support`; see
//   `backend/cmd/core_server/main.go:35-37`) is a documentation contact
//   annotation, not a backend route; backend serves `/api/v1/*` while this
//   Next.js route serves the page — no collision, no metadata change.
//
// Deliberately absent: any web form, any claim that a ticket/report is
// created from this page, any ETA/SLA/operating-hours promise, any phone
// number, any deep-link/custom-scheme URL.

export const metadata: Metadata = {
  title: 'Bantuan & Dukungan',
  description:
    'Cara mendapatkan bantuan HiShumi: tiket bantuan melalui aplikasi, email support, pelaporan melalui aplikasi setelah login, dan email privasi.',
  alternates: { canonical: '/support' },
  openGraph: {
    type: 'website',
    url: '/support',
    title: 'Bantuan & Dukungan — HiShumi',
    description:
      'Cara mendapatkan bantuan HiShumi: tiket bantuan melalui aplikasi, email support, pelaporan melalui aplikasi setelah login, dan email privasi.',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Bantuan & Dukungan — HiShumi',
    description:
      'Cara mendapatkan bantuan HiShumi: tiket bantuan melalui aplikasi, email support, pelaporan melalui aplikasi setelah login, dan email privasi.',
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

export default function SupportPage() {
  return (
    <main className="mx-auto w-full max-w-prose px-4 py-10 sm:px-6">
      <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
      <h1 className="mt-1 text-2xl font-bold text-ink sm:text-3xl">Bantuan &amp; Dukungan</h1>
      <p className="mt-3 text-sm leading-relaxed text-ink-variant">
        Halaman ini dapat dibaca tanpa login. Di sini Anda dapat memahami cara mendapatkan bantuan,
        mengajukan pertanyaan, dan menyampaikan pengaduan melalui kanal resmi HiShumi.
      </p>

      <section aria-labelledby="support-help-center" className="mt-8">
        <h2 id="support-help-center" className="text-lg font-semibold text-ink">
          Pusat Bantuan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Informasi bantuan tersedia di halaman ini dan dapat dibaca oleh siapa pun. Untuk
          menindaklanjuti masalah akun atau transaksi, gunakan kanal resmi di bawah ini: tiket
          bantuan di aplikasi HiShumi atau email resmi HiShumi.
        </p>
      </section>

      <section aria-labelledby="support-account" className="mt-8">
        <h2 id="support-account" className="text-lg font-semibold text-ink">
          Pertanyaan dan bantuan akun/transaksi
        </h2>
        <ol className="mt-2 list-decimal space-y-2 pl-5 text-sm leading-relaxed text-ink-variant">
          <li>
            <span className="font-medium text-ink">Melalui aplikasi HiShumi.</span> Buka aplikasi,
            masuk ke Pengaturan, lalu pilih bagian “Dukungan &amp; Hukum”. Pilih “Bantuan &amp;
            Dukungan” untuk panduan, atau “Tiket Saya” untuk melihat dan mengelola tiket bantuan
            Anda. Mengelola tiket memerlukan login.
          </li>
          <li>
            <span className="font-medium text-ink">Melalui email.</span> Kirim pertanyaan atau
            pengaduan ke <MailLink address="support@hishumi.com" />.
          </li>
        </ol>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Setelah pengaduan dikirim melalui aplikasi, status dan informasi tindak lanjutnya dapat
          dilihat pada tiket tersebut di aplikasi.
        </p>
      </section>

      <section aria-labelledby="support-report" className="mt-8">
        <h2 id="support-report" className="text-lg font-semibold text-ink">
          Pelaporan konten atau penjual bermasalah
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Pelaporan konten atau penjual dilakukan melalui aplikasi HiShumi setelah Anda login,
          menggunakan tombol “Laporkan” yang tersedia pada konten atau profil terkait. Setiap
          laporan yang masuk akan ditinjau oleh tim kami. Website ini tidak menyediakan formulir
          laporan, dan laporan anonim tidak dapat dikirim dari website ini.
        </p>
      </section>

      <section aria-labelledby="support-privacy" className="mt-8">
        <h2 id="support-privacy" className="text-lg font-semibold text-ink">
          Privasi dan data pribadi
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Untuk permintaan terkait privasi dan data pribadi, hubungi{' '}
          <MailLink address="privacy@hishumi.com" />.
        </p>
      </section>

      <section aria-labelledby="support-confirmation" className="mt-8">
        <h2 id="support-confirmation" className="text-lg font-semibold text-ink">
          Konfirmasi pengaduan
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-ink-variant">
          Website ini hanya memuat informasi bantuan dan tidak membuat tiket atau laporan apa pun.
          Tiket bantuan hanya dibuat dan ditindaklanjuti melalui aplikasi HiShumi atau email resmi
          di atas.
        </p>
      </section>
    </main>
  );
}
