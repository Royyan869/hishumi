export type ProfileLocale = 'id' | 'en';

/** Centralized profile terminology. Web currently serves Indonesian (`html lang="id"`). */
export const profileLabels = {
  id: {
    collection: 'Koleksi', posts: 'Postingan', reviews: 'Ulasan', about: 'Tentang',
    received: 'Diterima', given: 'Diberikan', forSale: 'Dijual', auction: 'Lelang',
  },
  en: {
    collection: 'Collection', posts: 'Posts', reviews: 'Reviews', about: 'About',
    received: 'Received', given: 'Given', forSale: 'For Sale', auction: 'Auction',
  },
} as const satisfies Record<ProfileLocale, Record<string, string>>;

export const activeProfileLabels = profileLabels.id;
