import Link from 'next/link';
import type { ReactNode } from 'react';
import { formatIDR, nonEmpty } from '@/lib/format';
import type { ResourceProjection, ResourceProjectionMedia } from '@/types/resource-projection';
import {
  lifecycleRedactionLabel,
  parsePublicLifecycle,
} from '@/components/user/profile-lifecycle';
import { SellerDualAvatar } from '@/components/shared/seller-dual-avatar';

function firstMedia(media: ResourceProjectionMedia[] | null | undefined) {
  return media?.find((item) => nonEmpty(item.url)) ?? null;
}

function ProjectionLink({
  href,
  children,
  className = '',
}: {
  href: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <Link
      href={href}
      className={`block overflow-hidden rounded-button border border-outline-variant bg-surface transition hover:border-outline ${className}`}
    >
      {children}
    </Link>
  );
}

/**
 * STAGE 6A — nested resource badge (depth-1, informational only).
 * Reads the backend `nested_resource` indicator verbatim. Labels reuse the
 * vocabulary the card already renders ('For Sale'/'Auction' subtitles,
 * 'Profil' fallback). The badge is a span, never a link: the card already
 * navigates to the outer resource, and nested depth stops at 1. Null,
 * malformed, or unknown types render nothing — never an internal ID.
 */
function nestedResourceLabel(
  nested: { resource_type?: string | null } | null | undefined,
): string | null {
  if (!nested || typeof nested !== 'object') return null;
  switch ((nested.resource_type ?? '').trim().toLowerCase()) {
    case 'profile':
      return 'Profil';
    case 'post':
      return 'Postingan';
    case 'for_sale':
      return 'For Sale';
    case 'auction':
      return 'Lelang';
    default:
      return null;
  }
}

function SourceAvatar({ src, name }: { src: string | null; name: string }) {
  if (src) {
    return (
      <img
        src={src}
        alt={name}
        width={24}
        height={24}
        loading="lazy"
        decoding="async"
        className="h-6 w-6 shrink-0 rounded-full border border-outline-variant object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-outline-variant bg-surface-variant text-ink-variant"
    >
      <svg viewBox="0 0 24 24" width={14} height={14} fill="currentColor">
        <path d="M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9Zm0 2.25c-3.9 0-7.5 1.96-7.5 4.5V21h15v-2.25c0-2.54-3.6-4.5-7.5-4.5Z" />
      </svg>
    </span>
  );
}

function SourcePost({ projection }: { projection: ResourceProjection }) {
  const post = projection.post;
  if (!post) return null;
  const author = post.author;
  const authorName = nonEmpty(author?.username);
  const media = firstMedia(post.media);
  const mediaUrl = nonEmpty(media?.url);
  const caption = nonEmpty(post.caption);
  const nestedLabel = nestedResourceLabel(post.nested_resource);
  // Video controls are interactive and must never sit inside the resource
  // link: the video renders as a sibling below the link card instead.
  const isVideo = media?.kind?.toLowerCase() === 'video';
  return (
    <>
      <ProjectionLink href={`/post/${projection.resource_id}`} className="p-3 sm:p-4">
        {authorName ? (
          <div className="mb-2 flex items-center gap-2">
            <SourceAvatar src={nonEmpty(author?.avatar_url)} name={authorName} />
            <p className="truncate text-sm font-semibold">{`@${authorName}`}</p>
          </div>
        ) : null}
        {caption ? (
          <p className="whitespace-pre-line break-words text-sm leading-relaxed line-clamp-5">
            {caption}
          </p>
        ) : null}
        {nestedLabel ? (
          <span className="mt-2 inline-flex shrink-0 items-center rounded-badge border border-outline-variant bg-surface-variant px-2 py-0.5 text-xs text-ink-variant">
            {nestedLabel}
          </span>
        ) : null}
        {mediaUrl && !isVideo ? (
          <img
            src={mediaUrl}
            alt={caption ?? 'Postingan yang dibagikan'}
            loading="lazy"
            decoding="async"
            className="mt-3 aspect-[4/5] w-full rounded-button object-cover"
          />
        ) : null}
      </ProjectionLink>
      {mediaUrl && isVideo ? (
        <video
          src={mediaUrl}
          controls
          playsInline
          preload="metadata"
          className="mt-3 aspect-[4/5] w-full rounded-button bg-black object-cover"
        />
      ) : null}
    </>
  );
}

/**
 * STAGE 4B — strict amount guard. Only a finite, non-negative number is a
 * displayable price. Strings, NaN, Infinity, and negatives fail closed to
 * null: never fabricated, never borrowed from another field (a Buy Now is
 * not a current bid).
 */
function validAmount(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null;
}

function CommerceSource({ projection }: { projection: ResourceProjection }) {
  const isSale = projection.resource_type === 'for_sale';
  const payload = isSale ? projection.for_sale : projection.auction;
  if (!payload) return null;
  const title = nonEmpty(payload.title) ?? (isSale ? 'For Sale' : 'Lelang');
  const image = nonEmpty(payload.thumbnail_url) ?? nonEmpty(firstMedia(payload.media)?.url);
  const saleAmount = isSale ? validAmount(projection.for_sale?.price?.amount) : null;
  const bid = !isSale ? validAmount(projection.auction?.current_bid) : null;
  const buyNow = !isSale ? validAmount(projection.auction?.buy_now_price) : null;
  const subtitle = isSale ? 'For Sale' : 'Lelang';
  const statusLabel = commerceStatusLabel(projection);
  // STAGE 4C: badge Nego is a verbatim read of `negotiation_enabled`
  // (backend-computed, viewer-independent). Strict `=== true` only; false,
  // null, undefined, or malformed values render nothing. Auctions never.
  const showNegotiable = isSale && projection.for_sale?.negotiation_enabled === true;
  return (
    <ProjectionLink
      href={`/${isSale ? 'for-sale' : 'auction'}/${projection.resource_id}`}
      className="flex items-center gap-3 p-3 sm:gap-4 sm:p-4"
    >
      {image ? (
        <img
          src={image}
          alt={title}
          loading="lazy"
          decoding="async"
          className="h-20 w-20 shrink-0 rounded-button object-cover sm:h-24 sm:w-24"
        />
      ) : null}
      <span className="min-w-0">
        <span className="block text-xs font-medium text-ink-variant">{subtitle}</span>
        <span className="mt-1 block line-clamp-2 text-sm font-semibold">{title}</span>
        {isSale ? (
          saleAmount !== null ? (
            <span className="mt-1 block text-sm font-bold text-brand-primary">
              {formatIDR(saleAmount)}
            </span>
          ) : null
        ) : bid !== null ? (
          <>
            <span className="mt-1 block text-xs font-medium text-ink-variant">Bid Saat Ini</span>
            <span className="mt-1 block text-sm font-bold text-brand-primary">
              {formatIDR(bid)}
            </span>
          </>
        ) : (
          <span className="mt-1 block text-sm font-semibold">Belum ada penawaran</span>
        )}
        {!isSale && buyNow !== null ? (
          <span className="mt-1 block truncate text-xs text-ink-variant">
            Buy Now: {formatIDR(buyNow)}
          </span>
        ) : null}
        {statusLabel || showNegotiable ? (
          <span className="mt-1 flex flex-wrap items-center gap-1.5">
            {showNegotiable ? (
              <span className="inline-flex shrink-0 items-center rounded-badge border border-outline-variant bg-surface-variant px-1.5 py-px text-[11px] font-semibold text-ink-variant">
                Nego
              </span>
            ) : null}
            {statusLabel ? (
              <span className="block truncate text-xs text-ink-variant">{statusLabel}</span>
            ) : null}
          </span>
        ) : null}
      </span>
    </ProjectionLink>
  );
}

/**
 * STAGE 4A — commerce status/lifecycle caption for the Post Card.
 * Reads the backend wire values VERBATIM, never derives lifecycle from
 * time, bids, winners, or stock. `settlement_method` is the ONLY outcome
 * authority for an `ended` auction (`has_winner` alone never means sold —
 * a settled Buy Now has no winner). Null/empty/unknown fails closed to a
 * neutral label that claims neither sold nor active.
 */
function commerceStatusLabel(projection: ResourceProjection): string | null {
  if (projection.resource_type === 'for_sale') {
    switch (projection.for_sale?.status) {
      case 'active':
        return 'Tersedia';
      case 'sold':
        return 'Terjual';
      case 'unavailable':
        return 'Tidak tersedia';
      default:
        return 'Status tidak tersedia';
    }
  }
  if (projection.resource_type === 'auction') {
    switch (projection.auction?.lifecycle) {
      case 'scheduled':
        return 'Dijadwalkan';
      case 'active':
        return 'Aktif';
      case 'waiting_settlement':
        return 'Menunggu penyelesaian';
      case 'cancelled':
        return 'Dibatalkan';
      case 'ended':
        return nonEmpty(projection.auction?.settlement_method)
          ? 'Terjual'
          : 'Berakhir tanpa pemenang';
      default:
        return 'Status tidak tersedia';
    }
  }
  return null;
}

/** Read-only rendering of the canonical object attached to a repost. */
export function ResourceProjectionCard({ projection }: { projection: ResourceProjection }) {
  if (projection.state === 'TOMBSTONE') {
    return (
      <div className="rounded-button border border-outline-variant bg-surface-variant p-4 text-sm text-ink-variant">
        Objek yang dibagikan tidak tersedia.
      </div>
    );
  }

  switch (projection.resource_type) {
    case 'post':
      return <SourcePost projection={projection} />;
    case 'for_sale':
    case 'auction':
      return <CommerceSource projection={projection} />;
    case 'profile': {
      const profile = projection.profile;
      if (!profile) return null;
      // STAGE 6A — lifecycle redaction reuses the canonical web rule
      // (`parsePublicLifecycle` + `lifecycleRedactionLabel`, same as post
      // authors and comment authors). The profile projection lifecycle is
      // the same coarsened public vocabulary, so no new mapping is needed.
      // A degraded identity renders the redaction label as plain text:
      // no avatar, no username, never a link.
      const degraded = lifecycleRedactionLabel(parsePublicLifecycle(profile.lifecycle));
      if (degraded) {
        return (
          <div className="flex items-center gap-3 rounded-button border border-outline-variant bg-surface p-3 sm:p-4">
            <span className="truncate text-sm font-semibold">{degraded}</span>
          </div>
        );
      }
      // STAGE 6B — seller identity parity with Flutter (`ProfileSourceCard`):
      // `is_seller === true` renders the dual-avatar layout (store layer +
      // personal overlay via the shared `SellerDualAvatar`; the projection
      // carries no store photo, so the store layer uses its icon fallback).
      // Strict `=== true`: false/null/undefined/malformed stay single-avatar.
      // No badge, no tier/rating/KYC. Store name is the primary seller
      // identity when available, @username the secondary.
      const isSeller = profile.is_seller === true;
      const username = nonEmpty(profile.username);
      const handle = username ? `@${username}` : null;
      const storeName = nonEmpty(profile.store_name);
      const primary = isSeller ? (storeName ?? handle ?? 'Profil HiShumi') : (handle ?? 'Profil HiShumi');
      const secondary = isSeller && storeName ? handle : (!isSeller ? storeName : null);
      return (
        <ProjectionLink
          href={`/profile/${projection.resource_id}`}
          className="flex items-center gap-3 p-3 sm:p-4"
        >
          {isSeller ? (
            <SellerDualAvatar
              userAvatarUrl={nonEmpty(profile.avatar_url)}
              storeImageUrl={null}
              isSeller={true}
              name={primary}
              size="sm"
            />
          ) : profile.avatar_url ? (
            <img
              src={profile.avatar_url}
              alt=""
              loading="lazy"
              className="h-10 w-10 rounded-full object-cover"
            />
          ) : null}
          <span className="min-w-0">
            <span className="block truncate text-sm font-semibold">{primary}</span>
            {secondary ? (
              <span className="block truncate text-xs text-ink-variant">{secondary}</span>
            ) : null}
          </span>
        </ProjectionLink>
      );
    }
    case 'order':
    default:
      return null;
  }
}
