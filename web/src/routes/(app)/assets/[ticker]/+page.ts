import { api } from '#lib/api/client.ts';
import { loaded, loadedIfFound } from '#lib/api/load.ts';
import { liveOf } from '#lib/watch/watch.ts';
import { readFamily } from '#lib/realtime/read.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, url }) => {
	const path = { ticker: params.ticker };
	const expiry = url.searchParams.get('expiry') || undefined;
	const [detail, bars, analysis, chain, gamma, fundamentals] = await Promise.all([
		loaded(api.GET('/api/v1/assets/{ticker}', { fetch, params: { path } })),
		loaded(api.GET('/api/v1/assets/{ticker}/bars', { fetch, params: { path, query: { limit: 520 } } })),
		loaded(api.GET('/api/v1/assets/{ticker}/analysis', { fetch, params: { path } })),
		loaded(api.GET('/api/v1/assets/{ticker}/options', { fetch, params: { path, query: { expiry } } })),
		loaded(api.GET('/api/v1/assets/{ticker}/gamma', { fetch, params: { path } })),
		// Funds, BDRs and indices file no statements.
		loadedIfFound(api.GET('/api/v1/assets/{ticker}/fundamentals', { fetch, params: { path } }))
	]);
	// The bars of the MetaTrader 5 or the quote of the Profit of the user, if
	// they send this share. They are a bonus.
	const [bars5, family] = await Promise.all([
		api
			.GET('/api/v1/realtime/{ticker}', { fetch, params: { path } })
			.then(({ data }) => data?.items)
			.catch(() => undefined),
		readFamily(params.ticker, fetch).catch(() => [])
	]);
	const live = liveOf(
		bars5,
		family.find((q) => q.ticker === params.ticker),
		new Date()
	);
	return { detail, bars: bars.items, analysis, chain, gamma, fundamentals, live, bars5, family };
};
