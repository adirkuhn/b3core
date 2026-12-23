import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith, problem } from '#lib/testing.ts';
import Backtest from './Backtest.svelte';

const result: Schemas['Backtest'] = {
	underlying: 'ABCD4',
	date: '2026-09-15',
	spot: 40,
	until: '2026-11-03',
	ideas: [
		{
			structure: 'bull_call_spread',
			expiry: '2026-10-16',
			legs: [
				{ side: 'buy', instrument: 'call', ticker: 'ABCDJ40', strike: 40, price: 1.5, quantity: 1 },
				{ side: 'sell', instrument: 'call', ticker: 'ABCDJ44', strike: 44, price: 0.5, quantity: 1 }
			],
			cost: 1,
			max_profit: 3,
			max_loss: 1,
			levels: { entry: 40, stop_lower: 38, target_upper: 44 },
			capital: 1,
			exit: { date: '2026-10-02', value: 2.1, profit: 1.1, profit_share: 1.1, reason: 'take_profit' },
			hold: { date: '2026-10-16', value: 0, profit: -1, profit_share: -1 },
			series: [
				{ date: '2026-09-15', value: 1, spot: 40 },
				{ date: '2026-10-02', value: 2.1, spot: 43 }
			]
		}
	]
};

it('runs the engine on a past day and shows both results', async () => {
	const sent = answerWith(200, result);
	render(Backtest, { ticker: 'ABCD4' });
	await fireEvent.input(screen.getByLabelText('Past session'), { target: { value: '2026-09-15' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Run the backtest' }));
	expect(await screen.findByText('Take profit reached')).toBeTruthy();
	expect(sent[0]?.path).toBe('/api/v1/assets/ABCD4/backtest?date=2026-09-15');
	const row = screen.getByRole('row', { name: /Bull call spread/ });
	expect(row.textContent).toContain('110');
	expect(row.textContent).toContain('−100');
	expect(screen.getByText(/split or similar event/)).toBeTruthy();
	expect(screen.getByText(/without fees/)).toBeTruthy();
});

it('explains a day without later sessions', async () => {
	answerWith(400, problem(400, 'NO_LATER_SESSIONS'));
	render(Backtest, { ticker: 'ABCD4' });
	await fireEvent.input(screen.getByLabelText('Past session'), { target: { value: '2026-12-22' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Run the backtest' }));
	expect((await screen.findByRole('alert')).textContent).toContain('sessions after');
});
