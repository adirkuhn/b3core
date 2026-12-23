import type { Schemas } from '#lib/api/client.ts';

export type Criterion = Schemas['Criterion'];
export type Tier = 'top' | 'decent' | 'avoid';

/** The criteria in the order the screener shows them. */
export const criteria: readonly Criterion[] = [
	'dividend_yield',
	'price_earnings',
	'return_on_equity',
	'net_margin',
	'net_debt_to_ebitda',
	'profit_growth'
];

/** Criteria told as a share, such as 6%; the others are multiples. */
export const fractions: ReadonlySet<Criterion> = new Set([
	'dividend_yield',
	'return_on_equity',
	'net_margin',
	'profit_growth'
]);

/**
 * The tier counts the criteria that apply and did not pass: none is the top,
 * one or two is decent. With all six applying this is 6, 4 to 5 and 3 or less.
 */
export function tier(e: Pick<Schemas['Evaluation'], 'score' | 'applicable'>): Tier {
	if (e.applicable === 0) return 'avoid';
	const missed = e.applicable - e.score;
	if (missed === 0) return 'top';
	return missed <= 2 ? 'decent' : 'avoid';
}

/** The filters of the form, in the units a person types. Empty means the setting. */
export type Filters = {
	sector: string;
	minLiquidity: string; // millions of reais
	minDividendYield: string; // percent
	minPriceEarnings: string;
	maxPriceEarnings: string;
	minReturnOnEquity: string; // percent
	minNetMargin: string; // percent
	maxNetDebt: string;
};

const fields = [
	['minLiquidity', 'min_liquidity', 1_000_000],
	['minDividendYield', 'min_dividend_yield', 0.01],
	['minPriceEarnings', 'min_price_earnings', 1],
	['maxPriceEarnings', 'max_price_earnings', 1],
	['minReturnOnEquity', 'min_return_on_equity', 0.01],
	['minNetMargin', 'min_net_margin', 0.01],
	['maxNetDebt', 'max_net_debt_to_ebitda', 1]
] as const;

/** Turns what a person typed into the query of the API, leaving out the blanks. */
export function toQuery(f: Filters): URLSearchParams {
	const query = new URLSearchParams();
	if (f.sector) query.set('sector', f.sector);
	for (const [field, name, unit] of fields) {
		const text = f[field].trim().replace(',', '.');
		const n = Number(text);
		if (text === '' || !Number.isFinite(n)) continue;
		// Rounding keeps 0.07 from becoming 0.07000000000000001.
		query.set(name, String(Number((n * unit).toPrecision(12))));
	}
	return query;
}

/** The reverse of toQuery, to fill the form from the address of the page. */
export function fromQuery(query: Pick<URLSearchParams, 'get'>): Filters {
	const f: Filters = {
		sector: query.get('sector') ?? '',
		minLiquidity: '',
		minDividendYield: '',
		minPriceEarnings: '',
		maxPriceEarnings: '',
		minReturnOnEquity: '',
		minNetMargin: '',
		maxNetDebt: ''
	};
	for (const [field, name, unit] of fields) {
		const n = Number(query.get(name) ?? '');
		if (query.get(name) && Number.isFinite(n)) f[field] = String(Number((n / unit).toPrecision(12)));
	}
	return f;
}

type Query = {
	sector?: string;
	min_liquidity?: number;
	min_dividend_yield?: number;
	min_price_earnings?: number;
	max_price_earnings?: number;
	min_return_on_equity?: number;
	min_net_margin?: number;
	max_net_debt_to_ebitda?: number;
	cursor?: string;
};

/** The parameters of the API from the address of the page. */
export function apiQuery(query: Pick<URLSearchParams, 'get'>): Query {
	const out: Query = {};
	const sector = query.get('sector');
	if (sector) out.sector = sector;
	const cursor = query.get('cursor');
	if (cursor) out.cursor = cursor;
	for (const [, name] of fields) {
		const n = Number(query.get(name) ?? '');
		if (query.get(name) && Number.isFinite(n)) out[name] = n;
	}
	return out;
}
