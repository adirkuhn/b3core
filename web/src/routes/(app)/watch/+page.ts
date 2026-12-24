import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { liveBar } from '#lib/watch/watch.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, depends }) => {
	depends('app:watch');
	const watchlist = await loaded(api.GET('/api/v1/watchlist', { fetch }));
	// The bars of a MetaTrader 5 are a bonus: without them the page still shows the closes.
	const bars = await Promise.all(
		watchlist.items.map(({ ticker }) =>
			api
				.GET('/api/v1/realtime/{ticker}', { fetch, params: { path: { ticker } } })
				.then(({ data }) => [ticker, data ? liveBar(data.items, new Date()) : undefined] as const)
				.catch(() => [ticker, undefined] as const)
		)
	);
	return { watchlist, live: Object.fromEntries(bars.filter(([, bar]) => bar)) };
};
