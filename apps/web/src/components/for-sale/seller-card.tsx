import Link from 'next/link';
import { nonEmpty } from '@/lib/format';
import type { ForSaleDetail } from '@/types/for-sale';
import { SellerDualAvatar } from '@/components/shared/seller-dual-avatar';
import {
  isPublicSellerIdentity,
  publicSellerProfileId,
  publicSellerUsername,
  sellerAvatarLayers,
  sellerDisplayName,
} from '@/components/shared/seller-identity';

export function SellerCard({ sale }: { sale: ForSaleDetail }) {
  const seller = sale.for_sale?.seller;
  const available = isPublicSellerIdentity(seller);
  const name = sellerDisplayName(seller);
  const profileId = publicSellerProfileId(seller);
  const username = publicSellerUsername(seller);
  const avatars = sellerAvatarLayers(seller);

  return <section aria-label="Penjual" className="rounded-container border border-outline-variant bg-surface p-4"><div className="flex items-center gap-3">
    <SellerDualAvatar userAvatarUrl={avatars.personal} storeImageUrl={avatars.store} isSeller={available} name={name} size="sm" />
    <div className="min-w-0">
      {profileId ? <Link href={`/profile/${profileId}`} className="block truncate text-base font-semibold hover:underline">{name}</Link> : <p className="truncate text-base font-semibold">{name}</p>}
      {username ? <p className="truncate text-sm text-ink-variant">@{username}</p> : null}
      {available && nonEmpty(sale.public_origin_line) ? <p className="truncate text-sm text-ink-variant">{sale.public_origin_line}</p> : null}
    </div>
  </div></section>;
}
