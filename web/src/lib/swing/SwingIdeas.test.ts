import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import SwingIdeas from './SwingIdeas.svelte';

const idea: Schemas['SwingIdea'] = {
	setup: 'trend',
	direction: 'bullish',
	date: '2026-12-30',
	valid_until: '2027-01-06',
	entry: 41.6,
	stop: 40.2,
	target: 44.4,
	projected: true,
	gain: 0.0673,
	loss: 0.0337,
	reward_risk: 2,
	odds: { rate: 0.46, average: 0.31, cases: 212, own_cases: 5, own_wins: 3, to_target: 8 },
	signs: [
		{ name: 'rsi', agrees: true, value: 58.2, limit: 50 },
		{ name: 'volume', agrees: false, value: 0.8, limit: 1.5 },
		{ name: 'sma200', agrees: true, value: 41, limit: 37.5 }
	]
};
const list: Schemas['SwingIdeaList'] = {
	session: '2026-12-30',
	watched: [
		{ ticker: 'PETR4', name: 'PETROBRAS PN', close: 41.2, liquidity: 1e9, idea },
		{
			ticker: 'VALE3',
			close: 61,
			missing: { cause: 'no_setup', reason: 'below_average', direction: 'bullish', trigger: 62.1 }
		},
		{
			ticker: 'BBAS3',
			close: 21,
			missing: { cause: 'losing', setup: 'reversal', direction: 'bearish', average: -0.12 }
		},
		{ ticker: 'GONE3', missing: { cause: 'not_read' } }
	],
	most_traded: [
		{
			ticker: 'ITUB4',
			close: 33,
			idea: {
				...idea,
				direction: 'bearish',
				setup: 'false_breakout',
				odds: { cases: 12, own_cases: 0, own_wins: 0 }
			}
		}
	]
};
const show = (page = list, query = {}) => render(SwingIdeas, { page, query });
const row = (ticker: string) => screen.getByRole('row', { name: new RegExp(ticker) });

it('lists the watched shares and the most traded ones apart, with the levels and the odds', () => {
	show();
	const [mine, others] = screen.getAllByRole('table');
	expect(within(mine as HTMLElement).getByText('PETR4')).toBeTruthy();
	expect(within(others as HTMLElement).getByText('ITUB4')).toBeTruthy();
	const text = row('PETR4').textContent ?? '';
	for (const part of ['Buy', 'Uptrend', '41.60', '40.20', '44.40', '+6.7%', '−3.4%', '1 : 2', '46%', '212'])
		expect(text).toContain(part);
	expect(screen.getByRole('link', { name: 'PETR4' }).getAttribute('href')).toBe('/assets/PETR4');
});

it('marks a sale as short and a small sample without a rate', () => {
	show();
	const text = row('ITUB4').textContent ?? '';
	expect(text).toContain('Sell short');
	expect(text).toContain('Small sample');
	expect(text).not.toMatch(/\d%\s*of/);
});

it('says why a watched share has no idea', () => {
	show();
	expect(row('VALE3').textContent).toContain('close above 62.10');
	expect(row('BBAS3').textContent).toContain('lost money');
	expect(row('GONE3').textContent).toContain('did not trade');
});

it('opens the reason, the signs and when to give up', async () => {
	show();
	expect(screen.queryByText(/Give up/)).toBeNull();
	await fireEvent.click(within(row('PETR4')).getByRole('button', { name: /Why/ }));
	const details = screen.getByRole('region', { name: 'Reason of PETR4' });
	expect(details.textContent).toContain('3 of 5');
	expect(details.textContent).toContain('0.8');
	expect(details.textContent).toContain('Jan 6');
	expect(details.textContent).toContain('8 sessions');
	expect(within(details).getByRole('table', { name: 'Signs' }).textContent).toContain('41.00 against 37.50');
});

it('tells before the first scan and when nothing matches', () => {
	show({ watched: [], most_traded: [] });
	expect(screen.getByText(/first scan/)).toBeTruthy();
	show({ session: '2026-12-30', watched: [], most_traded: [] }, { direction: 'bearish' });
	expect(screen.getByText('No idea with this filter.')).toBeTruthy();
});
