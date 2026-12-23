import { expect, it } from 'vitest';
import { apiQuery, fromQuery, tier, toQuery, type Filters } from './screener.ts';

it('tiers by the criteria that apply and missed', () => {
	expect(tier({ score: 6, applicable: 6 })).toBe('top');
	expect(tier({ score: 4, applicable: 6 })).toBe('decent');
	expect(tier({ score: 3, applicable: 6 })).toBe('avoid');
	// A bank without margin and debt: four of four is the top.
	expect(tier({ score: 4, applicable: 4 })).toBe('top');
	expect(tier({ score: 0, applicable: 0 })).toBe('avoid');
});

const blank: Filters = {
	sector: '',
	minLiquidity: '',
	minDividendYield: '',
	minPriceEarnings: '',
	maxPriceEarnings: '',
	minReturnOnEquity: '',
	minNetMargin: '',
	maxNetDebt: ''
};

it('turns percent and millions into the units of the API and back', () => {
	const filters = { ...blank, sector: 'Bancos', minLiquidity: '2,5', minDividendYield: '7', maxNetDebt: 'x' };
	const query = toQuery(filters);
	expect(query.toString()).toBe('sector=Bancos&min_liquidity=2500000&min_dividend_yield=0.07');
	expect(fromQuery(query)).toEqual({ ...filters, minLiquidity: '2.5', maxNetDebt: '' });
	query.set('cursor', '50');
	query.set('min_net_margin', 'NaN');
	expect(apiQuery(query)).toEqual({
		sector: 'Bancos',
		cursor: '50',
		min_liquidity: 2_500_000,
		min_dividend_yield: 0.07
	});
});
