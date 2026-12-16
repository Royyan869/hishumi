import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { PublicProfileView } from '@/components/user/public-profile';
import type { PostsState } from '@/components/user/profile-posts';
import type { ForSaleState } from '@/components/user/profile-for-sale';
import type { AuctionsState } from '@/components/user/profile-auction';
import type { ReviewsState, ReviewSummaryState } from '@/components/user/profile-reviews';
import {
  getAuctionList,
  getForSaleList,
  getPublicProfileCached,
  getUserPostsCached,
  getUserRatings,
  getUserRatingSummary,
  getUserRatingsGiven,
  getUserRatingGivenSummary,
  NotFoundError,
} from '@/lib/api';
import { nonEmpty } from '@/lib/format';
import { fallbackSocialImage, toAbsoluteSocialImage } from '@/lib/site-url';
import { resolveProfileIdentity } from '@/components/user/profile-lifecycle';
import type { PublicUserProfile } from '@/types/user';

// Canonical public profile route. `/profile/:id` is the Owner-declared public
// HTTPS contract (mobile normalizes the same ingress in
// app_router.dart `_normalizeProfileIngress`). Public profile
// visibility/lifecycle can change at any time: render on demand, never from an
// uncontrolled cache.
export const dynamic = 'force-dynamic';

type PageProps = { params: Promise<{ id: string }> };

// Small first page — the profile content/For Sale/Auction sections are
// discovery teasers, not full archives (mirrors the Home discovery limit).
const PROFILE_CONTENTS_LIMIT = 6;
const PROFILE_FOR_SALE_LIMIT = 6;
const PROFILE_AUCTIONS_LIMIT = 6;

function previewImage(profile: PublicUserProfile): string | null {
  return toAbsoluteSocialImage(
    nonEmpty(profile.cover_photo_url) ?? nonEmpty(profile.avatar_url),
  );
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { id } = await params;
  try {
    const profile = await getPublicProfileCached(id);
    const identity = resolveProfileIdentity(profile);
    const title = identity.primary;
    // Degraded identities expose nothing but the redaction label: noindex and a
    // neutral description so no private or stale identity data leaks to crawlers.
    const description = identity.degraded
      ? 'Profil ini tidak tersedia untuk publik.'
      : nonEmpty(profile.bio) ?? `Profil publik ${title} di HiShumi.`;
    const image = identity.degraded ? null : (previewImage(profile) ?? fallbackSocialImage());
    return {
      title,
      description,
      robots: identity.degraded ? { index: false, follow: false } : undefined,
      alternates: { canonical: `/profile/${id}` },
      openGraph: {
        type: 'profile',
        title,
        description,
        url: `/profile/${id}`,
        username: identity.degraded ? undefined : nonEmpty(profile.username) ?? undefined,
        images: image ? [{ url: image }] : undefined,
      },
      twitter: {
        // Degraded identities carry no image and stay on the text-only card;
        // every public identity has at least the brand fallback image.
        card: image ? 'summary_large_image' : 'summary',
        title,
        description,
        images: image ? [image] : undefined,
      },
    };
  } catch (error) {
    return {
      title: error instanceof NotFoundError ? 'Pengguna tidak ditemukan' : 'Gagal memuat profil',
      robots: { index: false, follow: false },
    };
  }
}

export default async function PublicProfilePage({ params }: PageProps) {
  const { id } = await params;

  // The profile read is the IDENTITY GATE: unknown/invalid ids 404 here,
  // before the content/For Sale lists can influence page status. Degraded
  // identities render the redaction tombstone and never fetch either list —
  // the backend already excludes non-active authors/sellers, and the surface
  // must not request data it will only hide.
  let profile: PublicUserProfile;
  try {
    profile = await getPublicProfileCached(id);
  } catch (error) {
    if (error instanceof NotFoundError) {
      notFound();
    }
    throw error;
  }

  const degraded = resolveProfileIdentity(profile).degraded;

  // Post list settles INDEPENDENTLY of the profile entity (same seam as
  // auction bid history / content comments): a list failure renders an inline
  // note and can never change the profile's HTTP status.
  const posts: Promise<PostsState> | null = degraded
    ? null
    : getUserPostsCached(id, { limit: PROFILE_CONTENTS_LIMIT }).then(
        (data) => ({ ok: true as const, data }),
        () => ({ ok: false as const }),
      );

  // For Sale list — the canonical public seller page
  // (GET /for-sale?seller_id=... : active + in-stock only). Fetched only for
  // sellers: a non-seller can never have a public listing, so the section is
  // skipped entirely rather than showing a guaranteed-empty grid. Same
  // independent-seam failure isolation as the content list.
  const forSale: Promise<ForSaleState> | null =
    degraded || !profile.is_seller
      ? null
      : getForSaleList({ seller_id: id, limit: PROFILE_FOR_SALE_LIMIT }).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );

  // Auction list — the canonical public discovery
  // (GET /auctions?seller_id=... : scheduled/active only; ended/cancelled are
  // owner surfaces and never reach this anonymous call). Same seller gate and
  // independent-seam failure isolation as the For Sale list.
  const auctions: Promise<AuctionsState> | null =
    degraded || !profile.is_seller
      ? null
      : getAuctionList({ seller_id: id, limit: PROFILE_AUCTIONS_LIMIT }).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );

  const reviews: Promise<ReviewsState> | null =
    degraded
      ? null
      : getUserRatings(id, { limit: 20 }).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );
  const ratingSummary: Promise<ReviewSummaryState> | null =
    degraded
      ? null
      : getUserRatingSummary(id).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );
  const givenReviews: Promise<ReviewsState> | null =
    degraded
      ? null
      : getUserRatingsGiven(id, { limit: 20 }).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );
  const givenRatingSummary: Promise<ReviewSummaryState> | null =
    degraded
      ? null
      : getUserRatingGivenSummary(id).then(
          (data) => ({ ok: true as const, data }),
          () => ({ ok: false as const }),
        );

  return (
    <PublicProfileView
      profile={profile}
      posts={posts}
      forSale={forSale}
      auctions={auctions}
      reviews={reviews}
      ratingSummary={ratingSummary}
      givenReviews={givenReviews}
      givenRatingSummary={givenRatingSummary}
    />
  );
}
