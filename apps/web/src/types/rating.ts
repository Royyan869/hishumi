export interface PublicRating {
  id: string;
  rating_value: number;
  comment?: string | null;
  created_at: string;
  reviewer_username: string;
  reviewer_avatar?: string | null;
}

export interface RatingSummary {
  total_ratings: number;
  average_rating: number;
  one_star_count: number;
  two_star_count: number;
  three_star_count: number;
  four_star_count: number;
  five_star_count: number;
}
