import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/** The market opens on the first asset of the list, the most traded by default. */
export const load: PageLoad = async ({ parent, url }) => {
	const { assets } = await parent();
	if (assets[0]) redirect(307, `/assets/${assets[0].ticker}${url.search}`);
	return {};
};
