import type { Metadata } from 'next';
import { fallbackSocialImage } from '@/lib/site-url';

// Public company/product profile for /about.
//
// Copy authority: `HiShumi_Investor_Pitch_Deck.docx` (slides 01–03 and team
// operator identity). Only the approved background, idea, and operator
// information is published here — no investor targets, market estimates,
// validation figures, business model, or feature promotion lists.

const DESCRIPTION =
  'Latar belakang, gagasan, dan pengelola HiShumi: platform social commerce untuk komunitas dan aktivitas jual-beli koi Indonesia.';

export const metadata: Metadata = {
  title: 'Tentang HiShumi',
  description: DESCRIPTION,
  alternates: { canonical: '/about' },
  openGraph: {
    type: 'website',
    url: '/about',
    title: 'Tentang HiShumi — HiShumi',
    description: DESCRIPTION,
    images: [{ url: fallbackSocialImage() }],
  },
  twitter: {
    card: 'summary_large_image',
    title: 'Tentang HiShumi — HiShumi',
    description: DESCRIPTION,
    images: [fallbackSocialImage()],
  },
};

export default function AboutPage() {
  return (
    <main>
      <section
        aria-labelledby="about-title"
        className="border-b border-outline-variant bg-surface-variant/50"
      >
        <div className="mx-auto w-full max-w-4xl px-4 py-12 sm:px-6 sm:py-16 lg:py-20">
          <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">HiShumi</p>
          <h1
            id="about-title"
            className="mt-2 text-3xl font-bold tracking-tight text-ink sm:text-4xl lg:text-5xl"
          >
            Tentang HiShumi
          </h1>
          <p className="mt-4 text-lg leading-relaxed text-ink-variant sm:text-xl">
            Menyatukan komunitas dan aktivitas jual-beli koi dalam satu ekosistem.
          </p>
        </div>
      </section>

      <div className="mx-auto w-full max-w-4xl px-4 py-10 sm:px-6 sm:py-14">
        <div className="divide-y divide-outline-variant">
          <section
            aria-labelledby="about-background"
            className="flex flex-col gap-4 py-8 first:pt-0 last:pb-0 sm:py-10"
          >
            <h2 id="about-background" className="text-xl font-semibold text-ink sm:text-2xl">
              Latar Belakang
            </h2>
            <div className="space-y-4 text-base leading-relaxed text-ink-variant">
              <p>
                Aktivitas komunitas, komunikasi, penemuan produk, dan transaksi koi masih tersebar
                di berbagai kanal. Berdasarkan riset terhadap perilaku komunitas, perjalanan dari
                menemukan koi hingga menyelesaikan transaksi sering melibatkan banyak platform dan
                komunikasi manual.
              </p>
              <ul className="list-disc space-y-3 pl-5 marker:text-outline">
                <li>
                  <span className="font-medium text-ink">
                    Alur penemuan hingga transaksi terfragmentasi.
                  </span>{' '}
                  Penemuan produk, tanya jawab, komunikasi, pembayaran, dan pengiriman dapat
                  berlangsung di kanal yang berbeda.
                </li>
                <li>
                  <span className="font-medium text-ink">
                    Informasi harga dan detail produk belum selalu tersedia.
                  </span>{' '}
                  Harga atau detail produk terkadang baru diberikan setelah calon pembeli
                  menghubungi penjual secara pribadi.
                </li>
                <li>
                  <span className="font-medium text-ink">Pengguna perlu berpindah kanal.</span>{' '}
                  Untuk menemukan produk dan berkomunikasi, pengguna harus berpindah antara satu
                  kanal dan kanal lain.
                </li>
              </ul>
            </div>
          </section>

          <section
            aria-labelledby="about-idea"
            className="flex flex-col gap-4 py-8 last:pb-0 sm:py-10"
          >
            <h2 id="about-idea" className="text-xl font-semibold text-ink sm:text-2xl">
              Gagasan HiShumi
            </h2>
            <div className="space-y-4 text-base leading-relaxed text-ink-variant">
              <p>
                HiShumi bukan sekadar marketplace yang ditambahkan fitur sosial. HiShumi dibangun
                sebagai social commerce yang berangkat dari perilaku dan kebutuhan komunitas koi.
              </p>
              <p>
                HiShumi adalah platform social commerce yang dirancang khusus untuk ekosistem koi.
                Platform ini menyatukan aktivitas komunitas, komunikasi, penemuan produk, dan
                transaksi dalam satu tempat.
              </p>
              <p>
                Gagasan utamanya adalah menyatukan aktivitas sosial dan komersial dalam satu
                platform. Pengguna dapat menemukan koi, berdiskusi, menghubungi pemilik, dan
                melanjutkan ke transaksi, sehingga interaksi sosial dan aktivitas jual-beli saling
                mendukung dalam perjalanan pengguna di HiShumi.
              </p>
            </div>
          </section>

          <section
            aria-labelledby="about-operator"
            className="flex flex-col gap-4 py-8 last:pb-0 sm:py-10"
          >
            <h2 id="about-operator" className="text-xl font-semibold text-ink sm:text-2xl">
              Pengelola
            </h2>
            <div className="space-y-4 text-base leading-relaxed text-ink-variant">
              <p>HiShumi dikelola oleh PT Labuda Cipta Abadi.</p>
              <div className="rounded-container border border-outline-variant bg-surface-variant/50 p-5 sm:p-6">
                <p className="text-xs font-medium uppercase tracking-wide text-ink-variant">
                  Perusahaan pengelola
                </p>
                <p className="mt-2 text-lg font-semibold text-ink">PT Labuda Cipta Abadi</p>
                <address className="mt-1 text-sm not-italic leading-relaxed text-ink-variant">
                  Bojonegoro, Kedu, Temanggung, Jawa Tengah
                </address>
              </div>
            </div>
          </section>
        </div>
      </div>
    </main>
  );
}
