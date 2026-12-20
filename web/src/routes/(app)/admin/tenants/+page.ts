import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const cursor = url.searchParams.get('cursor') || undefined;
	return { page: await loaded(api.GET('/api/v1/admin/tenants', { fetch, params: { query: { cursor } } })) };
};
