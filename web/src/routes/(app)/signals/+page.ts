import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { signalQuery } from '#lib/alerts/alerts.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const query = { ...signalQuery(url.searchParams), limit: 100 };
	const page = await loaded(api.GET('/api/v1/signals', { fetch, params: { query } }));
	return { page, query };
};
