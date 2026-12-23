import { api, type Schemas } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { isEngineStructure } from '#lib/market/ideas.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	const cursor = url.searchParams.get('cursor') || undefined;
	if (url.searchParams.get('view') === 'market') {
		const value = url.searchParams.get('structure');
		const structure = isEngineStructure(value) ? value : undefined;
		const ideas = await loaded(
			api.GET('/api/v1/ideas', { fetch, params: { query: { structure, cursor, limit: 30 } } })
		);
		return { view: 'market' as const, structure, ideas };
	}
	const status = (url.searchParams.get('status') || undefined) as Schemas['SuggestionStatus'] | undefined;
	const page = await loaded(
		api.GET('/api/v1/suggestions', { fetch, params: { query: { status, cursor, limit: 20 } } })
	);
	return { view: 'mine' as const, status, page };
};
