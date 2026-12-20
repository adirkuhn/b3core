import type { Spec } from '#lib/docs/spec.ts';
import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	const response = await fetch('/openapi.json');
	if (!response.ok) error(503, 'The API reference cannot be loaded. Try again in a moment.');
	return { spec: (await response.json()) as Spec };
};
