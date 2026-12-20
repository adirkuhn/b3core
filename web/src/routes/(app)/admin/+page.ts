import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

const mostCounted = 100;

export const load: PageLoad = async ({ fetch }) => {
	const [outbox, events, letters] = await Promise.all([
		loaded(api.GET('/api/v1/admin/outbox', { fetch })),
		loaded(api.GET('/api/v1/admin/events', { fetch, params: { query: { limit: 10 } } })),
		loaded(
			api.GET('/api/v1/admin/dead-letters', {
				fetch,
				params: { query: { status: 'open', limit: mostCounted } }
			})
		)
	]);
	const openLetters = letters.next_cursor ? `${mostCounted}+` : letters.items.length;
	return { outbox, events: events.items, openLetters };
};
