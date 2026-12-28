import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import Previews from './Previews.svelte';

const preview: Schemas['Notification'] = {
	id: 'n',
	uri: 'urn:b3lab:notification:n',
	kind: 'previewed',
	ticker: 'PETR4',
	date: '2026-12-28',
	setup: 'rsi_early_breakout',
	direction: 'bullish',
	level: 43,
	price: 41.6,
	source: 'profit',
	quoted_at: '2026-12-28T15:42:00Z',
	created_at: '2026-12-28T15:42:00Z'
};

it('shows the previews apart, as not confirmed, with the time of Profit', () => {
	render(Previews, { props: { previews: [preview] } });
	const region = screen.getByRole('region', { name: /previews of today/i });
	expect(region.textContent).toMatch(/not confirmed/i);
	expect(screen.getByRole('link', { name: 'PETR4' }).getAttribute('href')).toBe('/assets/PETR4');
	expect(region.textContent).toMatch(/41\.60/);
	expect(region.textContent).toMatch(/43\.00/);
	expect(region.textContent).toMatch(/real time \(Profit\)/);
});

it('shows nothing without previews', () => {
	const { container } = render(Previews, { props: { previews: [] } });
	expect(container.textContent?.trim()).toBe('');
});
