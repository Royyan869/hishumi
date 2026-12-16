import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import {
  isPublicSellerIdentity,
  publicSellerProfileId,
  sellerAvatarLayers,
  sellerAvatarRenderLayers,
  sellerDisplayName,
  publicSellerUsername,
} from '../src/components/shared/seller-identity.ts';

const activeSeller = {
  user: {
    id: 'seller-1',
    username: 'koi_owner',
    avatar_url: 'https://cdn.example/personal.jpg',
    lifecycle: 'active',
  },
  farm_name: 'Blue Koi Farm',
  store_image_url: 'https://cdn.example/store.jpg',
  lifecycle: 'active',
  tier: 'pro',
};

test('active seller uses nested personal and store images with identity labels', () => {
  assert.deepEqual(sellerAvatarLayers(activeSeller), {
    store: 'https://cdn.example/store.jpg',
    personal: 'https://cdn.example/personal.jpg',
  });
  assert.deepEqual(sellerAvatarRenderLayers(true, 'https://cdn.example/personal.jpg', 'https://cdn.example/store.jpg'), [
    { kind: 'store', url: 'https://cdn.example/store.jpg' },
    { kind: 'person', url: 'https://cdn.example/personal.jpg' },
  ]);
  assert.equal(sellerDisplayName(activeSeller), 'Blue Koi Farm');
  assert.equal(publicSellerUsername(activeSeller), 'koi_owner');
  assert.equal(publicSellerProfileId(activeSeller), 'seller-1');
});

test('missing store and personal images produce their independent icon fallbacks', () => {
  assert.deepEqual(sellerAvatarRenderLayers(true, null, null), [
    { kind: 'store', url: null },
    { kind: 'person', url: null },
  ]);
});

test('non-seller renders only the personal avatar layer', () => {
  assert.deepEqual(sellerAvatarRenderLayers(false, 'https://cdn.example/personal.jpg', 'https://cdn.example/store.jpg'), [
    { kind: 'person', url: 'https://cdn.example/personal.jpg' },
  ]);
});

test('unavailable or removed nested identity cannot be revived by legacy fields', () => {
  for (const lifecycle of ['unavailable', 'removed']) {
    const seller = {
      ...activeSeller,
      user: { ...activeSeller.user, lifecycle },
    };
    assert.equal(isPublicSellerIdentity(seller), false);
    assert.deepEqual(sellerAvatarLayers(seller), { store: null, personal: null });
    assert.equal(sellerDisplayName(seller), 'Penjual tidak tersedia');
    assert.equal(publicSellerProfileId(seller), null);
    assert.equal(publicSellerUsername(seller), null);
  }
  // Commerce consumers pass only the nested canonical seller block to this
  // projection, so flattened fields cannot restore redacted data.
  assert.equal(sellerDisplayName(null), 'Penjual tidak tersedia');
  assert.deepEqual(sellerAvatarLayers(null), { store: null, personal: null });
});

test('For Sale and Auction detail cards source one nested seller contract; index cards stay avatar-free', async () => {
  const [forSale, auction, forSaleIndex, auctionIndex, avatar] = await Promise.all([
    readFile(new URL('../src/components/for-sale/seller-card.tsx', import.meta.url), 'utf8'),
    readFile(new URL('../src/components/auction/auction-seller-card.tsx', import.meta.url), 'utf8'),
    readFile(new URL('../src/components/for-sale/for-sale-index-view.tsx', import.meta.url), 'utf8'),
    readFile(new URL('../src/components/auction/auction-index-view.tsx', import.meta.url), 'utf8'),
    readFile(new URL('../src/components/shared/seller-dual-avatar.tsx', import.meta.url), 'utf8'),
  ]);
  assert.match(forSale, /sale\.for_sale\?\.seller/);
  assert.match(auction, /auction\.auction\?\.seller/);
  assert.doesNotMatch(forSale + auction, /seller_(?:username|farm_name|avatar_url|store_image_url)/);
  assert.doesNotMatch(forSaleIndex + auctionIndex, /SellerDualAvatar|seller-card/);
  assert.doesNotMatch(avatar, /fetch\s*\(|useEffect\s*\(/);
});
