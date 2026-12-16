/** Public identity cards shared by commerce detail projections. */
export interface PublicUserCard {
  id: string;
  username?: string;
  avatar_url?: string | null;
  lifecycle?: string | null;
}

export interface PublicSellerCard {
  user?: PublicUserCard | null;
  farm_name?: string | null;
  /** Legacy server alias of user.avatar_url; Web identity reads the nested user. */
  avatar_url?: string | null;
  store_image_url?: string | null;
  lifecycle?: string | null;
  tier?: string | null;
}
