import type { Schemas } from '#lib/api/client.ts';
import type { operations } from '../api/schema';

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

export type Mode = 'required' | 'scored' | 'ignored';
export type Sort = NonNullable<Query['sort']>;
export type MinScore = '' | NonNullable<Query['min_score']>;
type Thresholds = Schemas['ScreenerThresholds'];

/** The orders the screener offers, the MGD rank first. */
export const sorts: readonly Sort[] = [
	'rank',
	'score',
	'dividend_yield',
	'price_earnings',
	'return_on_equity',
	'net_margin',
	'net_debt_to_ebitda',
	'profit_growth',
	'price_to_book',
	'market_cap',
	'change',
	'liquidity'
];

/** The filters of the form, in the units a person types. An empty limit means the setting. */
export type Filters = {
	sector: string;
	minLiquidity: string; // millions of reais
	minDividendYield: string; // percent
	minPriceEarnings: string;
	maxPriceEarnings: string;
	minReturnOnEquity: string; // percent
	minNetMargin: string; // percent
	maxNetDebt: string;
	minProfitGrowth: string; // percent
	modes: Record<Criterion, Mode>;
	minScore: MinScore;
	sort: '' | Sort;
};

export type Limit = keyof Omit<Filters, 'sector' | 'modes' | 'minScore' | 'sort'>;

/** Each limit of the form: the parameter of the API, the unit typed and the setting it replaces. */
export const limits: readonly (readonly [Limit, keyof Thresholds & keyof Query, number])[] = [
	['minLiquidity', 'min_liquidity', 1_000_000],
	['minDividendYield', 'min_dividend_yield', 0.01],
	['minPriceEarnings', 'min_price_earnings', 1],
	['maxPriceEarnings', 'max_price_earnings', 1],
	['minReturnOnEquity', 'min_return_on_equity', 0.01],
	['minNetMargin', 'min_net_margin', 0.01],
	['maxNetDebt', 'max_net_debt_to_ebitda', 1],
	['minProfitGrowth', 'min_profit_growth', 0.01]
];

/** The limits of each criterion, in the order of the form. */
export const limitsOf: Record<Criterion, readonly Limit[]> = {
	dividend_yield: ['minDividendYield'],
	price_earnings: ['minPriceEarnings', 'maxPriceEarnings'],
	return_on_equity: ['minReturnOnEquity'],
	net_margin: ['minNetMargin'],
	net_debt_to_ebitda: ['maxNetDebt'],
	profit_growth: ['minProfitGrowth']
};

const unitOf = (limit: Limit) => limits.find(([l]) => l === limit)![2];

/** A number of the API in the unit of the form, with the decimal mark of the language. */
export function shown(n: number, unit: number, decimal = '.'): string {
	return String(Number((n / unit).toPrecision(12))).replace('.', decimal);
}

/** What a person typed, with either decimal mark, as a number of the API; undefined when it is no number. */
function parsed(text: string, unit: number): number | undefined {
	const clean = text.trim().replace(',', '.');
	const n = Number(clean);
	if (clean === '' || !Number.isFinite(n)) return undefined;
	// Rounding keeps 0.07 from becoming 0.07000000000000001.
	return Number((n * unit).toPrecision(12));
}

function emptyModes(): Record<Criterion, Mode> {
	return Object.fromEntries(criteria.map((c) => [c, 'scored'])) as Record<Criterion, Mode>;
}

/** Filters that change nothing: every limit and mode of the settings. */
export function blankFilters(): Filters {
	return {
		sector: '',
		minLiquidity: '',
		minDividendYield: '',
		minPriceEarnings: '',
		maxPriceEarnings: '',
		minReturnOnEquity: '',
		minNetMargin: '',
		maxNetDebt: '',
		minProfitGrowth: '',
		modes: emptyModes(),
		minScore: '',
		sort: ''
	};
}

/**
 * Turns what a person typed into the query of the address, leaving out the
 * blanks and, given the settings, the limits equal to them.
 */
export function toQuery(f: Filters, settings?: Thresholds): URLSearchParams {
	const query = new URLSearchParams();
	if (f.sector) query.set('sector', f.sector);
	for (const [field, name, unit] of limits) {
		const n = parsed(f[field], unit);
		if (n === undefined || (settings && n === settings[name])) continue;
		query.set(name, String(n));
	}
	const required = criteria.filter((c) => f.modes[c] === 'required');
	const ignored = criteria.filter((c) => f.modes[c] === 'ignored');
	if (required.length) query.set('require', required.join(','));
	if (ignored.length) query.set('ignore', ignored.join(','));
	if (f.minScore) query.set('min_score', f.minScore);
	if (f.sort && f.sort !== 'rank') query.set('sort', f.sort);
	return query;
}

const isCriterion = (c: string): c is Criterion => (criteria as readonly string[]).includes(c);
const listOf = (text: string | null) => (text ?? '').split(',').filter(isCriterion);

/** The reverse of toQuery, to fill the form from the address of the page. */
export function fromQuery(query: Pick<URLSearchParams, 'get'>, decimal = '.'): Filters {
	const f = blankFilters();
	f.sector = query.get('sector') ?? '';
	for (const [field, name, unit] of limits) {
		const n = Number(query.get(name) ?? '');
		if (query.get(name) && Number.isFinite(n)) f[field] = shown(n, unit, decimal);
	}
	for (const c of listOf(query.get('require'))) f.modes[c] = 'required';
	for (const c of listOf(query.get('ignore'))) f.modes[c] = 'ignored';
	const score = query.get('min_score');
	if (score === 'fair' || score === 'good') f.minScore = score;
	const sort = query.get('sort');
	if (sort && (sorts as readonly string[]).includes(sort)) f.sort = sort as Sort;
	return f;
}

type Query = NonNullable<operations['screenShares']['parameters']['query']>;

/** The parameters of the API from the address of the page. */
export function apiQuery(query: Pick<URLSearchParams, 'get'>): Query {
	const out: Query = {};
	const f = fromQuery(query);
	if (f.sector) out.sector = f.sector;
	const cursor = query.get('cursor');
	if (cursor) out.cursor = cursor;
	for (const [field, name, unit] of limits) {
		const n = parsed(f[field], unit);
		if (n !== undefined) out[name] = n;
	}
	const required = criteria.filter((c) => f.modes[c] === 'required');
	const ignored = criteria.filter((c) => f.modes[c] === 'ignored');
	if (required.length) out.require = required;
	if (ignored.length) out.ignore = ignored;
	if (f.minScore) out.min_score = f.minScore;
	if (f.sort) out.sort = f.sort;
	return out;
}

/** Ready screens: each fills the form, and the person can change it after. */
export const presets = {
	dividends:
		'require=dividend_yield,net_debt_to_ebitda&min_dividend_yield=0.06&max_net_debt_to_ebitda=2.5&sort=dividend_yield',
	value:
		'require=price_earnings&min_price_earnings=3&max_price_earnings=10&min_score=fair&sort=price_earnings',
	quality:
		'require=return_on_equity,net_margin,profit_growth&min_return_on_equity=0.15&min_net_margin=0.1&min_profit_growth=0.05&max_net_debt_to_ebitda=2&sort=return_on_equity'
} as const;
export type Preset = keyof typeof presets;

/** The preset whose screen the address is, if any. */
export function presetOf(query: Iterable<[string, string]>): Preset | undefined {
	const same = (a: Iterable<[string, string]>, b: Iterable<[string, string]>) => {
		const strip = (q: Iterable<[string, string]>) =>
			[...q]
				.filter(([k]) => k !== 'cursor')
				.sort()
				.join('&');
		return strip(a) === strip(b);
	};
	return (Object.keys(presets) as Preset[]).find((p) => same(query, new URLSearchParams(presets[p])));
}

/** One active choice of the form, for the summary above the results. */
export type Choice =
	| { kind: 'sector'; sector: string }
	| { kind: 'liquidity'; value: number }
	| { kind: 'limit'; criterion: Criterion; mode: Mode; limits: [Limit, number][] }
	| { kind: 'ignored'; criterion: Criterion }
	| { kind: 'min_score'; score: Exclude<MinScore, ''> }
	| { kind: 'sort'; sort: Sort };

/**
 * The choices of the address that differ from the settings: the sector, the
 * traded value, the criteria required or with other limits, the ignored ones,
 * the lowest score and the order.
 */
export function choices(query: Pick<URLSearchParams, 'get'>, settings: Thresholds): Choice[] {
	const f = fromQuery(query);
	const out: Choice[] = [];
	if (f.sector) out.push({ kind: 'sector', sector: f.sector });
	const liquidity = parsed(f.minLiquidity, 1_000_000);
	if (liquidity !== undefined && liquidity !== settings.min_liquidity)
		out.push({ kind: 'liquidity', value: liquidity });
	for (const c of criteria) {
		if (f.modes[c] === 'ignored') {
			out.push({ kind: 'ignored', criterion: c });
			continue;
		}
		const values = limitsOf[c].map((l): [Limit, number] => {
			const name = limits.find(([field]) => field === l)![1];
			return [l, parsed(f[l], unitOf(l)) ?? settings[name]];
		});
		const changed = limitsOf[c].some((l) => {
			const name = limits.find(([field]) => field === l)![1];
			const n = parsed(f[l], unitOf(l));
			return n !== undefined && n !== settings[name];
		});
		if (f.modes[c] === 'required' || changed)
			out.push({ kind: 'limit', criterion: c, mode: f.modes[c], limits: values });
	}
	if (f.minScore) out.push({ kind: 'min_score', score: f.minScore });
	if (f.sort && f.sort !== 'rank') out.push({ kind: 'sort', sort: f.sort });
	return out;
}

/** without returns the address of the screen without one of its choices, on its first page. */
export function without(
	query: Pick<URLSearchParams, 'get'>,
	choice: Choice,
	settings: Thresholds
): URLSearchParams {
	const f = fromQuery(query);
	switch (choice.kind) {
		case 'sector':
			f.sector = '';
			break;
		case 'liquidity':
			f.minLiquidity = '';
			break;
		case 'ignored':
			f.modes[choice.criterion] = 'scored';
			break;
		case 'limit':
			f.modes[choice.criterion] = 'scored';
			for (const l of limitsOf[choice.criterion]) f[l] = '';
			break;
		case 'min_score':
			f.minScore = '';
			break;
		case 'sort':
			f.sort = 'rank';
			break;
	}
	return toQuery(f, settings);
}

/** sortedBy returns the address of the screen in another order, on its first page. */
export function sortedBy(query: Iterable<[string, string]>, sort: Sort): URLSearchParams {
	const out = new URLSearchParams([...query]);
	out.delete('cursor');
	out.delete('sort');
	if (sort !== 'rank') out.set('sort', sort);
	return out;
}
