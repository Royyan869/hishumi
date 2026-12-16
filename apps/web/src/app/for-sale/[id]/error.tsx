'use client';

export default function ForSaleError({
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <main className="mx-auto flex min-h-[60vh] w-full max-w-content flex-col items-center justify-center gap-4 px-6 text-center">
      <h1 className="text-2xl font-bold">Gagal memuat produk</h1>
      <p className="max-w-md text-sm text-ink-variant">
        Terjadi masalah saat menghubungi server HiShumi. Silakan coba lagi.
      </p>
      <button
        type="button"
        onClick={reset}
        className="inline-flex h-11 items-center justify-center rounded-button bg-brand-primary px-6 text-sm font-semibold text-white transition hover:opacity-90"
      >
        Coba lagi
      </button>
    </main>
  );
}
