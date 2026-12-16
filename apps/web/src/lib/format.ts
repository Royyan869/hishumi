const idr = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

/** Format a Rupiah amount (integer, no cents) as the backend provides it. */
export function formatIDR(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '—';
  }
  return idr.format(value);
}

const dateFmt = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
});

export function formatDate(value: string | null | undefined): string | null {
  if (!value) return null;
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return null;
  return dateFmt.format(d);
}

const wibDateTimeFmt = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric',
  month: 'long',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
  timeZone: 'Asia/Jakarta',
});

/**
 * Format an RFC3339 instant as WIB (Asia/Jakarta) wall-clock.
 *
 * This is the web auction timing authority. The zone is explicit, so the
 * result never depends on the browser/server default timezone. Wire values
 * remain UTC instants; no second offset is applied here.
 */
export function formatWibDateTime(value: string | null | undefined): string | null {
  if (!value) return null;
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return null;
  return `${wibDateTimeFmt.format(d)} WIB`;
}

/** Trim a string field; return null for empty/whitespace-only values. */
export function nonEmpty(value: string | null | undefined): string | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}
