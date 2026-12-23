import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const cursor = url.searchParams.get('cursor') || undefined;
	const [portfolio, imports] = await Promise.all([
		loaded(api.GET('/api/v1/portfolio', { fetch })),
		loaded(api.GET('/api/v1/portfolio/imports', { fetch, params: { query: { cursor, limit: 20 } } }))
	]);
	return { portfolio, imports };
};
