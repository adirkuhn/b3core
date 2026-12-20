import { redirect } from '@sveltejs/kit';
import { findUser } from '#lib/api/load.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, url }) => {
	if (await findUser(fetch)) redirect(303, '/');
	return { errorCode: url.searchParams.get('error') };
};
