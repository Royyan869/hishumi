/**
 * App-only affordances for an active public profile (rendered only when the
 * identity is not degraded — the parent owns that gate). Ikuti and Kirim
 * pesan stay visible but DISABLED (real HTML `disabled`): the web never
 * follows or messages. No per-button caption; the shared app-install banner
 * (mounted once in the root layout) is the single promotion surface.
 */
export function ProfileActions() {
  const actions = [
    { label: 'Ikuti', primary: true },
    { label: 'Kirim pesan', primary: false },
  ] as const;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap gap-3">
        {actions.map((action) => (
          <button
            key={action.label}
            type="button"
            disabled
            className={`inline-flex h-12 flex-1 cursor-not-allowed items-center justify-center rounded-button px-4 text-sm font-semibold transition disabled:opacity-60 ${
              action.primary ? 'bg-brand-primary text-white' : 'border border-outline-variant bg-surface'
            }`}
          >
            {action.label}
          </button>
        ))}
      </div>
    </div>
  );
}
