import { formatDate, nonEmpty } from '@/lib/format';
import type { PublicSocialMedia, PublicUserProfile } from '@/types/user';

type SocialEntry = { label: string; value: string };

function socialEntries(social: PublicSocialMedia | null | undefined): SocialEntry[] {
  if (!social) return [];
  const entries: [string, string | null | undefined][] = [
    ['Instagram', social.instagram_handle],
    ['Facebook', social.facebook_handle],
    ['Twitter', social.twitter_handle],
    ['TikTok', social.tiktok_handle],
  ];
  return entries.flatMap(([label, value]) => {
    const trimmed = nonEmpty(value);
    return trimmed ? [{ label, value: trimmed }] : [];
  });
}

export function ProfileAbout({ profile }: { profile: PublicUserProfile }) {
  const bio = nonEmpty(profile.bio);
  const location = nonEmpty(profile.public_origin_line);
  const joined = formatDate(profile.created_at);
  const social = socialEntries(profile.social_media);

  if (!bio && !location && !joined && social.length === 0) {
    return (
      <p className="rounded-button border border-outline-variant bg-surface-variant px-3 py-2 text-sm text-ink-variant">
        Belum ada informasi publik.
      </p>
    );
  }

  return (
    <div className="space-y-5 py-5">
      {bio ? (
        <section>
          <h2 className="text-sm font-semibold">Tentang</h2>
          <p className="mt-2 whitespace-pre-line break-words text-sm leading-relaxed text-ink-variant">
            {bio}
          </p>
        </section>
      ) : null}

      {location || joined ? (
        <dl className="space-y-2 text-sm">
          {location ? (
            <div className="flex items-baseline justify-between gap-3">
              <dt className="text-ink-variant">Lokasi</dt>
              <dd className="text-right font-medium">{location}</dd>
            </div>
          ) : null}
          {joined ? (
            <div className="flex items-baseline justify-between gap-3">
              <dt className="text-ink-variant">Bergabung</dt>
              <dd className="text-right font-medium">{joined}</dd>
            </div>
          ) : null}
        </dl>
      ) : null}

      {social.length > 0 ? (
        <section>
          <h2 className="text-sm font-semibold">Media sosial</h2>
          <dl className="mt-2 space-y-2 text-sm">
            {social.map((entry) => (
              <div key={entry.label} className="flex items-baseline justify-between gap-3">
                <dt className="text-ink-variant">{entry.label}</dt>
                <dd className="truncate text-right font-medium">{entry.value}</dd>
              </div>
            ))}
          </dl>
        </section>
      ) : null}
    </div>
  );
}
