import type { Spec } from '#lib/docs/spec.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch }) => {
	const response = await fetch('/openapi.json');
	if (!response.ok) error(503, t('docs.unavailable'));
	return { spec: (await response.json()) as Spec };
};
