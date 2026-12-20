import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const state = (url.searchParams.get('state') || undefined) as 'open' | 'closed' | undefined;
	const cursor = url.searchParams.get('cursor') || undefined;
	const [page, summary] = await Promise.all([
		loaded(api.GET('/api/v1/trades', { fetch, params: { query: { state, cursor, limit: 50 } } })),
		loaded(api.GET('/api/v1/trades/summary', { fetch }))
	]);
	return { state, page, summary };
};
