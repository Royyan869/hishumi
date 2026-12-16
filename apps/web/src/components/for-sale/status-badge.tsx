const BADGE: Record<string, { label: string; className: string }> = {
  active: {
    label: 'Tersedia',
    className:
      'border-status-success/30 bg-status-success/10 text-status-success dark:text-status-success-dark',
  },
  sold: {
    label: 'Terjual',
    className: 'border-outline-variant bg-surface-variant text-ink-variant',
  },
  unavailable: {
    label: 'Tidak tersedia',
    className: 'border-outline-variant bg-surface-variant text-ink-variant',
  },
};

export function StatusBadge({ status }: { status: string }) {
  const badge = BADGE[status] ?? {
    label: 'Status tidak diketahui',
    className: 'border-outline-variant bg-surface-variant text-ink-variant',
  };
  return (
    <span
      className={`inline-flex items-center rounded-pill border px-2.5 py-0.5 text-xs font-medium ${badge.className}`}
    >
      {badge.label}
    </span>
  );
}
