import type { Sort } from './screener.ts';

/** The columns of the results besides the share, in the order of the table. */
export const columns = [
	'change',
	'trend',
	'score',
	'dividend_yield',
	'trailing_yield',
	'price_earnings',
	'price_to_book',
	'return_on_equity',
	'net_margin',
	'net_debt_to_ebitda',
	'profit_growth',
	'payout',
	'liquidity',
	'market_cap',
	'rank'
] as const;
export type Column = (typeof columns)[number];

const hidden: ReadonlySet<Column> = new Set(['trailing_yield', 'payout', 'rank']);
export const usualColumns: Column[] = columns.filter((c) => !hidden.has(c));

// Only the choice of columns is kept, never anything about the session.
export const columnsKey = 'b3core.screener.columns';

/** The stored columns in the order of the table; the usual ones without a valid choice. */
export function chooseColumns(stored: string | null): Column[] {
	let list: unknown;
	try {
		list = JSON.parse(stored ?? 'null');
	} catch {
		return usualColumns;
	}
	if (!Array.isArray(list)) return usualColumns;
	const chosen = columns.filter((c) => list.includes(c));
	return chosen.length ? chosen : usualColumns;
}

/** The columns with one added or taken away. */
export function toggled(list: readonly Column[], column: Column): Column[] {
	const has = list.includes(column);
	return columns.filter((c) => (c === column ? !has : list.includes(c)));
}

const sortable: Partial<Record<Column, Sort>> = {
	change: 'change',
	score: 'score',
	dividend_yield: 'dividend_yield',
	price_earnings: 'price_earnings',
	price_to_book: 'price_to_book',
	return_on_equity: 'return_on_equity',
	net_margin: 'net_margin',
	net_debt_to_ebitda: 'net_debt_to_ebitda',
	profit_growth: 'profit_growth',
	liquidity: 'liquidity',
	market_cap: 'market_cap',
	rank: 'rank'
};

/** The order of the API that a column header asks for, if any. */
export const sortOf = (c: Column): Sort | undefined => sortable[c];
