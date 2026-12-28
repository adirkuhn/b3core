import { api, call, type Schemas } from '#lib/api/client.ts';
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

/** The options of an expiry valued at the live spot, by ticker. Rejects on failure. */
export async function readLiveChain(
	share: string,
	expiry: string | undefined
): Promise<Map<string, Schemas['LiveOption']>> {
	const got = await call(
		api.GET('/api/v1/realtime/chain/{ticker}', { params: { path: { ticker: share }, query: { expiry } } })
	);
	return new Map(got.items.map((o) => [o.ticker, o]));
}
