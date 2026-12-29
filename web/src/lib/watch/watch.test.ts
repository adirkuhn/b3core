import { describe, expect, it } from 'vitest';
import { distance, fromTarget, parsePrice, reached, toTarget, liveBar, liveOf } from './watch';

describe('parsePrice', () => {
	it('reads a price with a comma or a point, and empty as none', () => {
		expect(parsePrice('36,5')).toBe(36.5);
		expect(parsePrice(' 41.25 ')).toBe(41.25);
		expect(parsePrice('')).toBeUndefined();
		expect(Number.isNaN(parsePrice('abc'))).toBe(true);
		expect(Number.isNaN(parsePrice('1.000,50'))).toBe(true);
	});
});

describe('targets', () => {
	it('keeps a credit negative, as the API does', () => {
		expect(toTarget(0.3, 'credit')).toBe(-0.3);
		expect(toTarget(0.3, 'debit')).toBe(0.3);
		expect(fromTarget(-0.3)).toEqual({ value: 0.3, side: 'credit' });
		expect(fromTarget(0.25)).toEqual({ value: 0.25, side: 'debit' });
	});
	it('tells when the idea costs no more than the entry', () => {
		expect(reached({ target: -0.3, idea: { cost: -0.4 } })).toBe(true);
		expect(reached({ target: -0.3, idea: { cost: -0.2 } })).toBe(false);
		expect(reached({ target: -0.3 })).toBe(false);
	});
});

it('measures how far the close is from a level', () => {
	expect(distance(38, 40)).toBeCloseTo(-0.05);
	expect(distance(38, undefined)).toBeUndefined();
});

it('shows a bar of MetaTrader 5 only on its own day in São Paulo', () => {
	const bars = [{ at: '2026-12-22T13:00:00Z' }, { at: '2026-12-23T02:00:00Z' }];
	expect(liveBar(bars, new Date('2026-12-22T22:00:00Z'))).toEqual({ at: '2026-12-23T02:00:00Z' });
	expect(liveBar(bars, new Date('2026-12-23T12:00:00Z'))).toBeUndefined();
	expect(liveBar([], new Date())).toBeUndefined();
});

it('takes the fresh quote of Profit over the bar of MetaTrader 5', () => {
	const now = new Date('2026-12-22T17:20:00Z');
	const bars = [{ at: '2026-12-22T17:05:00Z', close: 30 }];
	const quote = { last: 30.4, quoted_at: '2026-12-22T17:18:00Z' };
	expect(liveOf(bars, quote, now)).toEqual({ price: 30.4, at: '2026-12-22T17:18:00Z', source: 'profit' });
	expect(liveOf(bars, { ...quote, quoted_at: '2026-12-22T17:00:00Z' }, now)).toEqual({
		price: 30,
		at: '2026-12-22T17:05:00Z',
		source: 'mt5'
	});
	expect(liveOf([], { ...quote, last: null }, now)).toBeUndefined();
	expect(liveOf(undefined, quote, new Date('2026-12-23T12:00:00Z'))).toBeUndefined();
	expect(liveOf(undefined, quote, now)?.source).toBe('profit');
	// A quote sent fresh for longer stays fresh for that long.
	const round = { last: 30.4, quoted_at: '2026-12-22T17:00:00Z', fresh_until: '2026-12-22T17:20:00Z' };
	expect(liveOf(bars, round, now)?.source).toBe('profit');
});
