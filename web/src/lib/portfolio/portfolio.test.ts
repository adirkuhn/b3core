import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { split, totals } from './portfolio.ts';

const holding = (h: Partial<Schemas['Holding']>): Schemas['Holding'] => ({
	ticker: 'ABCD4',
	quantity: 0,
	cost: 0,
	average_price: 0,
	realised_profit: 0,
	income: 0,
	incomplete: false,
	...h
});

it('keeps the sold out holdings apart', () => {
	const held = holding({ ticker: 'ABCD4', quantity: 10 });
	const sold = holding({ ticker: 'WXYZ3', realised_profit: 5 });
	expect(split([sold, held])).toEqual({ held: [held], sold: [sold] });
});

it('adds the market value only of the holdings with a close', () => {
	const sum = totals([
		holding({ quantity: 10, cost: 100, market_value: 120, open_profit: 20, realised_profit: 3, income: 1 }),
		holding({ quantity: 5, cost: 50, realised_profit: -1, income: 2 })
	]);
	expect(sum).toEqual({ cost: 150, marketValue: 120, openProfit: 20, unpriced: 1, realised: 2, income: 3 });
});
