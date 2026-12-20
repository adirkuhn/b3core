import { api, type Schemas } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const status = (url.searchParams.get('status') || undefined) as Schemas['SuggestionStatus'] | undefined;
	const cursor = url.searchParams.get('cursor') || undefined;
	const page = await loaded(
		api.GET('/api/v1/suggestions', { fetch, params: { query: { status, cursor, limit: 20 } } })
	);
	return { status, page };
};
