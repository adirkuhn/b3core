import { fireEvent, render, screen, within } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import { answerWith } from '#lib/testing.ts';
import RateTrades from './RateTrades.svelte';

const row = (ticker: string, strike: number, extra = {}) => ({
	ticker,
	expiry: '2027-01-15',
	sessions: 16,
	strike,
	premium: 12.31,
	cost: 28.73,
	profit: 0.71,
	return: 0.0247,
	per_year: 0.47,
	cdi_share: 2.8,
	below_cdi: false,
	protection: 0.3,
	extrinsic: 0.71,
	trades: 120,
	volume: 950000,
	...extra
});

const list = (items: unknown[], extra = {}) => ({
	ticker: 'PETR4',
	date: '2026-12-23',
	spot: 41.04,
	selic: 0.15,
	items,
	total: items.length,
	...extra
});

it('lists every strike, marks those below the CDI and sorts on request', async () => {
	const sent = answerWith(
		200,
		list([row('PETRA370', 29.44), row('PETRA380', 38, { below_cdi: true, return: 0.0016 })])
	);
	render(RateTrades, { props: { ticker: 'PETR4' } });
	const table = await screen.findByRole('table');
	const rows = within(table).getAllByRole('row');
	expect(rows).toHaveLength(3);
	expect(within(rows[1]!).getByText('PETRA370')).toBeTruthy();
	expect(within(rows[1]!).getByText('2.5%')).toBeTruthy();
	expect(within(rows[2]!).getByText('Below the CDI')).toBeTruthy();
	expect(screen.getByText(/premium is the close of Dec 23, 2026/)).toBeTruthy();
	expect(sent[0]?.path).toContain('/api/v1/assets/PETR4/rate-trades');
	expect(sent[0]?.path).not.toContain('min_return');

	answerWith(200, list([row('PETRA370', 29.44)]));
	await fireEvent.click(screen.getByRole('button', { name: 'Protection' }));
	await screen.findByRole('table');
});

it('filters by a least return when asked', async () => {
	answerWith(200, list([row('PETRA370', 29.44)]));
	render(RateTrades, { props: { ticker: 'PETR4' } });
	await screen.findByRole('table');
	const sent = answerWith(200, list([]));
	await fireEvent.input(screen.getByLabelText('Least return to the expiry (%)'), { target: { value: '2' } });
	await fireEvent.submit(screen.getByLabelText('Least return to the expiry (%)').closest('form')!);
	expect(
		await screen.findByText('No call in the money pays more than its intrinsic value with these filters.')
	).toBeTruthy();
	expect(sent[0]?.path).toContain('min_return=0.02');
});
