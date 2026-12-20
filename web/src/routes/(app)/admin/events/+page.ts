import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const filter = {
		type: url.searchParams.get('type') || undefined,
		tenant_id: url.searchParams.get('tenant_id') || undefined
	};
	const cursor = url.searchParams.get('cursor') || undefined;
	const [page, types] = await Promise.all([
		loaded(api.GET('/api/v1/admin/events', { fetch, params: { query: { ...filter, cursor } } })),
		loaded(api.GET('/api/v1/admin/event-types', { fetch }))
	]);
	return { page, types: types.items.map((t) => t.type), filter };
};
