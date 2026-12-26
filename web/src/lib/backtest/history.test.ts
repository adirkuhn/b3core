import { fireEvent, render, screen } from '@testing-library/svelte';
import { beforeAll, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith } from '#lib/testing.ts';
import HistoryBacktest from './HistoryBacktest.svelte';

// jsdom has no modal dialogs.
beforeAll(() => {
	HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
		this.open = true;
	};
	HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
		this.open = false;
	};
});

const result: Schemas['BacktestHistory'] = {
	underlying: 'ABCD4',
	structure: 'short_put',
	from: '2022-01-03',
	to: '2026-12-18',
	step: 5,
	sessions: 248,
	runs: [
		{
			date: '2026-11-03',
			expiry: '2026-12-18',
			cost: -1,
			capital: 35,
			exit: { date: '2026-11-20', value: -0.3, profit: 0.7, profit_share: 0.02, reason: 'take_profit' }
		},
		{
			date: '2026-10-06',
			expiry: '2026-11-20',
			cost: -1,
			capital: 35,
			exit: { date: '2026-10-30', value: -3, profit: -2, profit_share: -0.057, reason: 'exit_by' },
			hold: { date: '2026-11-20', value: -4, profit: -3, profit_share: -0.086 }
		}
	],
	tally: {
		runs: 2,
		wins: 1,
		open: 0,
		profit: -1.3,
		returns: 2,
		average_return: -0.0185,
		worst_return: -0.057,
		best_return: 0.02,
		hold: { runs: 1, wins: 0, average_return: -0.086 }
	}
};

it('runs the structure over the history of the asset and sums it', async () => {
	const sent = answerWith(200, result);
	render(HistoryBacktest, { ticker: 'ABCD4', structure: 'short_put' });
	await fireEvent.click(screen.getByRole('button', { name: 'Backtest over the history' }));
	expect(await screen.findByText(/248 sessions analysed/)).toBeTruthy();
	expect(sent[0]?.path).toBe('/api/v1/assets/ABCD4/backtest/history?structure=short_put');
	expect(screen.getByText('Ended with a profit').nextElementSibling?.textContent).toContain('1 / 2');
	const runs = screen.getByRole('region', { name: 'Each entry' });
	expect(runs.querySelectorAll(':scope > table > tbody > tr:not(.legs)')).toHaveLength(2);
	// Each run opens to the share and its legs.
	expect(runs.querySelectorAll(':scope > table > tbody > tr.legs details')).toHaveLength(2);
	expect(screen.getByText(/today's rating of the company/)).toBeTruthy();
	// Asked again, it keeps the result.
	await fireEvent.click(screen.getByRole('button', { name: 'Close' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Backtest over the history' }));
	expect(sent).toHaveLength(1);
});
