import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import IdeaStrip from './IdeaStrip.svelte';

const suggestion = {
	id: '0193f0c0-0000-7000-8000-000000000001',
	uri: 'urn:b3lab:suggestion:1',
	underlying: 'ABCD4',
	date: '2026-12-22',
	structure: 'bull_put_spread',
	regime: 'uptrend',
	iv_bracket: 'middle',
	season: 'ordinary',
	expiry: '2027-01-15',
	legs: [],
	cost: -0.7,
	breakevens: [29.3],
	levels: { entry: 32, stop_lower: 29, target_upper: 35 },
	prob_chart: 0.75,
	prob_theoretical: 0.62,
	prob_historical: { rate: 0.55, wins: 11, cases: 20, scope: 'same_situation' },
	outlook: { aim: 'up', fit: 'for', reason: 'above_average', now: true },
	status: 'open',
	created_at: '2026-12-22T21:00:00Z'
} as Schemas['Suggestion'];

it('tells the levels drawn on the chart and each probability apart', () => {
	const onclose = vi.fn();
	render(IdeaStrip, { suggestion, onclose });
	const strip = screen.getByRole('region', { name: /Bull put spread/ });
	expect(strip.textContent).toContain('Entry 32.00');
	expect(strip.textContent).toContain('Stop 29.00');
	expect(strip.textContent).toContain('Target 35.00');
	expect(strip.textContent).toContain('75%');
	expect(strip.textContent).toContain('62%');
	expect(strip.textContent).toContain('55%');
	expect(strip.textContent).toContain('You receive 0.70');
	expect(strip.textContent).toContain('Aims at: rise. Can enter now.');
	void fireEvent.click(screen.getByRole('button', { name: 'Hide from the chart' }));
	expect(onclose).toHaveBeenCalled();
});
