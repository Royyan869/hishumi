'use client';

import { useRef, useState } from 'react';
import { formatDate } from '@/lib/format';
import type { PublicRating, RatingSummary } from '@/types/rating';
import { retryUserRatings, retryUserRatingSummary, retryUserRatingsGiven, retryUserRatingGivenSummary } from './profile-reviews-actions';
import { activeProfileLabels as labels } from './profile-labels';

type Section<T> = { status: 'success'; data: T } | { status: 'error' } | { status: 'loading' };

function Stars({ value }: { value: number }) {
  const clamped = Math.max(0, Math.min(5, value));
  return <span aria-label={`${clamped} dari 5 bintang`} className="text-brand-secondary">{'★'.repeat(clamped)}{'☆'.repeat(5 - clamped)}</span>;
}

function Retry({ onRetry, loading }: { onRetry: () => void; loading: boolean }) {
  return <button type="button" onClick={onRetry} disabled={loading} className="mt-2 text-sm font-medium text-brand-primary hover:underline disabled:opacity-60">{loading ? 'Memuat…' : 'Coba lagi'}</button>;
}

function SummaryView({ data }: { data: RatingSummary }) {
  const rows = [['5', data.five_star_count], ['4', data.four_star_count], ['3', data.three_star_count], ['2', data.two_star_count], ['1', data.one_star_count]] as const;
  return <section className="rounded-container border border-outline-variant p-4" aria-label="Ringkasan ulasan"><div className="flex flex-wrap items-end gap-4"><div><p className="text-3xl font-bold">{data.average_rating.toFixed(1)}</p><Stars value={Math.round(data.average_rating)} /></div><p className="text-sm text-ink-variant">{data.total_ratings} rating</p></div><div className="mt-4 flex flex-col gap-1 text-sm">{rows.map(([star, count]) => <div key={star} className="flex gap-2"><span className="w-4">{star}</span><span aria-hidden="true">★</span><span className="text-ink-variant">{count}</span></div>)}</div></section>;
}

function RatingCard({ rating }: { rating: PublicRating }) {
  const date = formatDate(rating.created_at);
  return <article className="rounded-container border border-outline-variant p-4"><div className="flex gap-3">{rating.reviewer_avatar ? <img src={rating.reviewer_avatar} alt="" width={40} height={40} className="h-10 w-10 rounded-full object-cover" /> : <span aria-hidden="true" className="flex h-10 w-10 items-center justify-center rounded-full bg-surface-variant text-ink-variant">{rating.reviewer_username.charAt(0).toUpperCase()}</span>}<div className="min-w-0 flex-1"><p className="font-medium">{rating.reviewer_username}</p><div className="flex flex-wrap gap-2 text-sm"><Stars value={rating.rating_value} />{date ? <time dateTime={rating.created_at} className="text-ink-variant">{date}</time> : null}</div></div></div>{rating.comment ? <p className="mt-3 whitespace-pre-line break-words text-sm text-ink-variant">{rating.comment}</p> : null}</article>;
}

export function ProfileReviewsClient({ id, isSeller, initialReviews, initialSummary, initialGivenReviews, initialGivenSummary }: { id: string; isSeller: boolean; initialReviews: Section<PublicRating[]>; initialSummary: Section<RatingSummary>; initialGivenReviews?: Section<PublicRating[]>; initialGivenSummary?: Section<RatingSummary> }) {
  // Sellers start on received reviews and may switch to given reviews. A
  // non-seller has no received-rating surface, so opens directly on given.
  const [mode, setMode] = useState<'received' | 'given'>(isSeller ? 'received' : 'given');
  const [reviews, setReviews] = useState(isSeller ? initialReviews : (initialGivenReviews ?? initialReviews));
  const [summary, setSummary] = useState(isSeller ? initialSummary : (initialGivenSummary ?? initialSummary));
  const listRequest = useRef(0); const summaryRequest = useRef(0);
  async function load(nextMode: 'received' | 'given') { const listRequestID = ++listRequest.current; const summaryRequestID = ++summaryRequest.current; setMode(nextMode); const cachedReviews = nextMode === 'received' ? initialReviews : initialGivenReviews; const cachedSummary = nextMode === 'received' ? initialSummary : initialGivenSummary; if (cachedReviews && cachedSummary) { setReviews(cachedReviews); setSummary(cachedSummary); return; } setReviews({ status: 'loading' }); setSummary({ status: 'loading' }); try { const data = await (nextMode === 'received' ? retryUserRatings(id) : retryUserRatingsGiven(id)); if (listRequestID === listRequest.current) setReviews({ status: 'success', data }); } catch { if (listRequestID === listRequest.current) setReviews({ status: 'error' }); } try { const data = await (nextMode === 'received' ? retryUserRatingSummary(id) : retryUserRatingGivenSummary(id)); if (summaryRequestID === summaryRequest.current) setSummary({ status: 'success', data }); } catch { if (summaryRequestID === summaryRequest.current) setSummary({ status: 'error' }); } }
  async function retryList() { if (reviews.status !== 'loading') await load(mode); }
  async function retrySummary() { if (summary.status !== 'loading') await load(mode); }
  const title = mode === 'received' ? 'ulasan diterima' : 'ulasan diberikan';
  return <div className="mt-3 w-full max-w-2xl">{isSeller ? <div className="mb-4 flex gap-2" role="tablist" aria-label="Ulasan"><button type="button" role="tab" aria-selected={mode === 'received'} onClick={() => mode !== 'received' && load('received')} className="rounded-button px-3 py-2 text-sm font-medium">{labels.received}</button><button type="button" role="tab" aria-selected={mode === 'given'} onClick={() => mode !== 'given' && load('given')} className="rounded-button px-3 py-2 text-sm font-medium">{labels.given}</button></div> : null}{summary.status === 'success' ? <SummaryView data={summary.data} /> : <div className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">{summary.status === 'loading' ? `Memuat ringkasan ${title}…` : `Ringkasan ${title} tidak dapat dimuat.`}<Retry onRetry={retrySummary} loading={summary.status === 'loading'} /></div>}{reviews.status === 'success' ? (reviews.data.length ? <div className="mt-4 flex flex-col gap-3">{reviews.data.map((rating) => <RatingCard key={rating.id} rating={rating} />)}</div> : <p className="mt-4 text-sm text-ink-variant">Belum ada {title}.</p>) : <div className="mt-4 rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">{reviews.status === 'loading' ? `Memuat ${title}…` : `${title.charAt(0).toUpperCase()}${title.slice(1)} tidak dapat dimuat.`}<Retry onRetry={retryList} loading={reviews.status === 'loading'} /></div>}</div>;
}
