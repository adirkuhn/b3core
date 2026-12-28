import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { cellsOf, freshQuotes, moved, nextDelay } from './live';

const now = new Date('2026-12-28T15:00:30Z');
const quote = (ticker: string, over: Partial<Schemas['RealtimeQuote']> = {}): Schemas['RealtimeQuote'] => ({
	ticker,
	last: 7.75,
	bid: 7.7,
	ask: 7.8,
	spread: 0.1,
	open: null,
	high: null,
	low: null,
	previous_close: null,
	trades: null,
	volume: null,
	traded_at: null,
	quoted_at: '2026-12-28T15:00:00Z',
	...over
});

describe('nextDelay', () => {
	it('asks every 15 seconds, and waits longer after each failure, up to 2 minutes', () => {
		expect([0, 1, 2, 3, 4, 9].map(nextDelay)).toEqual([15_000, 30_000, 60_000, 120_000, 120_000, 120_000]);
	});
});

describe('freshQuotes', () => {
	it('keeps the quotes of the last 15 minutes by ticker', () => {
		const got = freshQuotes([quote('PETR4'), quote('PETRA359', { quoted_at: '2026-12-28T14:40:00Z' })], now);
		expect([...got.keys()]).toEqual(['PETR4']);
	});
});

describe('moved', () => {
	it('tells the tickers whose price changed, and none on the first read', () => {
		const before = new Map([
			['PETRA359', quote('PETRA359')],
			['PETRA360', quote('PETRA360')]
		]);
		const after = new Map([
			['PETRA359', quote('PETRA359', { bid: 7.72 })],
			['PETRA360', quote('PETRA360', { quoted_at: '2026-12-28T15:00:15Z' })],
			['PETRA361', quote('PETRA361')]
		]);
		expect([...moved(before, after)]).toEqual(['PETRA359']);
		expect(moved(new Map(), after).size).toBe(0);
	});
});

describe('cellsOf', () => {
	const option = { close: 7.5, bid: 7.4, ask: 7.6 };
	it('takes the prices of Profit, and its time, over those of the chain', () => {
		expect(cellsOf(option, quote('PETRA359', { last: null }))).toEqual({
			last: 7.5,
			bid: 7.7,
			ask: 7.8,
			at: '2026-12-28T15:00:00Z',
			live: true
		});
	});
	it('keeps the chain without a quote', () => {
		expect(cellsOf(option, undefined)).toEqual({ last: 7.5, bid: 7.4, ask: 7.6, live: false });
		expect(cellsOf({ close: 1 }, undefined)).toEqual({
			last: 1,
			bid: undefined,
			ask: undefined,
			live: false
		});
	});
});
