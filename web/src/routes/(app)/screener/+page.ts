import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { apiQuery } from '#lib/screener/screener.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const query = { ...apiQuery(url.searchParams), limit: 50 };
	const page = await loaded(api.GET('/api/v1/screener', { fetch, params: { query } }));
	return { page };
};
