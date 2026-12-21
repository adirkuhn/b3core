import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/** Any other address, so that the error page keeps the header. */
export const load: PageLoad = () => error(404);
