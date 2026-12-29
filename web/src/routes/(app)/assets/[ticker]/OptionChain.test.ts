import { render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { LiveFamily } from '#lib/realtime/family.svelte.ts';
import OptionChain from './OptionChain.svelte';

const option = (ticker: string, kind: 'call' | 'put', strike: number): Schemas['OptionQuote'] => ({
	ticker,
	uri: '',
	underlying: 'PETR4',
	expiry: '2027-01-15',
	date: '2026-12-23',
	kind,
	style: 'american',
	strike,
	open: 1,
	high: 1,
	low: 1,
	close: 1.11,
	bid: 1.1,
	ask: 1.12,
	trades: 1,
	quantity: 1,
	volume: 1,
	spot: 41
});

it('shows in bold the prices that Profit sent, and tells how many and when', () => {
	const now = new Date('2026-12-28T15:00:30Z');
	vi.setSystemTime(now);
	const family = new LiveFamily(
		async () => [],
		() => now
	);
	family.seed([
		{
			ticker: 'PETRA41',
			last: 2.25,
			bid: 2.24,
			ask: 2.27,
			spread: 0.03,
			open: null,
			high: null,
			low: null,
			previous_close: null,
			trades: null,
			volume: null,
			traded_at: null,
			quoted_at: '2026-12-28T15:00:00Z',
			fresh_until: '2026-12-28T15:15:00Z'
		}
	]);
	render(OptionChain, {
		props: { options: [option('PETRA41', 'call', 41), option('PETRM41', 'put', 41)], spot: 41, family }
	});
	expect(screen.getByText('2.24').className).toContain('live');
	expect(screen.getByText('2.27').className).toContain('live');
	// The put, which Profit did not send, keeps the prices of the close.
	expect(screen.getAllByText('1.10')[0]?.className).not.toContain('live');
	expect(screen.getByText(/1 options with prices of your Profit, the latest at/)).toBeTruthy();
	vi.useRealTimers();
});

it('shows the IV and delta at the live spot in bold where they were valued', () => {
	const valued = new Map([
		[
			'PETRA41',
			{
				ticker: 'PETRA41',
				mid: 2.25,
				volatility: 0.314,
				greeks: { delta: 0.55, gamma: 0.1, theta: -0.02, vega: 0.05 },
				quoted_at: '2026-12-28T15:00:00Z'
			}
		]
	]);
	render(OptionChain, {
		props: { options: [option('PETRA41', 'call', 41), option('PETRM41', 'put', 41)], spot: 41, valued }
	});
	expect(screen.getByText('31.4%').className).toContain('live');
	expect(screen.getByText('0.55').className).toContain('live');
});

it('tells the median spread of each option and marks a thin book', () => {
	const spreads = new Map([
		['PETRA41', { ticker: 'PETRA41', minutes: 300, both_sides: 280, median: 0.04 }],
		['PETRM41', { ticker: 'PETRM41', minutes: 300, both_sides: 100, median: 0.2 }]
	]);
	render(OptionChain, {
		props: { options: [option('PETRA41', 'call', 41), option('PETRM41', 'put', 41)], spot: 41, spreads }
	});
	expect(screen.getByText('median spread 4.0%')).toBeTruthy();
	expect(screen.getByText('median spread 20.0%').parentElement?.className).toContain('thin');
});
