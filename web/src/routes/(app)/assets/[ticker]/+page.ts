import { api } from '#lib/api/client.ts';
import { loaded, loadedIfFound } from '#lib/api/load.ts';
import { liveBar } from '#lib/watch/watch.ts';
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
	// The bars of the MetaTrader 5 of the user, if it sends this share. They are a bonus.
	const live = await api
		.GET('/api/v1/realtime/{ticker}', { fetch, params: { path } })
		.then(({ data }) => (data ? liveBar(data.items, new Date()) : undefined))
		.catch(() => undefined);
	return { detail, bars: bars.items, analysis, chain, gamma, fundamentals, live };
};
