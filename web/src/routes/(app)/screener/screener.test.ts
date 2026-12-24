import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import Detail from './[ticker]/+page.svelte';
import Page from './+page.svelte';

const navigation = vi.hoisted(() => ({ goto: vi.fn(), afterNavigate: vi.fn() }));
vi.mock('$app/navigation', () => navigation);
const state = vi.hoisted(() => ({ page: { url: new URL('http://localhost/screener') } }));
vi.mock('$app/state', () => state);
beforeEach(() => {
	navigation.goto.mockReset();
	state.page.url = new URL('http://localhost/screener');
});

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

const row: Schemas['ScreenerRow'] = {
	position: 1,
	rank: 3,
	ticker: 'BANK4',
	class: 'PN',
	company: { cnpj: '11.111.111/0001-11', name: 'Bank S.A.', sector: 'Bancos' },
	close: 30,
	close_day: '2026-12-22',
	liquidity: 9e6,
	evaluation: bank
};

function show(items: Schemas['ScreenerRow'][], sectors = ['Bancos'], unknown = 0) {
	render(Page, {
		props: {
			data: {
				page: {
					items,
					total: items.length,
					sectors,
					thresholds,
					defaults: thresholds,
					unknown_left_out: unknown
				}
			}
		} as never
	});
}

it('shows the score, the criteria in words and the delayed close', () => {
	show([
		row,
		{ ...row, ticker: 'WEAK3', position: 2, rank: 9, evaluation: { ...bank, score: 1, applicable: 6 } }
	]);
	expect(screen.getByRole('link', { name: 'BANK4' }).getAttribute('href')).toBe('/screener/BANK4');
	expect(screen.getByText('Top')).toBeTruthy();
	expect(screen.getByText('Avoid')).toBeTruthy();
	// A bank has no margin: n/a, and the reason in words for screen readers.
	expect(screen.getAllByText('does not apply').length).toBe(4);
	expect(screen.getAllByText(/8\.1%/).length).toBe(2);
	expect(screen.getAllByText('delayed, Dec 22, 2026').length).toBe(2);
	expect(screen.getByText('2 shares')).toBeTruthy();
});

it('sends the filters in the units of the API, without the defaults', async () => {
	show([row]);
	// The settings are written in the form and marked as the default.
	const liquidity = screen.getByLabelText('Traded per session, at least') as HTMLInputElement;
	expect(liquidity.value).toBe('2.5');
	expect(screen.getAllByText('default').length).toBe(6); // the bar shows the traded value without the tag
	await fireEvent.input(screen.getByLabelText('Dividend yield above'), { target: { value: '8' } });
	await fireEvent.change(screen.getByLabelText('Sector'), { target: { value: 'Bancos' } });
	await fireEvent.click(screen.getAllByLabelText('Required')[2] as HTMLElement); // the return on equity
	await fireEvent.click(screen.getAllByLabelText('Ignore')[5] as HTMLElement); // the profit growth
	await fireEvent.change(screen.getByLabelText('Lowest score'), { target: { value: 'good' } });
	await fireEvent.change(screen.getByLabelText('Order by'), { target: { value: 'price_earnings' } });
	await fireEvent.submit(screen.getByRole('form', { name: 'Filters' }));
	expect(navigation.goto).toHaveBeenCalledWith(
		'?sector=Bancos&min_dividend_yield=0.08&require=return_on_equity&ignore=profit_growth&min_score=good&sort=price_earnings',
		{ reset: false }
	);
	expect(screen.getAllByText('default').length).toBe(5); // the dividend yield is no longer the default
});

it('sums up the choices of the address and marks the preset and the ignored criteria', () => {
	state.page.url = new URL(
		'http://localhost/screener?require=dividend_yield,net_debt_to_ebitda&min_dividend_yield=0.06&max_net_debt_to_ebitda=2.5&sort=dividend_yield&ignore=profit_growth'
	);
	show([row], ['Bancos'], 3);
	expect(screen.getByText('Dividend yield > 6.0%, required')).toBeTruthy();
	expect(screen.getByText('Net debt / EBITDA < 2.5×, required')).toBeTruthy();
	expect(screen.getByText('Profit growth ignored')).toBeTruthy();
	expect(screen.getByText('By Dividend yield')).toBeTruthy();
	expect(screen.getByText(/3 more left out/)).toBeTruthy();
	expect(screen.getAllByText('ignored').length).toBe(1);
	// The address is the dividends preset only with nothing else.
	expect(screen.getByRole('link', { name: 'Dividends' }).getAttribute('aria-current')).toBeNull();
	expect(screen.getByRole('link', { name: 'Quality' }).getAttribute('href')).toContain(
		'require=return_on_equity'
	);
});

it('tells why the list is empty', () => {
	show([], []);
	expect(screen.getByText(/No statements yet/)).toBeTruthy();
	state.page.url = new URL('http://localhost/screener?sector=X');
	show([], []);
	expect(screen.getByText(/No share passes/)).toBeTruthy();
});

it('shows the numbers behind the evaluation of a company', () => {
	const fundamentals: Schemas['Fundamentals'] = {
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
		evaluation: bank,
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
	render(Detail, { props: { data: { ticker: 'BANK4', fundamentals } } as never });
	expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Fundamentals of BANK4');
	expect(screen.getByText('above 6.0%')).toBeTruthy();
	expect(screen.getByText('Last twelve months')).toBeTruthy();
	expect(screen.getByText('R$40M')).toBeTruthy(); // JCP and dividends of the twelve months
	expect(screen.getByText(/CNPJ 11\.111\.111\/0001-11/)).toBeTruthy();
	// A quarter has no statement of value added: its figures are unknown.
	const quarter = screen.getByRole('rowheader', { name: /Oct 1, 2025/ }).closest('tr')!;
	expect([...quarter.querySelectorAll('td')].map((td) => td.textContent?.trim())).toEqual([
		'R$200M',
		'R$10M',
		'R$10M',
		'R$10M',
		'–',
		'–',
		'–'
	]);
	// A bank files no cash or debt in this sense.
	expect(screen.queryByText('Short-term debt')).toBeNull();
	expect(screen.getByText('Equity')).toBeTruthy();
	expect(screen.getByText(/Individual statements/)).toBeTruthy();
	expect(screen.getByText(/could not be checked/)).toBeTruthy();
	expect(screen.getByText(/split or grouping since/)).toBeTruthy();
});

it('removes a choice from its chip and orders by a column header', () => {
	state.page.url = new URL('http://localhost/screener?sector=Bancos&sort=net_margin&cursor=20');
	show([row]);
	const remove = screen.getByRole('link', { name: 'Remove Sector: Bancos' });
	expect(remove.getAttribute('href')).toBe('?sort=net_margin');
	const margin = screen.getByRole('columnheader', { name: /Net margin/ });
	expect(margin.getAttribute('aria-sort')).toBe('descending');
	const pe = screen.getByRole('link', { name: 'P/E' });
	expect(pe.getAttribute('href')).toBe('?sector=Bancos&sort=price_earnings');
	expect(screen.getByRole('button', { name: 'Criteria (1)' })).toBeTruthy();
});
