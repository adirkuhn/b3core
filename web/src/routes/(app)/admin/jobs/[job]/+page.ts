import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params, url }) => ({
	job: params.job,
	page: await loaded(
		api.GET('/api/v1/admin/jobs/{job}/runs', {
			fetch,
			params: { path: { job: params.job }, query: { cursor: url.searchParams.get('cursor') || undefined } }
		})
	)
});
