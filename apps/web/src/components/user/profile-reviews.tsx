import { ProfileReviewsClient } from '@/components/user/profile-reviews-client';
import type { PublicRating, RatingSummary } from '@/types/rating';

export type ReviewsState = { ok: true; data: PublicRating[] } | { ok: false };
export type ReviewSummaryState = { ok: true; data: RatingSummary } | { ok: false };

export function ReviewsSkeleton() {
  return <div className="mt-3 h-48 w-full max-w-2xl animate-pulse rounded-container bg-surface-variant" aria-hidden="true" />;
}

export async function ProfileReviewsSection({ id, isSeller, reviews, summary, givenReviews, givenSummary }: { id: string; isSeller: boolean; reviews: Promise<ReviewsState>; summary: Promise<ReviewSummaryState>; givenReviews?: Promise<ReviewsState>; givenSummary?: Promise<ReviewSummaryState> }) {
  const [reviewsState, summaryState, givenReviewsState, givenSummaryState] = await Promise.all([reviews, summary, givenReviews ?? reviews, givenSummary ?? summary]);
  return <ProfileReviewsClient id={id} isSeller={isSeller} initialReviews={reviewsState.ok ? { status: 'success', data: reviewsState.data } : { status: 'error' }} initialSummary={summaryState.ok ? { status: 'success', data: summaryState.data } : { status: 'error' }} initialGivenReviews={givenReviewsState.ok ? { status: 'success', data: givenReviewsState.data } : { status: 'error' }} initialGivenSummary={givenSummaryState.ok ? { status: 'success', data: givenSummaryState.data } : { status: 'error' }} />;
}
