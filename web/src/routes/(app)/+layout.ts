import { findUser, requireUser } from '#lib/api/load.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch }) => ({ user: requireUser(await findUser(fetch)) });
