import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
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
	expect(screen.getByRole('link', { name: 'BANK4' }).getAttribute('href')).toBe('/assets/BANK4');
	expect(screen.getByText('Top')).toBeTruthy();
	expect(screen.getByText('Avoid')).toBeTruthy();
	// A bank has no margin: n/a, and the reason in words for screen readers.
	expect(screen.getAllByText('does not apply').length).toBe(4);
	expect(screen.getAllByText(/8\.1%/).length).toBe(2);
	// Every close is of one day, told once.
	expect(screen.getByText(/delayed closes of Dec 22, 2026/)).toBeTruthy();
	expect(screen.queryByText('delayed, Dec 22, 2026')).toBeNull();
	expect(screen.getByText(/2 shares/)).toBeTruthy();
});

it('sends the filters in the units of the API, without the defaults', async () => {
	show([row]);
	// The settings are written in the form and marked as the default.
	const liquidity = screen.getByLabelText('Traded per session, at least') as HTMLInputElement;
	expect(liquidity.value).toBe('2.5');
	expect(screen.getAllByText('default').length).toBe(6); // the bar shows the traded value without the tag
	await fireEvent.input(screen.getByLabelText('DY 5 years above'), { target: { value: '8' } });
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
	expect(screen.getByText('DY 5 years > 6.0%, required')).toBeTruthy();
	expect(screen.getByText('Net debt / EBITDA < 2.5×, required')).toBeTruthy();
	expect(screen.getByText('Profit growth ignored')).toBeTruthy();
	expect(screen.getByText('By DY 5 years')).toBeTruthy();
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

it('shows the day, the trend and a warning on a yield that may not repeat, and lets the columns be chosen', async () => {
	localStorage.removeItem('b3core.screener.columns');
	show([
		{
			...row,
			closes: [28, 29, 30],
			change: 30 / 29 - 1,
			evaluation: { ...bank, price_to_book: 1.25, flags: ['dividend_may_not_repeat'] }
		}
	]);
	expect(screen.getByText('+3.4%')).toBeTruthy();
	expect(document.querySelector('.trend polyline.rise')).toBeTruthy();
	expect(screen.getByLabelText(/this yield may not repeat/)).toBeTruthy();
	expect(screen.getByText('1.3×')).toBeTruthy();
	// The rank waits in the menu; choosing it shows it and keeps the choice.
	expect(screen.queryByRole('columnheader', { name: /MGD rank/ })).toBeNull();
	await fireEvent.click(screen.getByRole('checkbox', { name: 'MGD rank' }));
	expect(screen.getByRole('columnheader', { name: /MGD rank/ })).toBeTruthy();
	expect(localStorage.getItem('b3core.screener.columns')).toContain('rank');
});
