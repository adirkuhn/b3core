import { api, call } from '#lib/api/client.ts';
import type { Quote } from './live';

/** The fresh quotes of Profit of a share and of its options. Rejects on failure. */
export async function readFamily(
	share: string,
	fetch: typeof globalThis.fetch = globalThis.fetch
): Promise<Quote[]> {
	const got = await call(
		api.GET('/api/v1/realtime/quotes', { fetch, params: { query: { underlying: share } } })
	);
	return got.items;
}
