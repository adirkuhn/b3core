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

/** Keeps a share in focus, so that Profit sends it every few seconds. Rejects on failure. */
export async function markFocus(share: string): Promise<void> {
	await call(api.PUT('/api/v1/realtime/focus/{ticker}', { params: { path: { ticker: share } } }));
}

/** Builds the ideas of a share at the prices of Profit. Rejects on failure. */
export async function buildLiveIdeas(share: string): Promise<Schemas['LiveIdeas']> {
	return call(api.POST('/api/v1/realtime/suggestions/{ticker}', { params: { path: { ticker: share } } }));
}

/** The ideas last built, priced again at the book of now. Rejects on failure. */
export async function priceLiveIdeas(share: string): Promise<Schemas['LiveIdeas']> {
	return call(api.GET('/api/v1/realtime/ideas/{ticker}', { params: { path: { ticker: share } } }));
}

/** The previews of today that the prices of Profit made, newest first. Rejects on failure. */
export async function readPreviews(
	fetch: typeof globalThis.fetch = globalThis.fetch
): Promise<Schemas['Notification'][]> {
	const got = await call(api.GET('/api/v1/realtime/signals', { fetch }));
	return got.items;
}
