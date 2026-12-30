import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith } from '#lib/testing.ts';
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
				{ ticker: 'PETRA44', priced: 'close', kept: 'no_bid' }
			],
			cost: 1.35,
			breakevens: [42.35],
			levels: { entry: 1.35, target_upper: 44, stop_lower: 39 },
			max_profit: 1.65,
			max_loss: 1.35,
			plan: { exit_by: '2027-01-08', take_profit: 2.5 },
			prob_chart: 0.75,
			prob_theoretical: 0.41
		}
	]
};

it('shows each leg with where its price came from, and the three odds apart', () => {
	render(LiveIdeas, { props: { ideas } });
	const legs = screen
		.getAllByRole('row')
		.slice(1)
		.map((row) => (row.textContent ?? '').replace(/\s+/g, ' '));
	expect(legs[0]).toMatch(/PETRA41.*2\.10.*Profit, /);
	expect(legs[1]).toMatch(/PETRA44.*0\.75.*close/);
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

it('shows a live idea in the card of every idea, without the actions of a saved one', async () => {
	const onchoose = vi.fn();
	render(LiveIdeas, { props: { ideas, onchoose } });
	expect(screen.getByRole('region', { name: 'Plan' })).toBeTruthy();
	expect(screen.getByText(/^Profit, /)).toBeTruthy();
	expect(screen.queryByRole('button', { name: 'I executed this' })).toBeNull();
	expect(screen.queryByRole('button', { name: 'Ignore' })).toBeNull();
	await fireEvent.click(screen.getByRole('button', { name: 'Show on the chart' }));
	expect(onchoose).toHaveBeenCalledWith(
		expect.objectContaining({ id: 'live-0', structure: 'bull_call_spread' })
	);
});

it('tells why a leg kept the close and warns that the cost mixes it in', () => {
	render(LiveIdeas, { props: { ideas } });
	expect(screen.getByText('close: nobody bids in Profit')).toBeTruthy();
	expect(screen.getByText('The cost and the profit use the close in 1 leg.')).toBeTruthy();
});

it('simulates the exit at the prices and the day of Profit', async () => {
	const sent = answerWith(200, { days: ['2026-12-28'], points: [], unpriced: [0] });
	vi.useFakeTimers({ now: new Date('2026-12-28T15:00:05Z'), toFake: ['Date'] });
	render(LiveIdeas, { props: { ideas } });
	await fireEvent.click(screen.getByRole('button', { name: 'Simulate the exit' }));
	expect(await screen.findByText(/no volatility/)).toBeTruthy();
	expect(sent[0]?.body).toMatchObject({ spot: 41.5, date: '2026-12-28', day: '2027-01-08' });
	vi.useRealTimers();
});
