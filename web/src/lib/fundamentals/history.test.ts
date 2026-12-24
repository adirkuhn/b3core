import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { quarters, years } from './history.ts';

const period = (
	start: string,
	end: string,
	income: number,
	dividends?: number
): Schemas['StatementPeriod'] => ({
	start,
	end,
	revenue: income * 10,
	ebit: income * 2,
	net_income: income,
	controller_income: income,
	...(dividends === undefined ? {} : { interest_on_equity: dividends / 2, dividends: dividends / 2 })
});

describe('history', () => {
	it('lists the full years, oldest first, with margin and payout', () => {
		const got = years([
			period('2025-01-01', '2025-12-31', 200, 100),
			period('2026-01-01', '2026-09-30', 150),
			period('2024-01-01', '2024-12-31', -50, 10)
		]);
		expect(got.map((y) => y.year)).toEqual([2024, 2025]);
		expect(got[1]).toMatchObject({ revenue: 2000, income: 200, margin: 0.1, dividends: 100, payout: 0.5 });
		// No payout over a loss.
		expect(got[0]?.payout).toBeUndefined();
	});

	it('takes each quarter out of the year to date', () => {
		const got = quarters([
			period('2025-01-01', '2025-03-31', 10, 4),
			period('2025-01-01', '2025-06-30', 30, 6),
			period('2025-01-01', '2025-09-30', 45),
			period('2025-01-01', '2025-12-31', 80, 20),
			// A half year without its first quarter is left out.
			period('2024-01-01', '2024-06-30', 9)
		]);
		expect(got.map((q) => [q.year, q.quarter, q.income])).toEqual([
			[2025, 1, 10],
			[2025, 2, 20],
			[2025, 3, 15],
			[2025, 4, 35]
		]);
		// The dividends of a quarter are known when both ends of it are.
		expect(got.map((q) => q.dividends)).toEqual([4, 2, undefined, undefined]);
	});
});
