import { expect, it } from 'vitest';
import {
	apiQuery,
	blankFilters,
	choices,
	fromQuery,
	presetOf,
	presets,
	sortedBy,
	tier,
	toQuery,
	without
} from './screener.ts';

it('tiers by the criteria that apply and missed', () => {
	expect(tier({ score: 6, applicable: 6 })).toBe('top');
	expect(tier({ score: 4, applicable: 6 })).toBe('decent');
	expect(tier({ score: 3, applicable: 6 })).toBe('avoid');
	// A bank without margin and debt: four of four is the top.
	expect(tier({ score: 4, applicable: 4 })).toBe('top');
	expect(tier({ score: 0, applicable: 0 })).toBe('avoid');
});

const settings = {
	min_liquidity: 2_500_000,
	liquidity_sessions: 21,
	min_dividend_yield: 0.06,
	min_price_earnings: 3,
	max_price_earnings: 15,
	min_return_on_equity: 0.12,
	min_net_margin: 0.1,
	max_net_debt_to_ebitda: 3,
	min_profit_growth: 0,
	growth_years: 5
};

it('turns percent and millions into the units of the API and back', () => {
	const filters = {
		...blankFilters(),
		sector: 'Bancos',
		minLiquidity: '2,5',
		minDividendYield: '7',
		maxNetDebt: 'x'
	};
	const query = toQuery(filters);
	expect(query.toString()).toBe('sector=Bancos&min_liquidity=2500000&min_dividend_yield=0.07');
	expect(fromQuery(query)).toEqual({ ...filters, minLiquidity: '2.5', maxNetDebt: '' });
	expect(fromQuery(query, ',').minLiquidity).toBe('2,5');
	query.set('cursor', '50');
	query.set('min_net_margin', 'NaN');
	expect(apiQuery(query)).toEqual({
		sector: 'Bancos',
		cursor: '50',
		min_liquidity: 2_500_000,
		min_dividend_yield: 0.07
	});
});

it('leaves out the limits equal to the settings, so the defaults can stay in the form', () => {
	const filters = { ...blankFilters(), minLiquidity: '2,5', minReturnOnEquity: '15', minProfitGrowth: '0' };
	expect(toQuery(filters, settings).toString()).toBe('min_return_on_equity=0.15');
});

it('sends the modes, the lowest score and the order', () => {
	const filters = blankFilters();
	filters.modes.return_on_equity = 'required';
	filters.modes.net_margin = 'required';
	filters.modes.dividend_yield = 'ignored';
	filters.minScore = 'fair';
	filters.sort = 'price_earnings';
	const query = toQuery(filters);
	expect(query.toString()).toBe(
		'require=return_on_equity%2Cnet_margin&ignore=dividend_yield&min_score=fair&sort=price_earnings'
	);
	expect(fromQuery(query)).toEqual(filters);
	expect(apiQuery(query)).toEqual({
		require: ['return_on_equity', 'net_margin'],
		ignore: ['dividend_yield'],
		min_score: 'fair',
		sort: 'price_earnings'
	});
	// The rank is the default order, and unknown words are dropped.
	expect(toQuery({ ...blankFilters(), sort: 'rank' }).toString()).toBe('');
	expect(apiQuery(new URLSearchParams('require=tenant_id&sort=name&min_score=best'))).toEqual({});
});

it('knows its presets', () => {
	for (const p of Object.keys(presets) as (keyof typeof presets)[]) {
		const query = new URLSearchParams(presets[p]);
		expect(presetOf(query)).toBe(p);
		// A preset survives the round trip through the form.
		expect(presetOf(toQuery(fromQuery(query)))).toBe(p);
	}
	expect(presetOf(new URLSearchParams('sort=score'))).toBeUndefined();
});

it('sums up what differs from the settings', () => {
	const query = new URLSearchParams(
		'sector=Bancos&require=return_on_equity&min_return_on_equity=0.15&max_price_earnings=10&ignore=dividend_yield&min_score=good&sort=liquidity'
	);
	expect(choices(query, settings)).toEqual([
		{ kind: 'sector', sector: 'Bancos' },
		{ kind: 'ignored', criterion: 'dividend_yield' },
		{
			kind: 'limit',
			criterion: 'price_earnings',
			mode: 'scored',
			limits: [
				['minPriceEarnings', 3],
				['maxPriceEarnings', 10]
			]
		},
		{ kind: 'limit', criterion: 'return_on_equity', mode: 'required', limits: [['minReturnOnEquity', 0.15]] },
		{ kind: 'min_score', score: 'good' },
		{ kind: 'sort', sort: 'liquidity' }
	]);
	expect(choices(new URLSearchParams('min_liquidity=2500000'), settings)).toEqual([]);
});

it('removes one choice and keeps the others', () => {
	const query = new URLSearchParams(
		'sector=Bancos&min_liquidity=5000000&min_dividend_yield=0.08&require=dividend_yield,return_on_equity&ignore=net_margin&min_score=good&sort=dividend_yield&cursor=20'
	);
	const all = choices(query, settings);
	const rest = (kind: string) =>
		without(
			query,
			all.find((c) => c.kind === kind)!,
			settings
		).toString();
	expect(rest('sector')).not.toContain('sector=');
	expect(rest('sector')).toContain('min_score=good');
	expect(rest('liquidity')).not.toContain('min_liquidity');
	expect(rest('ignored')).not.toContain('net_margin');
	expect(rest('min_score')).not.toContain('min_score');
	expect(rest('sort')).not.toContain('sort=');
	const dy = all.find((c) => c.kind === 'limit' && c.criterion === 'dividend_yield')!;
	const withoutDY = without(query, dy, settings).toString();
	expect(withoutDY).not.toContain('min_dividend_yield');
	expect(decodeURIComponent(withoutDY)).toContain('require=return_on_equity');
	// A new screen starts on its first page.
	for (const c of all) expect(without(query, c, settings).has('cursor')).toBe(false);
});

it('orders by a column from its first page', () => {
	const query = new URLSearchParams('sector=Bancos&cursor=20');
	expect(sortedBy(query, 'net_margin').toString()).toBe('sector=Bancos&sort=net_margin');
	expect(sortedBy(new URLSearchParams('sort=score'), 'rank').toString()).toBe('');
});
