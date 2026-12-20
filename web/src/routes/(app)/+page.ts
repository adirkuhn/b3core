import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent }) => {
	redirect(303, (await parent()).user.platform_admin ? '/admin' : '/account');
};
