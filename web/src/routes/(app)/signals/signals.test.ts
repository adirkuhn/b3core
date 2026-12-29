import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import Page from './+page.svelte';

const navigation = vi.hoisted(() => ({ goto: vi.fn() }));
vi.mock('$app/navigation', () => navigation);
const state = vi.hoisted(() => ({ page: { url: new URL('http://localhost/signals?cursor=100') } }));
vi.mock('$app/state', () => state);
beforeEach(() => navigation.goto.mockReset());

const signal: Schemas['Signal'] = {
	uri: 'urn:b3lab:signal:PETR4:rsi_early_breakout:bullish:2026-12-18',
	ticker: 'PETR4',
	name: 'PETROBRAS PN',
	close: 41,
	distance: 0.025,
	liquidity: 1.25e9,
	watched: false,
	confirmed_on: '2026-12-21',
	setup: {
		name: 'rsi_early_breakout',
		direction: 'bullish',
		date: '2026-12-18',
		level: 40,
		status: 'confirmed',
		rsi_line: { from: { date: '2026-11-18', value: 68.23 }, to: { date: '2026-12-18', value: 51.4 } }
	}
} as Schemas['Signal'];

const show = (items: Schemas['Signal'][]) =>
	render(Page, { props: { data: { page: { items, total: items.length }, query: {} } } as never });

it('lists each signal with its link, level and state', () => {
	show([
		signal,
		{
			...signal,
			uri: 'x',
			ticker: 'VALE3',
			confirmed_on: undefined,
			setup: { ...signal.setup, direction: 'bearish' }
		}
	]);
	expect(screen.getByRole('link', { name: 'PETR4' }).getAttribute('href')).toBe('/assets/PETR4');
	expect(screen.getByText(/Confirmed on Dec 21/)).toBeTruthy();
	expect(screen.getByText('Waiting for the price', { selector: 'td' })).toBeTruthy();
	expect(screen.getAllByText(/68\.2 → 51\.4/).length).toBe(2);
	expect(screen.getByText('It is no investment advice.')).toBeTruthy();
});

it('marks the shares of the watchlist, which come first', () => {
	show([{ ...signal, ticker: 'VALE3', uri: 'y', watched: true }, signal]);
	const rows = screen.getAllByRole('row').slice(1);
	expect(rows[0]?.textContent).toContain('VALE3');
	expect(rows[0]?.textContent).toContain('Watching');
	expect(rows[1]?.textContent).not.toContain('Watching');
});

it('shows a re-entry without a level', () => {
	show([
		{
			...signal,
			distance: undefined,
			confirmed_on: undefined,
			setup: { name: 'bollinger_reentry', direction: 'bullish', date: '2026-12-18' }
		}
	]);
	expect(screen.getByText('Closed outside, closed back inside', { selector: 'td' })).toBeTruthy();
	expect(screen.getAllByText('–').length).toBeGreaterThanOrEqual(3);
});

it('says when nothing matches', () => {
	show([]);
	expect(screen.getByText(/No signal in the last 10 sessions/)).toBeTruthy();
});

it('changes the filter from the first page', async () => {
	show([signal]);
	await fireEvent.change(screen.getByLabelText('Direction'), { target: { value: 'bearish' } });
	expect(navigation.goto).toHaveBeenCalledWith('?direction=bearish', { reset: false });
});

it('shows the previews of Profit apart from the signals', () => {
	render(Page, {
		props: {
			data: {
				page: { items: [signal], total: 1 },
				query: {},
				previews: [
					{
						id: 'n',
						uri: 'urn:b3lab:notification:n',
						kind: 'previewed',
						ticker: 'VALE3',
						date: '2026-12-28',
						setup: 'rsi_early_breakout',
						direction: 'bullish',
						level: 70,
						price: 68.5,
						source: 'profit',
						quoted_at: '2026-12-28T15:42:00Z',
						created_at: '2026-12-28T15:42:00Z'
					}
				]
			}
		} as never
	});
	const previews = screen.getByRole('region', { name: /previews of today/i });
	expect(previews.textContent).toMatch(/VALE3/);
	expect(previews.textContent).not.toMatch(/PETR4/);
});
