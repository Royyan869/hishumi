import { searchPublic } from '@/lib/api';

export const dynamic = 'force-dynamic';

/** Same-origin proxy for the header's quick results; the API host stays server-only. */
export async function GET(request: Request) {
  const { searchParams } = new URL(request.url);
  const query = searchParams.get('q')?.trim() ?? '';

  if (query.length < 2 || query.length > 120) {
    return Response.json({ error: 'Masukkan 2–120 karakter untuk mencari.' }, { status: 400 });
  }

  const results = await searchPublic(query, 3);
  return Response.json(results, { headers: { 'Cache-Control': 'no-store' } });
}
