import type { Schemas } from '#lib/api/client.ts';

type Holding = Schemas['Holding'];

/** Separates the holdings with shares from those that were sold out. */
export function split(holdings: Holding[]): { held: Holding[]; sold: Holding[] } {
	return {
		held: holdings.filter((h) => h.quantity > 0),
		sold: holdings.filter((h) => h.quantity === 0)
	};
}

/**
 * Sums the holdings. The market value and the open result cover only the
 * holdings with a stored close, and unpriced counts the others.
 */
export function totals(holdings: Holding[]) {
	const sum = { cost: 0, marketValue: 0, openProfit: 0, unpriced: 0, realised: 0, income: 0 };
	for (const h of holdings) {
		sum.cost += h.cost;
		sum.realised += h.realised_profit;
		sum.income += h.income;
		if (h.market_value === undefined || h.open_profit === undefined) {
			if (h.quantity > 0) sum.unpriced++;
			continue;
		}
		sum.marketValue += h.market_value;
		sum.openProfit += h.open_profit;
	}
	return sum;
}
