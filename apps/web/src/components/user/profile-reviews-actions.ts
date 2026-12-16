'use server';

import { getUserRatings, getUserRatingSummary, getUserRatingsGiven, getUserRatingGivenSummary } from '@/lib/api';

export async function retryUserRatings(id: string) {
  return getUserRatings(id, { limit: 20 });
}

export async function retryUserRatingSummary(id: string) {
  return getUserRatingSummary(id);
}

export async function retryUserRatingsGiven(id: string) {
  return getUserRatingsGiven(id, { limit: 20 });
}

export async function retryUserRatingGivenSummary(id: string) {
  return getUserRatingGivenSummary(id);
}
