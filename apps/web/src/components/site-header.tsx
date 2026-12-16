import Link from 'next/link';
import { BrandLogo } from '@/components/brand-logo';
import { SearchLauncher } from '@/components/search/search-launcher';
import { ThemeSelector } from '@/components/theme-selector';
import { SiteHeaderMenu } from '@/components/site-header-menu';

export function SiteHeader() {
  return (
    <header className="sticky top-0 z-40 border-b border-outline-variant bg-surface/90 backdrop-blur">
      <div className="mx-auto flex h-14 w-full max-w-content items-center gap-3 px-4 sm:gap-5 sm:px-6">
        <Link href="/" className="flex items-center gap-2" aria-label="HiShumi beranda">
          <BrandLogo />
        </Link>
        <nav aria-label="Navigasi utama" className="hidden items-center gap-4 sm:flex">
          <Link
            href="/for-sale"
            className="text-sm font-medium text-ink-variant transition hover:text-ink"
          >
            For Sale
          </Link>
          <Link
            href="/auction"
            className="text-sm font-medium text-ink-variant transition hover:text-ink"
          >
            Lelang
          </Link>
          <Link
            href="/post"
            className="text-sm font-medium text-ink-variant transition hover:text-ink"
          >
            Post
          </Link>
        </nav>
        <div className="ml-auto">
          <SearchLauncher />
        </div>
        <ThemeSelector />
        <SiteHeaderMenu />
      </div>
    </header>
  );
}
