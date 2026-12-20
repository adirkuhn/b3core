import { requireAdmin } from '#lib/api/load.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ parent }) => {
	requireAdmin((await parent()).user);
};
