import { Suspense } from 'react';
import Link from 'next/link';
import { nonEmpty } from '@/lib/format';
import { ProfileAbout } from '@/components/user/profile-about';
import { activeProfileLabels as labels } from '@/components/user/profile-labels';
import type { PublicUserProfile } from '@/types/user';
import { resolveProfileIdentity } from '@/components/user/profile-lifecycle';
import { ProfileActions } from '@/components/user/profile-actions';
import { ProfilePostsSection, PostsSkeleton, type PostsState } from '@/components/user/profile-posts';
import { ProfileForSaleSection, ForSaleSkeleton, type ForSaleState } from '@/components/user/profile-for-sale';
import { ProfileAuctionsSection, AuctionsSkeleton, type AuctionsState } from '@/components/user/profile-auction';
import { ProfileTabs } from '@/components/user/profile-tabs';
import { ProfileShowcase } from '@/components/user/profile-showcase';
import { ProfileCover } from '@/components/user/profile-cover';
import { resolveProfileCoverState } from '@/components/user/profile-cover-state';
import { ProfileReviewsSection, ReviewsSkeleton, type ReviewsState, type ReviewSummaryState } from '@/components/user/profile-reviews';
import { IndexSidebar } from '@/components/post/post-index-view';
import { SellerDualAvatar } from '@/components/shared/seller-dual-avatar';

function Stat({ value, label }: { value: number; label: string }) {
  return <div className="flex flex-col items-center sm:items-start"><span className="text-lg font-semibold">{value}</span><span className="text-xs text-ink-variant">{label}</span></div>;
}

function TierBadge({ tier }: { tier: string }) {
  const label = tier === 'elite' ? 'Elite' : tier === 'pro' ? 'Pro' : tier;
  return <span className="inline-flex items-center rounded-pill border border-brand-secondary/30 bg-brand-secondary/10 px-2.5 py-0.5 text-xs font-medium text-brand-secondary dark:text-brand-secondary">Penjual {label}</span>;
}

export function PublicProfileView({ profile, posts, forSale, auctions, reviews, ratingSummary, givenReviews, givenRatingSummary }: { profile: PublicUserProfile; posts?: Promise<PostsState> | null; forSale?: Promise<ForSaleState> | null; auctions?: Promise<AuctionsState> | null; reviews?: Promise<ReviewsState> | null; ratingSummary?: Promise<ReviewSummaryState> | null; givenReviews?: Promise<ReviewsState> | null; givenRatingSummary?: Promise<ReviewSummaryState> | null }) {
  const identity = resolveProfileIdentity(profile);
  const degraded = identity.degraded;
  const cover = degraded ? null : nonEmpty(profile.cover_photo_url);
  const coverState = resolveProfileCoverState({ degraded, coverUrl: cover });
  const avatar = degraded ? null : nonEmpty(profile.avatar_url);
  const storeImage = degraded ? null : nonEmpty(profile.store_image_url);
  const tier = degraded ? null : nonEmpty(profile.seller_tier);
  const location = degraded ? null : nonEmpty(profile.public_origin_line);
  const followers = Number.isFinite(profile.followers_count) ? profile.followers_count : 0;
  const following = Number.isFinite(profile.following_count) ? profile.following_count : 0;

  return <main className="mx-auto flex w-full max-w-content flex-col gap-6 px-4 pb-28 pt-4 sm:px-6 lg:pb-12"><nav aria-label="Navigasi"><Link href="/" className="text-sm text-ink-variant transition hover:text-ink">&larr; Beranda</Link></nav><div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_300px]"><article className="min-w-0 overflow-hidden rounded-container border border-outline-variant"><div className="relative aspect-[9/4] w-full overflow-hidden bg-surface"><ProfileCover state={coverState} coverUrl={cover} /><div aria-hidden="true" className="pointer-events-none absolute inset-x-0 bottom-0 h-[60%]" style={{ background: 'linear-gradient(to bottom, transparent 0%, rgb(var(--color-surface) / 0.3) 30%, rgb(var(--color-surface) / 0.7) 70%, rgb(var(--color-surface)) 100%)' }} /></div><div className="px-4 pb-6 sm:px-6"><div className="flex items-center gap-4"><div className="relative z-10 -mt-12 shrink-0"><SellerDualAvatar userAvatarUrl={avatar} storeImageUrl={storeImage} isSeller={!degraded && profile.is_seller} name={identity.primary} size="lg" /></div><div className="min-w-0 flex-1"><div className="flex flex-wrap items-center gap-2"><h1 className="min-w-0 flex-1 truncate text-2xl font-bold leading-snug">{identity.primary}</h1>{tier ? <TierBadge tier={tier} /> : null}</div>{identity.secondary ? <p className="truncate text-sm text-ink-variant">{identity.secondary}</p> : null}{location ? <p className="truncate text-sm text-ink-variant">{location}</p> : null}</div></div>{!degraded ? <div className="mt-5 flex gap-8 border-t border-outline-variant/60 pt-4"><Stat value={followers} label="Pengikut" /><Stat value={following} label="Mengikuti" /></div> : null}<div className="mt-6">{degraded ? <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">Informasi profil ini tidak tersedia untuk publik.</p> : <ProfileActions />}</div><ProfileTabs tabs={[
    ...(profile.is_seller && forSale && auctions ? [{ id: 'showcase', label: labels.collection, panel: <ProfileShowcase tabs={[{ id: 'for-sale', label: labels.forSale, panel: <Suspense fallback={<ForSaleSkeleton />}><ProfileForSaleSection forSale={forSale} /></Suspense> }, { id: 'auctions', label: labels.auction, panel: <Suspense fallback={<AuctionsSkeleton />}><ProfileAuctionsSection auctions={auctions} /></Suspense> }]} /> }] : []),
    ...(posts ? [{ id: 'feed', label: labels.posts, panel: <Suspense fallback={<PostsSkeleton />}><ProfilePostsSection posts={posts} /></Suspense> }] : []),
    ...(reviews && ratingSummary ? [{ id: 'reviews', label: labels.reviews, panel: <Suspense fallback={<ReviewsSkeleton />}><ProfileReviewsSection id={profile.id} isSeller={profile.is_seller} reviews={reviews} summary={ratingSummary} givenReviews={givenReviews ?? undefined} givenSummary={givenRatingSummary ?? undefined} /></Suspense> }] : []),
    ...(!degraded ? [{ id: 'about', label: labels.about, panel: <ProfileAbout profile={profile} /> }] : []),
  ]} /></div></article><IndexSidebar /></div></main>;
}
