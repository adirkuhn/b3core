import { api, type Schemas } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import { isEngineStructure, oddsOf } from '#lib/market/ideas.ts';
import { swingQuery } from '#lib/swing/swing.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	if (url.searchParams.get('view') === 'swing') {
		const query = swingQuery(url.searchParams);
		const swing = await loaded(api.GET('/api/v1/swing-ideas', { fetch, params: { query } }));
		return { view: 'swing' as const, query, swing };
	}
	const cursor = url.searchParams.get('cursor') || undefined;
	if (url.searchParams.get('view') === 'market') {
		const value = url.searchParams.get('structure');
		const structure = isEngineStructure(value) ? value : undefined;
		const sort = oddsOf(url.searchParams.get('sort'), ['theoretical', 'chart'] as const) ?? 'theoretical';
		const ideas = await loaded(
			api.GET('/api/v1/ideas', { fetch, params: { query: { structure, sort, cursor, limit: 30 } } })
		);
		return { view: 'market' as const, structure, sort, ideas };
	}
	const status = (url.searchParams.get('status') || undefined) as Schemas['SuggestionStatus'] | undefined;
	const sort =
		oddsOf(url.searchParams.get('sort'), ['theoretical', 'historical', 'chart', 'newest'] as const) ??
		'theoretical';
	const page = await loaded(
		api.GET('/api/v1/suggestions', { fetch, params: { query: { status, sort, cursor, limit: 20 } } })
	);
	return { view: 'mine' as const, status, sort, page };
};
