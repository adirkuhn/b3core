import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

// The statements moved to the page of the asset; old links still land there.
export const load: PageLoad = ({ params }) => redirect(308, `/assets/${encodeURIComponent(params.ticker)}`);
