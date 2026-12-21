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
