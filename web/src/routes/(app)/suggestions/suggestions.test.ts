import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import { answerWith } from '#lib/testing.ts';
import Page from './+page.svelte';
import { load } from './+page.ts';

const get = (search: string) =>
	load({
		fetch: globalThis.fetch,
		url: new URL(`http://localhost/suggestions${search}`)
	} as never) as Promise<object>;

it('keeps the options under their own tab', async () => {
	answerWith(200, { items: [] });
	render(Page, { props: { data: (await get('?status=open')) as never } } as never);
	expect(screen.getByRole('link', { name: 'Options' }).getAttribute('aria-current')).toBe('page');
	expect(screen.getByRole('link', { name: 'Open' }).getAttribute('aria-current')).toBe('page');
});

it('shows the swing trades in a tab of their own, with the filter asked for', async () => {
	const sent = answerWith(200, { session: '2026-12-30', watched: [], most_traded: [] });
	const data = await get('?view=swing&direction=bearish&setup=nonsense');
	expect(sent[0]?.path).toBe('/api/v1/swing-ideas?direction=bearish');
	render(Page, { props: { data: data as never } } as never);
	expect(screen.getByRole('link', { name: 'Swing trade' }).getAttribute('aria-current')).toBe('page');
	expect(screen.queryByRole('link', { name: 'Open' })).toBeNull();
});
