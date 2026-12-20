import { api } from '#lib/api/client.ts';
import { loaded } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => ({
	settings: (await loaded(api.GET('/api/v1/admin/settings', { fetch }))).items
});
