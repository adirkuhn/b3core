import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { curveAt, curveWithin, payoffPoints, priceRange, profitAt } from './payoff.ts';

const leg = (
	side: 'buy' | 'sell',
	instrument: 'call' | 'put' | 'stock',
	strike: number,
	price: number,
	quantity = 100
) => ({ side, instrument, ticker: 'X', strike, price, quantity }) as Schemas['Leg'];

describe('payoff', () => {
	const spread = [leg('buy', 'call', 40, 2), leg('sell', 'call', 44, 0.5)];

	it('adds the legs at expiry, for their quantities', () => {
		expect(profitAt(spread, 38)).toBeCloseTo(-150);
		expect(profitAt(spread, 41.5)).toBeCloseTo(0);
		expect(profitAt(spread, 50)).toBeCloseTo(250);
		expect(profitAt([leg('buy', 'stock', 0, 40), leg('sell', 'call', 42, 1)], 45)).toBeCloseTo(300);
		// A suggestion leg has no quantity: one unit.
		expect(profitAt([{ side: 'buy', instrument: 'put', ticker: 'X', strike: 40, price: 1 }], 37)).toBeCloseTo(
			2
		);
	});

	it('draws the corners exactly, between the ends of the range', () => {
		expect(payoffPoints(spread, [30, 50])).toEqual([
			{ price: 30, profit: -150 },
			{ price: 40, profit: -150 },
			{ price: 44, profit: 250 },
			{ price: 50, profit: 250 }
		]);
	});

	it('shows every strike and the price with room around them', () => {
		const [low, high] = priceRange(spread, 41);
		expect(low).toBeLessThan(40 * 0.95);
		expect(high).toBeGreaterThan(44 * 1.05);
		expect(low).toBeGreaterThanOrEqual(0);
		// A target or stop far away is drawn too.
		expect(priceRange(spread, 41, [30])[0]).toBeLessThan(30);
	});
});

describe('a curve from the server', () => {
	const curve = [
		{ price: 10, profit: -1 },
		{ price: 20, profit: 1 },
		{ price: 30, profit: 0 }
	];
	it('reads between its points, and keeps its ends beyond them', () => {
		expect(curveAt(curve, 15)).toBeCloseTo(0);
		expect(curveAt(curve, 25)).toBeCloseTo(0.5);
		expect(curveAt(curve, 5)).toBe(-1);
		expect(curveAt(curve, 40)).toBe(0);
	});
	it('keeps the points inside a range, with its ends', () => {
		expect(curveWithin(curve, [12, 25])).toEqual([
			{ price: 12, profit: expect.closeTo(-0.6) },
			{ price: 20, profit: 1 },
			{ price: 25, profit: 0.5 }
		]);
	});
});
