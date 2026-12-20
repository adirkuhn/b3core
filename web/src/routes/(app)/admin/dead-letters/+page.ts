import { api, type Schemas } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

type Status = Schemas['DeadLetterStatus'];

export const load: PageLoad = async ({ fetch, url }) => {
	// The API refuses an unknown status.
	const status = (url.searchParams.get('status') || undefined) as Status | undefined;
	const cursor = url.searchParams.get('cursor') || undefined;
	const page = await loaded(
		api.GET('/api/v1/admin/dead-letters', { fetch, params: { query: { status, cursor } } })
	);
	return { page, status };
};
