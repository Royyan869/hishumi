import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
  title: 'Produk tidak ditemukan',
  robots: { index: false, follow: false },
};

export default function ForSaleNotFound() {
  return (
    <main className="mx-auto flex min-h-[60vh] w-full max-w-content flex-col items-center justify-center gap-4 px-6 text-center">
      <h1 className="text-2xl font-bold">Produk tidak ditemukan</h1>
      <p className="max-w-md text-sm text-ink-variant">
        Tautan mungkin salah, atau produk ini bersifat privat dan tidak tersedia untuk publik.
      </p>
      <Link
        href="/"
        className="inline-flex h-11 items-center justify-center rounded-button bg-brand-primary px-6 text-sm font-semibold text-white transition hover:opacity-90"
      >
        Kembali ke beranda
      </Link>
    </main>
  );
}
