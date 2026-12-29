import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { cellsOf, freshQuotes, illiquid, liveCandle, moved, nextDelay } from './live';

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
	fresh_until: '2026-12-28T15:15:00Z',
	...over
});

describe('nextDelay', () => {
	it('asks every 15 seconds, and waits longer after each failure, up to 2 minutes', () => {
		expect([0, 1, 2, 3, 4, 9].map((n) => nextDelay(n))).toEqual([
			15_000, 30_000, 60_000, 120_000, 120_000, 120_000
		]);
	});
	it('asks at the pace given, such as every 5 seconds while the share is live', () => {
		expect([0, 1, 9].map((n) => nextDelay(n, 5_000))).toEqual([5_000, 10_000, 120_000]);
	});
});

describe('freshQuotes', () => {
	it('keeps the quotes of the last 15 minutes by ticker', () => {
		const got = freshQuotes(
			[
				quote('PETR4'),
				quote('PETRA359', { quoted_at: '2026-12-28T14:40:00Z', fresh_until: '2026-12-28T14:55:00Z' })
			],
			now
		);
		expect([...got.keys()]).toEqual(['PETR4']);
	});
	it('keeps a weekly of a round until the time it is fresh for', () => {
		const weekly = quote('PETRL41W5', {
			quoted_at: '2026-12-28T14:42:00Z',
			fresh_until: '2026-12-28T15:02:00Z'
		});
		expect([...freshQuotes([weekly], now).keys()]).toEqual(['PETRL41W5']);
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

describe('liveCandle', () => {
	const bar = (date: string, provisional?: true) => ({
		date,
		open: 40,
		high: 41,
		low: 39,
		close: 40.5,
		provisional
	});
	const share = quote('PETR4', { open: 41, high: 42, low: 40.8, last: 41.6 });
	it('draws the session of today from Profit until its official bar comes', () => {
		expect(liveCandle([bar('2026-12-23')], share, now)).toEqual({
			date: '2026-12-28',
			open: 41,
			high: 42,
			low: 40.8,
			close: 41.6
		});
		expect(liveCandle([bar('2026-12-23'), bar('2026-12-28', true)], share, now)?.close).toBe(41.6);
	});
	it('draws none over the official bar, without a full quote, or when stale', () => {
		expect(liveCandle([bar('2026-12-28')], share, now)).toBeUndefined();
		expect(liveCandle([bar('2026-12-23')], { ...share, high: null }, now)).toBeUndefined();
		expect(liveCandle([bar('2026-12-23')], share, new Date('2026-12-28T15:30:00Z'))).toBeUndefined();
	});
	it('keeps the candle whole when the last is out of the range Profit sent', () => {
		expect(liveCandle([bar('2026-12-23')], { ...share, last: 42.3 }, now)?.high).toBe(42.3);
	});
});

describe('illiquid', () => {
	it('marks a median spread over 10% of the mid', () => {
		const stat = (median?: number) => ({ ticker: 'PETRA41', minutes: 10, both_sides: 10, median });
		expect(illiquid(stat(0.12))).toBe(true);
		expect(illiquid(stat(0.1))).toBe(false);
		expect(illiquid(stat())).toBe(false);
		expect(illiquid(undefined)).toBe(false);
	});
});
