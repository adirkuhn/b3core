import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import Fundamentals from './Fundamentals.svelte';

const thresholds: Schemas['ScreenerThresholds'] = {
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

const bank: Schemas['Evaluation'] = {
	score: 4,
	applicable: 4,
	market_cap: 1e9,
	flags: [],
	as_of: '2026-09-30',
	criteria: {
		dividend_yield: { status: 'pass', value: 0.081 },
		price_earnings: { status: 'pass', value: 6.5 },
		return_on_equity: { status: 'pass', value: 0.2 },
		net_margin: { status: 'not_applicable' },
		net_debt_to_ebitda: { status: 'not_applicable' },
		profit_growth: { status: 'pass', value: 0.12 }
	}
};

function sample(evaluation: Schemas['Evaluation'] = bank): Schemas['Fundamentals'] {
	return {
		company: {
			cnpj: '11.111.111/0001-11',
			cvm_code: '009999',
			name: 'Bank S.A.',
			sector: 'Bancos',
			activity: '',
			financial: true,
			basis: 'individual'
		},
		tickers: [
			{ ticker: 'BANK4', class: 'PN', close: 30, close_day: '2026-12-22', liquidity: 9e6 },
			{ ticker: 'BANK3', class: 'ON' }
		],
		evaluation,
		trailing: {
			start: '2025-10-01',
			end: '2026-09-30',
			revenue: 1e9,
			ebit: 2e8,
			net_income: 1e8,
			controller_income: 1e8,
			d_and_a: -1e7,
			interest_on_equity: 3e7,
			dividends: 1e7
		},
		periods: [
			{
				start: '2025-01-01',
				end: '2025-12-31',
				revenue: 9e8,
				ebit: 1e8,
				net_income: 9e7,
				controller_income: 9e7,
				d_and_a: -1e7,
				interest_on_equity: 2e7,
				dividends: 1e7,
				eps: 1.2
			},
			{
				start: '2025-10-01',
				end: '2025-12-31',
				revenue: 2e8,
				ebit: 1e7,
				net_income: 1e7,
				controller_income: 1e7
			}
		],
		balance: {
			end: '2025-12-31',
			cash: 5e7,
			investments: 0,
			short_debt: 0,
			long_debt: 0,
			equity: 5e8,
			minority: 0
		},
		shares: {
			end: '2025-12-31',
			ordinary: 50,
			preferred: 50,
			verified: false,
			split: true,
			jump: false
		},
		thresholds
	};
}

it('shows the numbers behind the evaluation of a company', () => {
	render(Fundamentals, { props: { fundamentals: sample() } });
	expect(screen.getByRole('heading', { name: 'Fundamentals' })).toBeTruthy();
	expect(screen.getByText(/CNPJ 11\.111\.111\/0001-11/)).toBeTruthy();
	// A quarter has no statement of value added: its figures are unknown.
	const quarter = screen.getByRole('rowheader', { name: /Oct 1, 2025/ }).closest('tr')!;
	expect([...quarter.querySelectorAll('td')].map((td) => td.textContent?.trim())).toEqual([
		'R$200M',
		'R$10M',
		'R$10M',
		'R$10M',
		'—',
		'—',
		'—'
	]);
	// A bank files no cash or debt in this sense.
	expect(screen.queryByText('Short-term debt')).toBeNull();
	expect(screen.getByText('Equity')).toBeTruthy();
	expect(screen.getByText(/Individual statements/)).toBeTruthy();
	expect(screen.getByText(/could not be checked/)).toBeTruthy();
	expect(screen.getByText(/split or grouping since/)).toBeTruthy();
});

it('warns of a yield that may not repeat, beside the yield of an average year', () => {
	render(Fundamentals, {
		props: {
			fundamentals: sample({ ...bank, trailing_yield: 0.3, payout: 1.4, flags: ['dividend_may_not_repeat'] })
		}
	});
	expect(screen.getByText(/this yield may not repeat/)).toBeTruthy();
	const card = (name: string) => screen.getByText(name).closest('.card')!.textContent;
	expect(card('Dividend yield, 12 months')).toContain('30.0%');
	expect(card('Payout, 12 months')).toContain('140.0%');
	expect(card('P/B')).toContain('—');
});

it('charts each year and each quarter', async () => {
	render(Fundamentals, { props: { fundamentals: sample() } });
	const table = () => screen.getByRole('region', { name: 'History' });
	expect(table().textContent).toContain('2025');
	expect(table().textContent).toContain('R$90M');
	await fireEvent.click(screen.getByRole('button', { name: 'Quarterly' }));
	// Only the fourth quarter alone was filed: without the nine months before it, there is no quarter.
	expect(screen.getByText('No full period was filed yet.')).toBeTruthy();
});

it('tells when the next results are expected, as an estimate', () => {
	render(Fundamentals, { props: { fundamentals: { ...sample(), next_release: '2027-02-25' } } });
	expect(screen.getByText(/Next results expected about .*2027: an estimate/)).toBeTruthy();
});
