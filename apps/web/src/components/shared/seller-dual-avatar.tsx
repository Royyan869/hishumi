'use client';

import { useState } from 'react';
import { sellerAvatarRenderLayers } from './seller-identity';

const personPath = 'M12 12a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9Zm0 2.25c-3.9 0-7.5 1.96-7.5 4.5V21h15v-2.25c0-2.54-3.6-4.5-7.5-4.5Z';
const storePath = 'M3 10.5 5 4h14l2 6.5v1.25A2.25 2.25 0 0 1 18.75 14c-.7 0-1.33-.32-1.75-.82A2.25 2.25 0 0 1 15.25 14c-.7 0-1.33-.32-1.75-.82A2.25 2.25 0 0 1 11.75 14c-.7 0-1.33-.32-1.75-.82A2.25 2.25 0 0 1 8.25 14c-.7 0-1.33-.32-1.75-.82A2.25 2.25 0 0 1 4.75 14 2.25 2.25 0 0 1 3 11.75v-1.25ZM5 16h14v5H5v-5Z';
type Props = { userAvatarUrl?: string | null; storeImageUrl?: string | null; isSeller: boolean; name: string; size?: 'sm' | 'md' | 'lg' };
const sizes = { sm: 'h-12 w-12', md: 'h-16 w-16', lg: 'h-24 w-24' };
function Fallback({ store, size }: { store: boolean; size: string }) { return <span aria-hidden="true" className={`flex ${size} items-center justify-center rounded-full border border-outline-variant bg-surface-variant text-ink-variant`}><svg viewBox="0 0 24 24" width={store ? 24 : 22} height={store ? 24 : 22} fill="currentColor"><path d={store ? storePath : personPath} /></svg></span>; }
function ImageOrFallback({ src, alt, store, size }: { src?: string | null; alt: string; store: boolean; size: string }) { const [failed, setFailed] = useState(false); if (!src || failed) return <Fallback store={store} size={size} />; return <img src={src} alt={alt} width={96} height={96} loading="lazy" decoding="async" onError={() => setFailed(true)} className={`${size} rounded-full border border-outline-variant bg-surface object-cover`} />; }
export function SellerDualAvatar({ userAvatarUrl, storeImageUrl, isSeller, name, size = 'md' }: Props) {
  // The producer returns one layer for a non-seller and two for a seller.
  // Resolve by layer kind instead of assuming every identity has both layers;
  // a missing optional layer becomes `undefined`, which ImageOrFallback maps
  // to the existing canonical icon fallback.
  const layers = sellerAvatarRenderLayers(isSeller, userAvatarUrl, storeImageUrl);
  const personalLayer = layers.find((layer) => layer.kind === 'person');
  const storeLayer = layers.find((layer) => layer.kind === 'store');
  const outer = sizes[size];
  if (!isSeller) return <ImageOrFallback src={personalLayer?.url} alt={name} store={false} size={outer} />;
  const overlay = size === 'lg' ? 'h-10 w-10 -right-1 -bottom-1' : size === 'md' ? 'h-7 w-7 -right-1 -bottom-1' : 'h-6 w-6 -right-1 -bottom-1';
  return <span className={`relative block ${outer}`}>
    <ImageOrFallback src={storeLayer?.url} alt={`${name} — toko`} store size={outer} />
    <span className={`absolute ${overlay} overflow-hidden rounded-full border-2 border-surface bg-surface`}>
      <ImageOrFallback src={personalLayer?.url} alt={name} store={false} size="h-full w-full" />
    </span>
  </span>;
}
