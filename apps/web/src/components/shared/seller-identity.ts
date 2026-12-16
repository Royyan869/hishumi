export type SellerIdentityProjection = {
  user?: {
    id?: string | null;
    username?: string | null;
    avatar_url?: string | null;
    lifecycle?: string | null;
  } | null;
  farm_name?: string | null;
  store_image_url?: string | null;
  lifecycle?: string | null;
  tier?: string | null;
} | null | undefined;

export type SellerAvatarLayers = {
  store: string | null;
  personal: string | null;
};

export function isPublicSellerIdentity(seller: SellerIdentityProjection): boolean {
  return seller?.user?.lifecycle === 'active';
}

export function sellerAvatarLayers(
  seller: SellerIdentityProjection,
): SellerAvatarLayers {
  if (!isPublicSellerIdentity(seller)) {
    return { store: null, personal: null };
  }
  return {
    store: seller?.store_image_url?.trim() || null,
    personal: seller?.user?.avatar_url?.trim() || null,
  };
}

export function sellerDisplayName(seller: SellerIdentityProjection): string {
  if (!isPublicSellerIdentity(seller)) return 'Penjual tidak tersedia';
  return seller?.farm_name?.trim() || seller?.user?.username?.trim() || 'Penjual HiShumi';
}

export function publicSellerProfileId(seller: SellerIdentityProjection): string | null {
  if (!isPublicSellerIdentity(seller)) return null;
  return seller?.user?.id?.trim() || null;
}

export function publicSellerUsername(seller: SellerIdentityProjection): string | null {
  if (!isPublicSellerIdentity(seller)) return null;
  return seller?.user?.username?.trim() || null;
}

export function sellerAvatarRenderLayers(
  isSeller: boolean,
  personalUrl?: string | null,
  storeUrl?: string | null,
): Array<{ kind: 'store' | 'person'; url: string | null }> {
  const personal = personalUrl?.trim() || null;
  if (!isSeller) return [{ kind: 'person', url: personal }];
  return [
    { kind: 'store', url: storeUrl?.trim() || null },
    { kind: 'person', url: personal },
  ];
}
