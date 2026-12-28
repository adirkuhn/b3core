import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { signalQuery } from '#lib/alerts/alerts.ts';
import { readPreviews } from '#lib/realtime/read.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const query = { ...signalQuery(url.searchParams), limit: 100 };
	// The previews of Profit are an extra: the page shows without them.
	const [page, previews] = await Promise.all([
		loaded(api.GET('/api/v1/signals', { fetch, params: { query } })),
		readPreviews(fetch).catch(() => [])
	]);
	return { page, query, previews };
};
