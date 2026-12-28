import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import LiveIdeas from './LiveIdeas.svelte';

const ideas: Schemas['LiveIdeas'] = {
	ticker: 'PETR4',
	source: 'profit',
	spot: 41.5,
	quoted_at: '2026-12-28T15:00:00Z',
	date: '2026-12-23',
	items: [
		{
			underlying: 'PETR4',
			date: '2026-12-23',
			structure: 'bull_call_spread',
			regime: 'uptrend',
			iv_bracket: 'low',
			season: 'ordinary',
			expiry: '2027-01-15',
			legs: [
				{ side: 'buy', instrument: 'call', ticker: 'PETRA41', strike: 41, price: 2.1, quantity: 1 },
				{ side: 'sell', instrument: 'call', ticker: 'PETRA44', strike: 44, price: 0.75, quantity: 1 }
			],
			priced: [
				{ ticker: 'PETRA41', priced: 'profit', quoted_at: '2026-12-28T15:00:00Z' },
				{ ticker: 'PETRA44', priced: 'close' }
			],
			cost: 1.35,
			breakevens: [42.35],
			levels: { entry: 1.35 },
			prob_chart: 0.75,
			prob_theoretical: 0.41
		}
	]
};

it('shows each leg with where its price came from, and the three odds apart', () => {
	render(LiveIdeas, { props: { ideas } });
	expect(screen.getByText('PETRA41')).toBeTruthy();
	expect(screen.getByText('2.10')).toBeTruthy();
	expect(screen.getByText('close')).toBeTruthy();
	expect(screen.getByText(/You pay/)).toBeTruthy();
	expect(screen.getByText('75%')).toBeTruthy();
	expect(screen.getByText('41%')).toBeTruthy();
	expect(screen.getByText(/Not saved/)).toBeTruthy();
});

it('says when nothing fits', () => {
	render(LiveIdeas, { props: { ideas: { ...ideas, items: [] } } });
	expect(screen.getByText('No idea fits at the prices of now.')).toBeTruthy();
});

it('warns of a leg whose book was thin over the minutes kept', () => {
	const spreads = new Map([['PETRA44', { ticker: 'PETRA44', minutes: 300, both_sides: 200, median: 0.15 }]]);
	render(LiveIdeas, { props: { ideas, spreads } });
	expect(screen.getByText('thin book: median spread 15.0%')).toBeTruthy();
});
