import type { Schemas } from '#lib/api/client.ts';

type Leg = Schemas['Leg'];
export type PayoffPoint = { price: number; profit: number };

const units = (l: Leg) => (l.quantity ?? 1) * (l.side === 'buy' ? 1 : -1);

function valueAt(l: Leg, spot: number): number {
	const strike = l.strike ?? 0;
	if (l.instrument === 'call') return Math.max(spot - strike, 0);
	if (l.instrument === 'put') return Math.max(strike - spot, 0);
	return spot;
}

/** The profit in reais at expiry when the share closes at a price. */
export function profitAt(legs: Leg[], spot: number): number {
	return legs.reduce((sum, l) => sum + units(l) * (valueAt(l, spot) - l.price), 0);
}

/** The profit is straight between strikes, so the strikes and the ends draw it exactly. */
export function payoffPoints(legs: Leg[], [low, high]: [number, number]): PayoffPoint[] {
	const strikes = legs.filter((l) => l.instrument !== 'stock').map((l) => l.strike ?? 0);
	const prices = [...new Set([low, ...strikes.filter((s) => s > low && s < high), high])].sort(
		(a, b) => a - b
	);
	return prices.map((price) => ({ price, profit: profitAt(legs, price) }));
}

/** The prices to draw: every strike, the price of the share and the marks, with room around them. */
export function priceRange(legs: Leg[], spot: number, marks: number[] = []): [number, number] {
	const prices = [
		spot,
		...marks,
		...legs.filter((l) => l.instrument !== 'stock').map((l) => l.strike ?? spot)
	];
	const low = Math.min(...prices);
	const high = Math.max(...prices);
	const room = Math.max((high - low) * 0.5, spot * 0.1);
	return [Math.max(0, low - room), high + room];
}

/**
 * Reads a curve sent by the server, linear between its points. Beyond its
 * ends it keeps the end value.
 */
export function curveAt(curve: PayoffPoint[], price: number): number {
	const first = curve[0];
	const last = curve.at(-1);
	if (!first || !last) return 0;
	if (price <= first.price) return first.profit;
	if (price >= last.price) return last.profit;
	const i = curve.findIndex((p) => p.price >= price);
	const a = curve[i - 1] ?? first;
	const b = curve[i] ?? last;
	return a.profit + ((b.profit - a.profit) * (price - a.price)) / (b.price - a.price || 1);
}

/** The points of a curve inside a range, with its ends read from the curve. */
export function curveWithin(curve: PayoffPoint[], [low, high]: [number, number]): PayoffPoint[] {
	return [
		{ price: low, profit: curveAt(curve, low) },
		...curve.filter((p) => p.price > low && p.price < high),
		{ price: high, profit: curveAt(curve, high) }
	];
}
