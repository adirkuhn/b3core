import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import SuggestionCard from '#lib/market/SuggestionCard.svelte';
import { answerWith, problem } from '#lib/testing.ts';
import Trade from './Trade.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const suggestion: Schemas['Suggestion'] = {
	id: 's1',
	uri: 'urn:b3lab:suggestion:s1',
	underlying: 'ABCD4',
	date: '2026-12-18',
	structure: 'bull_put_spread',
	regime: 'uptrend',
	iv_bracket: 'high',
	season: 'ordinary',
	expiry: '2027-01-15',
	legs: [
		{ side: 'sell', instrument: 'put', ticker: 'ABCDM380', strike: 38, price: 1 },
		{ side: 'buy', instrument: 'put', ticker: 'ABCDM350', strike: 35, price: 0.3 }
	],
	cost: -0.7,
	max_profit: 0.7,
	max_loss: 2.3,
	breakevens: [37.3],
	levels: { entry: 40, stop_lower: 38, target_upper: 44 },
	prob_chart: 0.75,
	prob_theoretical: 0.68,
	status: 'open',
	created_at: '2026-12-18T22:00:00Z'
};
const trade: Schemas['Trade'] = {
	id: 't1',
	uri: 'urn:b3lab:trade:t1',
	suggestion_id: 's1',
	underlying: 'ABCD4',
	structure: 'bull_put_spread',
	expiry: '2027-01-15',
	quantity: 100,
	entry_price: -0.7,
	opened_on: '2026-12-18',
	notes: '<b>x</b>',
	created_at: '2026-12-18T22:00:00Z'
};

it('shows the three measures apart', () => {
	render(SuggestionCard, { suggestion });
	const odds = screen.getByRole('group', { name: 'Three independent measures' });
	expect(odds.textContent).toContain('75%');
	expect(odds.textContent).toContain('68%');
	expect(odds.textContent).toContain('—');
});

it('opens with the money for the chosen units', async () => {
	render(SuggestionCard, { suggestion, named: true });
	const link = screen.getByRole('link', { name: 'ABCD4' });
	expect(link.getAttribute('href')).toBe('/assets/ABCD4');
	const amount = (name: string) => screen.getByText(name).nextElementSibling?.textContent;
	expect([amount('You receive'), amount('Largest profit'), amount('Largest loss')]).toEqual([
		'R$70.00',
		'R$70.00',
		'R$230.00'
	]);
	await fireEvent.input(screen.getByLabelText('Units'), { target: { value: '200' } });
	expect(amount('Largest loss')).toBe('R$460.00');
});

it('records an executed credit with a negative price', async () => {
	const sent = answerWith(201, trade);
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'I executed this' }));
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-18' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record trade' }));
	expect(await screen.findByText(/Executed/)).toBeTruthy();
	expect(sent).toEqual([
		{
			method: 'POST',
			path: '/api/v1/suggestions/s1/trade',
			body: { quantity: 100, price: -0.7, day: '2026-12-18' }
		}
	]);
});

it('ignores a suggestion once', async () => {
	const sent = answerWith(204);
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'Ignore' }));
	expect(await screen.findByText('Ignored')).toBeTruthy();
	expect(sent[0]?.path).toBe('/api/v1/suggestions/s1/ignore');
	expect(screen.queryByRole('button', { name: 'I executed this' })).toBeNull();
});

it('explains a decision that was made elsewhere', async () => {
	answerWith(409, problem(409, 'ALREADY_DECIDED'));
	render(SuggestionCard, { suggestion });
	await fireEvent.click(screen.getByRole('button', { name: 'Ignore' }));
	expect((await screen.findByRole('alert')).textContent).toContain('already');
});

it('closes a credit by paying', async () => {
	const sent = answerWith(200, trade);
	render(Trade, { trade });
	expect(screen.getByText('<b>x</b>')).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Close trade' }));
	await fireEvent.input(screen.getByLabelText('Net price per unit'), { target: { value: '0.2' } });
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-12-21' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Record the end' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.body).toEqual({ price: -0.2, day: '2026-12-21', reason: 'target' });
});

it('shows a loss once, without a double negative', () => {
	const closed = { exit_price: -0.9, closed_on: '2026-12-21', exit_reason: 'stop', profit: -20 } as const;
	render(Trade, { trade: { ...trade, ...closed } });
	expect(screen.getByText(/lost/).textContent).not.toContain('-');
});
