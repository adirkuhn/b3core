import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith, problem } from '#lib/testing.ts';
import ExitSimulator from './ExitSimulator.svelte';

const suggestion = {
	structure: 'bull_call_spread',
	underlying: 'ABCD4',
	date: '2099-12-18',
	expiry: '2100-01-15',
	legs: [
		{ side: 'buy', instrument: 'call', ticker: 'ABCDA40', strike: 40, price: 1 },
		{ side: 'sell', instrument: 'call', ticker: 'ABCDA42', strike: 42, price: 0.4 }
	],
	cost: 0.6,
	breakevens: [40.6],
	levels: { entry: 39, target_upper: 42 },
	plan: { exit_by: '2100-01-08' },
	outlook: { aim: 'up', fit: 'for', now: true }
} as unknown as Schemas['Suggestion'];
const points = Array.from({ length: 21 }, (_, i) => {
	const price = 36 + i / 2;
	const [a, b] = [Math.max(price - 40, 0) + 0.5, Math.max(price - 42, 0) + 0.2];
	return {
		price,
		legs: [a, b],
		profit: a - b - 0.6,
		profit_at_expiry: Math.min(Math.max(price - 40, 0), 2) - 0.6,
		fees: 0.01
	};
});
const answer = { days: ['2099-12-18', '2100-01-08', '2100-01-15'], points, unpriced: [] };
const props = { suggestion, units: 100, priced: { spot: 39, day: '2099-12-18' } };

it('shows each leg at the target, in the order to unwind, on the last session of the plan', async () => {
	const sent = answerWith(200, answer);
	render(ExitSimulator, props);
	expect((await screen.findByRole('slider')).getAttribute('aria-valuetext')).toContain('42.00');
	expect(sent[0]).toMatchObject({
		path: '/api/v1/strategies/simulate',
		body: { day: '2100-01-08', spot: 39 }
	});
	const rows = screen.getAllByRole('row').map((r) => r.textContent ?? '');
	expect(rows[1]).toContain('Buy back 100');
	expect(rows[1]).toContain('ABCDA42');
	expect(rows[2]).toContain('Sell 100');
	// 2.50 - 0.20 - 0.60 on 100 units.
	expect(screen.getByRole('status').textContent).toContain('+R$170.00');
	expect(screen.getByText(/pay R\$20.00 .* receive R\$250.00/)).toBeTruthy();
});

it('moves the price without asking the server again', async () => {
	const sent = answerWith(200, answer);
	render(ExitSimulator, props);
	await fireEvent.input(await screen.findByRole('slider'), { target: { value: '0' } });
	expect(screen.getByRole('status').textContent).toContain('−R$30.00');
	await fireEvent.click(screen.getByRole('tab', { name: 'Result by price' }));
	expect(screen.getByRole('row', { name: /36.00.*chosen/ }).textContent).toContain('−R$60.00');
	expect(sent).toHaveLength(1);
});

it('asks again for another day', async () => {
	const sent = answerWith(200, answer);
	render(ExitSimulator, props);
	await screen.findByRole('slider');
	await fireEvent.change(screen.getByLabelText('Leaving on'), { target: { value: '2100-01-15' } });
	expect(sent[1]?.body).toMatchObject({ day: '2100-01-15' });
});

it('names the leg it cannot price instead of a number', async () => {
	answerWith(200, { ...answer, points: [], unpriced: [1] });
	render(ExitSimulator, props);
	expect((await screen.findByText(/no volatility/)).textContent).toContain('ABCDA42');
	expect(screen.queryByRole('slider')).toBeNull();
});

it('tells a failure', async () => {
	answerWith(400, problem(400, 'VALIDATION_FAILED'));
	render(ExitSimulator, props);
	expect(await screen.findByRole('alert')).toBeTruthy();
});

it('keeps the prices it was asked with until the reader takes the new ones', async () => {
	const sent = answerWith(200, answer);
	const { rerender } = render(ExitSimulator, props);
	await screen.findByRole('slider');
	const legs = suggestion.legs.map((l) => ({ ...l, price: l.price + 0.5 }));
	await rerender({
		...props,
		suggestion: { ...suggestion, legs },
		priced: { spot: 39.5, day: '2099-12-18' }
	});
	expect(sent).toHaveLength(1);
	await fireEvent.click(screen.getByRole('button', { name: 'Use the new prices' }));
	expect(sent[1]?.body).toMatchObject({ spot: 39.5, legs: [{ price: 1.5 }, { price: 0.9 }] });
});
