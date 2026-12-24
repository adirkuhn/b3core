import type { Schemas } from '#lib/api/client.ts';

type Period = Schemas['StatementPeriod'];

/** What a company reported for a year or a quarter. */
export type Row = {
	year: number;
	/** 1 to 4 for a quarter, absent for a year. */
	quarter?: number;
	revenue: number;
	income: number;
	margin?: number;
	/** Interest on equity and dividends, known only with a statement of value added. */
	dividends?: number;
	payout?: number;
};

const paid = (p: Period) =>
	p.dividends === undefined || p.interest_on_equity === undefined
		? undefined
		: p.dividends + p.interest_on_equity;

function row(year: number, revenue: number, income: number, dividends?: number, quarter?: number): Row {
	return {
		year,
		...(quarter ? { quarter } : {}),
		revenue,
		income,
		...(revenue > 0 ? { margin: income / revenue } : {}),
		...(dividends === undefined ? {} : { dividends }),
		...(dividends !== undefined && income > 0 ? { payout: dividends / income } : {})
	};
}

const yearOf = (date: string) => Number(date.slice(0, 4));
const startsTheYear = (p: Period) => p.start.endsWith('-01-01');

/** The full calendar years, oldest first. */
export function years(periods: readonly Period[]): Row[] {
	return periods
		.filter((p) => startsTheYear(p) && p.end === `${yearOf(p.start)}-12-31`)
		.map((p) => row(yearOf(p.end), p.revenue, p.controller_income, paid(p)))
		.sort((a, b) => a.year - b.year);
}

const quarterEnds = ['03-31', '06-30', '09-30', '12-31'];

/**
 * The single quarters, oldest first. Companies file the year to date, so a
 * quarter is its months less the months before it.
 */
export function quarters(periods: readonly Period[]): Row[] {
	const toDate = new Map<string, Period>();
	for (const p of periods) if (startsTheYear(p)) toDate.set(p.end, p);
	const out: Row[] = [];
	for (const year of [...new Set(periods.map((p) => yearOf(p.end)))].sort()) {
		let before: Period | undefined;
		for (const [i, end] of quarterEnds.entries()) {
			const now = toDate.get(`${year}-${end}`);
			if (now && (i === 0 || before)) {
				const less = (f: (p: Period) => number) => f(now) - (before ? f(before) : 0);
				const dividends = paid(now);
				const earlier = before ? paid(before) : 0;
				out.push(
					row(
						year,
						less((p) => p.revenue),
						less((p) => p.controller_income),
						dividends === undefined || earlier === undefined ? undefined : dividends - earlier,
						i + 1
					)
				);
			}
			before = now;
		}
	}
	return out;
}
