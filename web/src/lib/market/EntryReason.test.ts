import { render, screen } from '@testing-library/svelte';
import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import EntryReason from './EntryReason.svelte';
import { reasonLine } from './evidence.ts';

const evidence: Schemas['Evidence'] = {
	close: 164.5,
	price: 164.5,
	regime: 'uptrend',
	score: 0.8,
	support: 158.9,
	resistance: 169,
	conditions: [
		{ name: 'trend', met: true, value: 4, limit: 5 },
		{ name: 'price_above_average', met: true, value: 164.5, limit: 161.2 },
		{ name: 'rsi_not_overbought', met: true, value: 58, limit: 70 }
	],
	checks: [
		{ name: 'strong_trend', supports: true },
		{ name: 'beyond_sma20', supports: true },
		{ name: 'beyond_sma200', supports: false }
	],
	indicators: { sma20: 161.2, sma200: 166.1, rsi: 58, adx: 27 },
	watch: {
		confirm: 165.4,
		target: 169,
		projected: false,
		stop: 158.9,
		pace: 3,
		turns: [{ horizon: 'long', price: 166.8 }],
		history: { episodes: 29, target: 14, stop: 12 },
		volume_ratio: 0.9,
		rsi: 58
	}
};
const outlook: Schemas['Outlook'] = { aim: 'up', fit: 'for', reason: 'above_average', now: true, evidence };

it('tells what allowed the entry, what to follow and when to give up', () => {
	render(EntryReason, { outlook, breakevens: [168.02, 174.66] });
	const allowed = screen.getByRole('table', { name: 'What allowed the entry' }).textContent ?? '';
	expect(allowed).toContain('4 of 5');
	expect(allowed).toContain('164.50 against 161.20');
	expect(screen.getByRole('table', { name: 'Other signs of the chart' }).textContent).toContain('No');
	const follow = screen.getByRole('table', { name: 'To be surer, follow' }).textContent ?? '';
	expect(follow).toContain('165.40');
	expect(follow).toContain('0.9');
	expect(follow).toContain('166.80');
	expect(screen.getByText(/close below 158.90/)).toBeTruthy();
	expect(screen.getByText(/14 of 29/)).toBeTruthy();
	expect(screen.getByText(/168.02 and 174.66/)).toBeTruthy();
});

it('tells what is missing while the price of the day is below the average', () => {
	const conditions = evidence.conditions.map((c) =>
		c.name === 'price_above_average' ? { ...c, met: false, value: 160 } : c
	);
	render(EntryReason, {
		outlook: { ...outlook, now: false, evidence: { ...evidence, price: 160, conditions } },
		breakevens: []
	});
	const missing = screen.getByRole('table', { name: 'What is missing to enter' }).textContent ?? '';
	expect(missing).toContain('160.00 against 161.20');
	expect(missing).toContain('No');
	expect(screen.getByText(/price of now, 160.00/)).toBeTruthy();
});

it('leaves the rules of an entry out of an idea that does not follow the direction', () => {
	render(EntryReason, {
		outlook: { ...outlook, aim: 'sideways', fit: 'against', now: false },
		breakevens: []
	});
	expect(screen.queryByRole('table', { name: /allowed|missing/ })).toBeNull();
	expect(screen.queryByRole('table', { name: 'To be surer, follow' })).toBeNull();
	expect(screen.getByRole('table', { name: 'Other signs of the chart' })).toBeTruthy();
});

it('sums the reason up in a line', () => {
	expect(reasonLine(outlook)).toBe('Uptrend, price above the 20-day average and RSI not stretched.');
	expect(reasonLine({ ...outlook, now: false })).toBeUndefined();
	expect(reasonLine({ aim: 'up', fit: 'for', now: true })).toBeUndefined();
});
