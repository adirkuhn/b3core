import { findUser, requireUser } from '#lib/api/load.ts';
import { loadCustomNames } from '#lib/market/strategies.svelte.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch }) => {
	const user = requireUser(await findUser(fetch));
	// The names of the strategies admins built, for the ideas that carry their keys.
	await loadCustomNames(fetch);
	return { user };
};
