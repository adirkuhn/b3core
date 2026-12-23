import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const fundamentals = await loaded(
		api.GET('/api/v1/assets/{ticker}/fundamentals', { fetch, params: { path: { ticker: params.ticker } } })
	);
	return { ticker: params.ticker, fundamentals };
};
