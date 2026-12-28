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

/** The realized volatility of a share and the spreads of its options, by ticker. Rejects on failure. */
export async function readStats(
	share: string
): Promise<{ volatility?: number; spreads: Map<string, Schemas['SpreadStat']> }> {
	const got = await call(api.GET('/api/v1/realtime/stats/{ticker}', { params: { path: { ticker: share } } }));
	return { volatility: got.volatility, spreads: new Map(got.spreads.map((s) => [s.ticker, s])) };
}

/** The previews of today that the prices of Profit made, newest first. Rejects on failure. */
export async function readPreviews(
	fetch: typeof globalThis.fetch = globalThis.fetch
): Promise<Schemas['Notification'][]> {
	const got = await call(api.GET('/api/v1/realtime/signals', { fetch }));
	return got.items;
}
