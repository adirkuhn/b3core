import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith, problem } from '#lib/testing.ts';
import Page from './+page.svelte';

const navigation = vi.hoisted(() => ({ invalidate: vi.fn() }));
vi.mock('$app/navigation', () => navigation);
beforeEach(() => navigation.invalidate.mockReset());

const item: Schemas['WatchItem'] = {
	ticker: 'PETR4',
	buy_below: 36,
	updated_at: '2026-12-22T20:00:00Z',
	last: { date: '2026-12-22', open: 36.9, high: 37.1, low: 35.8, close: 36.2, change: -0.0123 },
	entries: [
		{
			structure: 'fence',
			target: -0.3,
			updated_at: '2026-12-22T20:00:00Z',
			idea: {
				structure: 'fence',
				date: '2026-12-22',
				expiry: '2027-01-15',
				cost: -0.4,
				prob_chart: 0.6,
				prob_theoretical: 0.55
			}
		}
	],
	signals: [
		{ name: 'rsi_divergence', direction: 'bearish', date: '2026-12-22', level: 38, status: 'pending' }
	],
	ideas: [
		{
			structure: 'fence',
			date: '2026-12-22',
			expiry: '2027-01-15',
			cost: -0.4,
			prob_chart: 0.6,
			prob_theoretical: 0.55
		},
		{
			structure: 'bull_call_spread',
			date: '2026-12-22',
			expiry: '2027-01-15',
			cost: 0.8,
			prob_chart: 0.5,
			prob_theoretical: 0.45
		}
	]
};

const show = (items: Schemas['WatchItem'][] = [item]) =>
	render(Page, { props: { data: { watchlist: { items } } } as never });

it('shows the delayed close, the setups, the entries and the ideas', () => {
	show();
	const card = within(screen.getByRole('article'));
	expect(card.getByText('close of Dec 22, 2026, delayed')).toBeTruthy();
	expect(card.getByText('−1.2%')).toBeTruthy();
	expect(card.getByText(/RSI divergence, Dec 22, 2026, Level\s+38\.00/)).toBeTruthy();
	expect(card.getByText('Reached')).toBeTruthy();
	expect(card.getByText('Chart probability')).toBeTruthy();
	expect(card.getByText('Theoretical probability')).toBeTruthy();
	// A followed structure is not offered again.
	expect(card.getAllByRole('button', { name: 'Follow entry' }).length).toBe(1);
});

it('labels the price of the MetaTrader 5 with its time', () => {
	const live = { at: '2026-12-22T15:40:00Z', price: 36.3, source: 'mt5' };
	render(Page, { props: { data: { watchlist: { items: [item] }, live: { PETR4: live } } } as never });
	const card = within(screen.getByRole('article'));
	expect(card.getByText('real time (MT5), 12:40')).toBeTruthy();
	expect(card.getByText('36.30')).toBeTruthy();
});

it('labels the quote of Profit with its time', () => {
	const live = { at: '2026-12-22T15:41:00Z', price: 36.35, source: 'profit' };
	render(Page, { props: { data: { watchlist: { items: [item] }, live: { PETR4: live } } } as never });
	const card = within(screen.getByRole('article'));
	expect(card.getByText('real time (Profit), 12:41')).toBeTruthy();
	expect(card.getByText('36.35')).toBeTruthy();
});

it('adds a share in capitals with its prices', async () => {
	const sent = answerWith(200, { ...item, entries: [], signals: [], ideas: [] });
	show([]);
	expect(screen.getByText('No share yet. Type a ticker above to start.')).toBeTruthy();
	await fireEvent.input(screen.getByLabelText('Share'), { target: { value: 'vale3' } });
	await fireEvent.input(screen.getByLabelText('Buy at or below'), { target: { value: '60,5' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Watch' }));
	await waitFor(() => expect(sent.length).toBe(1));
	expect(sent[0]).toMatchObject({
		method: 'PUT',
		path: '/api/v1/watchlist/VALE3',
		body: { buy_below: 60.5 }
	});
	await waitFor(() => expect(navigation.invalidate).toHaveBeenCalledWith('app:watch'));
});

it('refuses a price to buy above the price to sell', async () => {
	show([]);
	await fireEvent.input(screen.getByLabelText('Share'), { target: { value: 'VALE3' } });
	await fireEvent.input(screen.getByLabelText('Buy at or below'), { target: { value: '70' } });
	await fireEvent.input(screen.getByLabelText('Sell at or above'), { target: { value: '60' } });
	expect(screen.getByRole('alert').textContent).toContain('price to buy below the price to sell');
	expect((screen.getByRole('button', { name: 'Watch' }) as HTMLButtonElement).disabled).toBe(true);
});

it('follows an idea as a credit, kept negative', async () => {
	const sent = answerWith(200, {
		structure: 'bull_call_spread',
		target: -0.5,
		updated_at: '2026-12-22T20:00:00Z'
	});
	show();
	await fireEvent.click(screen.getByRole('button', { name: 'Follow entry' }));
	expect((screen.getByLabelText('Price per unit') as HTMLInputElement).value).toBe('0.8');
	await fireEvent.input(screen.getByLabelText('Price per unit'), { target: { value: '0,5' } });
	await fireEvent.change(screen.getByLabelText('As a'), { target: { value: 'credit' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Follow' }));
	await waitFor(() => expect(sent.length).toBe(1));
	expect(sent[0]).toMatchObject({
		method: 'PUT',
		path: '/api/v1/watchlist/PETR4/entries/bull_call_spread',
		body: { target: -0.5 }
	});
});

it('tells a full watchlist', async () => {
	answerWith(409, problem(409, 'WATCHLIST_FULL'));
	show([]);
	await fireEvent.input(screen.getByLabelText('Share'), { target: { value: 'VALE3' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Watch' }));
	await waitFor(() => expect(screen.getByText(/at most 50 shares, and 10 entries/)).toBeTruthy());
});
