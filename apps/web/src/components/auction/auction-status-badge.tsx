import type { AuctionOutcome, AuctionOutcomeTone } from '@/components/auction/auction-outcome';

const TONE: Record<AuctionOutcomeTone, string> = {
  positive:
    'border-status-success/30 bg-status-success/10 text-status-success dark:text-status-success-dark',
  warning:
    'border-status-warning/30 bg-status-warning/10 text-status-warning dark:text-status-warning-dark',
  info: 'border-status-info/30 bg-status-info/10 text-status-info dark:text-status-info-dark',
  neutral: 'border-outline-variant bg-surface-variant text-ink-variant',
};

export function AuctionStatusBadge({ outcome }: { outcome: AuctionOutcome }) {
  return (
    <span
      className={`inline-flex items-center rounded-pill border px-2.5 py-0.5 text-xs font-medium ${TONE[outcome.tone]}`}
    >
      {outcome.label}
    </span>
  );
}
