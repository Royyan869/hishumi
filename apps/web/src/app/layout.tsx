import type { Metadata, Viewport } from 'next';
import Script from 'next/script';
import type { ReactNode } from 'react';
import { AppInstallBanner } from '@/components/app-install-banner';
import { SiteHeader } from '@/components/site-header';
import { SiteFooter } from '@/components/site-footer';
import { fallbackSocialImage, resolveSiteUrl } from '@/lib/site-url';
import { THEME_BOOTSTRAP_SCRIPT } from '@/lib/theme-config';
import './globals.css';

const ROOT_TITLE = 'HiShumi — Komunitas Koi Indonesia';
const ROOT_DESCRIPTION =
  'HiShumi Web: lihat postingan komunitas, For Sale, lelang, dan profil publik komunitas koi Indonesia.';
const ROOT_SOCIAL_IMAGE = fallbackSocialImage();

export const metadata: Metadata = {
  // Single canonical authority: production always resolves to the Owner-
  // decided HTTPS apex origin (no www, no trailing slash); see `@/lib/site-url`.
  metadataBase: new URL(resolveSiteUrl()),
  applicationName: 'HiShumi',
  // Use the square emblem asset directly; the wordmark belongs in the page header.
  icons: { icon: '/app_logo.png', apple: '/app_logo.png' },
  title: {
    default: ROOT_TITLE,
    template: '%s — HiShumi',
  },
  description: ROOT_DESCRIPTION,
  // Default social preview for pages without their own Open Graph block
  // (e.g. error states and the global 404). Route metadata overrides this.
  openGraph: {
    type: 'website',
    locale: 'id_ID',
    siteName: 'HiShumi',
    url: '/',
    title: ROOT_TITLE,
    description: ROOT_DESCRIPTION,
    images: [{ url: ROOT_SOCIAL_IMAGE, alt: 'HiShumi' }],
  },
  twitter: {
    card: 'summary_large_image',
    title: ROOT_TITLE,
    description: ROOT_DESCRIPTION,
    images: [ROOT_SOCIAL_IMAGE],
  },
};

export const viewport: Viewport = {
  width: 'device-width',
  initialScale: 1,
  themeColor: '#FFFFFF',
};

export default function RootLayout({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <html lang="id" suppressHydrationWarning>
      <body className="flex min-h-dvh flex-col bg-surface text-ink antialiased">
        <Script id="hishumi-theme-bootstrap" strategy="beforeInteractive">
          {THEME_BOOTSTRAP_SCRIPT}
        </Script>
        <SiteHeader />
        <AppInstallBanner />
        <div className="flex-1">{children}</div>
        <SiteFooter />
      </body>
    </html>
  );
}
