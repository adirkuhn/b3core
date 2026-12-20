import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const search = url.searchParams.get('search') ?? '';
	const cursor = url.searchParams.get('cursor') || undefined;
	const page = await loaded(
		api.GET('/api/v1/assets', { fetch, params: { query: { search: search || undefined, cursor } } })
	);
	return { search, page };
};
