import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { distances, faded, freshQuote } from './today.ts';

const quote = (fetched_at: string): Schemas['DelayedQuote'] => ({
	price: 41.28,
	open: 41,
	high: 42,
	low: 40,
	change: 0.01,
	delay_minutes: 15,
	fetched_at
});

describe('freshQuote', () => {
	it('keeps a quote of a session after the last close', () => {
		expect(freshQuote(quote('2026-12-21T16:59:11Z'), '2026-12-18')?.price).toBe(41.28);
	});
	it('drops a quote once the close of its day is known', () => {
		expect(freshQuote(quote('2026-12-21T16:59:11Z'), '2026-12-21')).toBeUndefined();
	});
	it('counts the day in São Paulo', () => {
		expect(freshQuote(quote('2026-12-22T01:00:00Z'), '2026-12-21')).toBeUndefined();
	});
	it('accepts an asset without a quote', () => {
		expect(freshQuote(undefined, '2026-12-21')).toBeUndefined();
	});
});

describe('faded', () => {
	it('makes a resolved colour translucent', () => {
		expect(faded('rgb(10, 20, 30)')).toBe('rgba(10, 20, 30, 0.5)');
	});
	it('leaves other notations alone', () => {
		expect(faded('#888')).toBe('#888');
	});
});

describe('distances', () => {
	it('tells how far each level is and skips the absent ones', () => {
		expect(
			distances(40, [
				{ name: 'entry', price: 42 },
				{ name: 'stop', price: undefined },
				{ name: 'target', price: 38 }
			])
		).toEqual([
			{ name: 'entry', price: 42, change: expect.closeTo(0.05, 9) as number },
			{ name: 'target', price: 38, change: expect.closeTo(-0.05, 9) as number }
		]);
	});
});
