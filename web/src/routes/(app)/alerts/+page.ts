import { api } from '#lib/api/client.ts';
import { loaded, loadedIfFound } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, depends }) => {
	depends('app:notifications');
	const [rule, telegram, inbox] = await Promise.all([
		loadedIfFound(api.GET('/api/v1/alerts/rules', { fetch })),
		loaded(api.GET('/api/v1/notifications/telegram', { fetch })),
		loaded(api.GET('/api/v1/notifications', { fetch, params: { query: { limit: 50 } } }))
	]);
	return { rule, telegram, inbox };
};
