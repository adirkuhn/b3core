import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { apiQuery } from '#lib/screener/screener.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const query = { ...apiQuery(url.searchParams), limit: 50 };
	// The contract takes lists of criteria joined by commas.
	const querySerializer = { array: { style: 'form', explode: false } } as const;
	const page = await loaded(api.GET('/api/v1/screener', { fetch, params: { query }, querySerializer }));
	return { page };
};
