import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, url }) => {
	const cursor = url.searchParams.get('cursor') || undefined;
	const page = await loaded(
		api.GET('/api/v1/portfolio/{ticker}/movements', {
			fetch,
			params: { path: { ticker: params.ticker }, query: { cursor, limit: 50 } }
		})
	);
	return { ticker: params.ticker, page };
};
