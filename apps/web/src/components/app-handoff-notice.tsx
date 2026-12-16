/**
 * Canonical app-handoff notice for the For Sale and Auction detail surfaces
 * (Owner decision: one informative area, shared by both domains).
 *
 * Deliberately NON-interactive: no button, no link, no store URL, no custom
 * scheme — the web neither transacts nor claims it can open the app. The copy
 * below is the exact Owner-approved text. Business status (sold, closed,
 * ended) is rendered separately by each detail view and is never part of
 * this notice.
 */
export function AppHandoffNotice() {
  return (
    <div className="flex flex-col gap-1 rounded-container border border-outline-variant bg-surface-variant px-4 py-3">
      <p className="text-sm font-semibold">Lanjutkan di Aplikasi HiShumi</p>
      <p className="text-sm text-ink-variant">
        Pembelian, penawaran, dan komunikasi dengan penjual hanya tersedia melalui aplikasi HiShumi.
      </p>
    </div>
  );
}
