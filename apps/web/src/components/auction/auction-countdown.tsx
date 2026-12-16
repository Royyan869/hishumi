'use client';

import { useEffect, useState } from 'react';
import {
  auctionCountdownSnapshot,
  type AuctionCountdownContext,
  type AuctionCountdownUrgency,
} from '@/components/auction/auction-countdown-core';
import { startAuctionCountdownTicker } from '@/components/auction/auction-countdown-ticker';

const URGENCY_CLASS: Readonly<Record<AuctionCountdownUrgency, string | undefined>> = {
  critical: 'text-status-error dark:text-status-error-dark',
  warning: 'text-status-warning dark:text-status-warning-dark',
  normal: undefined,
};

const URGENCY_BADGE: Readonly<Record<AuctionCountdownUrgency, string>> = {
  critical: 'bg-status-error/90 text-white shadow-sm',
  warning: 'bg-status-warning/90 text-white shadow-sm',
  normal: 'bg-surface/95 text-ink border border-outline-variant/60 shadow-sm',
};

/**
 * PRESENTATIONAL auction countdown. Every fact (format, label, urgency) comes
 * from the canonical core; this component only decides when to render and which
 * colour token to apply. It is NEVER an authority for auction transitions or
 * bidding — the backend status owns those.
 */
export function AuctionCountdown({
  target,
  context,
  absolute,
  variant = 'inline',
  runningLabel,
  endedLabel,
}: {
  target: string;
  context: AuctionCountdownContext;
  absolute?: string;
  variant?: 'inline' | 'badge' | 'banner';
  runningLabel?: string;
  endedLabel?: string;
}) {
  const targetMs = Date.parse(target);
  const [nowMs, setNowMs] = useState<number | null>(null);

  useEffect(() => {
    if (!Number.isFinite(targetMs)) return undefined;
    return startAuctionCountdownTicker({
      targetMs,
      now: () => Date.now(),
      onTick: (tickNowMs) => setNowMs(tickNowMs),
    });
  }, [targetMs]);

  const base = nowMs === null ? null : auctionCountdownSnapshot({ targetMs, nowMs, context });
  const snapshot = base
    ? {
        ...base,
        label: base.hasEnded ? (endedLabel ?? base.label) : (runningLabel ?? base.label),
      }
    : null;

  if (!snapshot) {
    if (absolute) {
      return <span title={absolute}>{absolute}</span>;
    }
    return null;
  }

  if (variant === 'badge') {
    const label = snapshot.hasEnded ? `${snapshot.label} ${snapshot.time}` : snapshot.time;
    return (
      <span
        title={absolute}
        className={`inline-flex items-center rounded-pill px-2 py-0.5 text-xs font-semibold ${URGENCY_BADGE[snapshot.urgency]}`}
      >
        {label}
      </span>
    );
  }

  if (variant === 'banner') {
    const isScheduled = context === 'scheduled';
    return (
      <div
        className={`flex items-center justify-between gap-3 rounded-container border px-4 py-3 ${
          isScheduled
            ? 'border-brand-secondary/30 bg-brand-secondary/10'
            : 'border-outline-variant bg-surface'
        }`}
      >
        <div className="flex items-center gap-2">
          <svg
            viewBox="0 0 24 24"
            width={18}
            height={18}
            fill="currentColor"
            aria-hidden="true"
            className={isScheduled ? 'text-brand-secondary' : 'text-ink-variant'}
          >
            {isScheduled ? (
              <path d="M12 2a10 10 0 1 0 10 10A10.011 10.011 0 0 0 12 2Zm1 11H7v-2h4V7h2Z" />
            ) : (
              <path d="M12 2a10 10 0 1 0 10 10A10.011 10.011 0 0 0 12 2Zm1 11h-4V7h2v4h2Z" />
            )}
          </svg>
          <div className="flex flex-col">
            <span className="text-sm font-medium">{snapshot.label}</span>
            {absolute ? <span className="text-xs text-ink-variant">{absolute}</span> : null}
          </div>
        </div>
        <span
          title={absolute}
          className={`text-lg font-bold ${URGENCY_CLASS[snapshot.urgency] ?? 'text-ink'}`}
        >
          {snapshot.time}
        </span>
      </div>
    );
  }

  return (
    <span title={absolute} className={URGENCY_CLASS[snapshot.urgency]}>
      {snapshot.label} {snapshot.time}
    </span>
  );
}
