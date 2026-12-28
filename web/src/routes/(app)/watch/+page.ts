import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { liveOf } from '#lib/watch/watch.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, depends }) => {
	depends('app:watch');
	const watchlist = await loaded(api.GET('/api/v1/watchlist', { fetch }));
	// The bars of a MetaTrader 5 and the quotes of a Profit are a bonus:
	// without them the page still shows the closes.
	const tickers = watchlist.items.map(({ ticker }) => ticker);
	const quotes = tickers.length
		? await api
				.GET('/api/v1/realtime/quotes', { fetch, params: { query: { tickers: tickers.join(',') } } })
				.then(({ data }) => new Map(data?.items.map((q) => [q.ticker, q])))
				.catch(() => new Map())
		: new Map();
	const now = new Date();
	const live = await Promise.all(
		tickers.map((ticker) =>
			api
				.GET('/api/v1/realtime/{ticker}', { fetch, params: { path: { ticker } } })
				.then(({ data }) => [ticker, liveOf(data?.items, quotes.get(ticker), now)] as const)
				.catch(() => [ticker, liveOf(undefined, quotes.get(ticker), now)] as const)
		)
	);
	return { watchlist, live: Object.fromEntries(live.filter(([, price]) => price)) };
};
