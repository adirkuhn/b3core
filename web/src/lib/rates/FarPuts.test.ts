import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import { answerWith } from '#lib/testing.ts';
import FarPuts from './FarPuts.svelte';

const row = (ticker: string, strike: number, extra = {}) => ({
	ticker,
	expiry: '2027-01-15',
	sessions: 16,
	strike,
	premium: 0.12,
	delta: 0.08,
	volatility: 0.34,
	exercise: 0.07,
	distance: 0.123,
	breakeven: 35.88,
	return: 0.0033,
	per_year: 0.054,
	cdi_share: 0.38,
	below_cdi: true,
	stress: [
		{ fall: 0.1, profit: 0.12 },
		{ fall: 0.2, profit: -3.05 },
		{ fall: 0.3, profit: -7.15 }
	],
	trades: 40,
	volume: 12000,
	...extra
});

it('lists the far puts with the chance of exercise and what a fall would cost', async () => {
	const sent = answerWith(200, {
		ticker: 'PETR4',
		date: '2026-12-23',
		spot: 41.04,
		selic: 0.15,
		items: [row('PETRM360', 36), row('PETRM370', 37, { exercise: 0.11, below_cdi: false })],
		total: 2
	});
	render(FarPuts, { props: { ticker: 'PETR4' } });
	expect(await screen.findByText('PETRM360')).toBeTruthy();
	expect(sent[0]?.path).toBe('/api/v1/assets/PETR4/far-puts?sort=chance&limit=100');
	const first = screen.getByText('PETRM360').closest('tr');
	expect(first?.textContent).toContain('7.0%');
	expect(first?.textContent).toContain('−7.15');
	expect(first?.textContent).toContain('Below the CDI');
	expect(screen.getByText(/can cost many times the premium/)).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Distance' }));
	await waitFor(() => expect(sent.at(-1)?.path).toContain('sort=distance'));
});
