import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import MarketIdeas from './MarketIdeas.svelte';

const idea: Schemas['MarketIdea'] = {
	underlying: 'ABCD4',
	date: '2026-12-22',
	structure: 'bull_put_spread',
	regime: 'uptrend',
	iv_bracket: 'middle',
	season: 'ordinary',
	expiry: '2027-01-15',
	legs: [
		{ side: 'sell', instrument: 'put', ticker: 'ABCDM300', strike: 30, price: 1.2, quantity: 1 },
		{ side: 'buy', instrument: 'put', ticker: 'ABCDM280', strike: 28, price: 0.5, quantity: 1 }
	],
	cost: -0.7,
	max_profit: 0.7,
	max_loss: 1.3,
	breakevens: [29.3],
	levels: { entry: 32 },
	prob_chart: 0.75,
	prob_theoretical: 0.62
};

it('lists the ideas of the market with each probability apart and a link to the asset', () => {
	render(MarketIdeas, { page: { items: [idea], total: 1 }, structure: undefined });
	const link = screen.getByRole('link', { name: 'ABCD4' });
	expect(link.getAttribute('href')).toBe('/assets/ABCD4');
	const row = link.closest('tr');
	expect(row?.textContent).toContain('75');
	expect(row?.textContent).toContain('62');
	expect(screen.getByLabelText('Structure')).toBeTruthy();
});

it('tells when nothing fits the filter', () => {
	render(MarketIdeas, { page: { items: [], total: 0 }, structure: 'iron_condor' });
	expect(screen.getByText(/No idea of the engine fits/)).toBeTruthy();
	expect((screen.getByLabelText('Structure') as HTMLSelectElement).value).toBe('iron_condor');
});
