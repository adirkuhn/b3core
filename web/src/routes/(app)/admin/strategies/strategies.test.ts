import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith } from '#lib/testing.ts';
import type { Schemas } from '#lib/api/client.ts';
import StrategyRow from './StrategyRow.svelte';
import { familiesOf, matches } from './catalog.ts';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const strangle: Schemas['CatalogStrategy'] = {
	structure: 'short_strangle',
	family: 'volatility',
	unlimited_loss: true,
	enabled: true,
	configured: true,
	parameters: [{ key: 'sold_delta', kind: 'delta', default: 0.2, min: 0.05, max: 0.45, value: 0.25 }]
};
const box: Schemas['CatalogStrategy'] = {
	structure: 'box',
	family: 'rate',
	unlimited_loss: false,
	enabled: false,
	configured: true,
	parameters: []
};

it('turns a strategy off and keeps its tuned parameters', async () => {
	const sent = answerWith(200, { ...strangle, enabled: false });
	render(StrategyRow, { strategy: strangle });
	const toggle = screen.getByRole('checkbox', { name: 'Suggest Short strangle' });
	expect((toggle as HTMLInputElement).checked).toBe(true);
	expect(screen.getByText('Unlimited loss')).toBeTruthy();
	expect(screen.getByText('Tuned')).toBeTruthy();
	await fireEvent.click(toggle);
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{
			method: 'PUT',
			path: '/api/v1/admin/strategies/short_strangle/config',
			body: { enabled: false, parameters: { sold_delta: 0.25 } }
		}
	]);
});

it('turns a strategy back on', async () => {
	const sent = answerWith(200, { ...box, enabled: true });
	render(StrategyRow, { strategy: box });
	await fireEvent.click(screen.getByRole('checkbox', { name: 'Suggest Box' }));
	await waitFor(() => expect(sent).toHaveLength(1));
	expect(sent[0]?.body).toEqual({ enabled: true, parameters: {} });
});

it('groups the catalog by family in the order of the contract and finds by name', () => {
	const groups = familiesOf([box, strangle]);
	expect(groups.map((g) => g.family)).toEqual(['volatility', 'rate']);
	expect(matches(strangle, 'strangle')).toBe(true);
	expect(matches(strangle, 'VENDIDO')).toBe(false);
	expect(matches(box, '')).toBe(true);
});

it('tells the ideas of the latest session and how the past scenarios ended', () => {
	render(StrategyRow, {
		strategy: { ...strangle, record: { session: '2026-12-18', ideas: 12, settled: 40, won: 30 } }
	});
	expect(screen.getByText('12 ideas on Dec 18, 2026 · won 75% of 40 past scenarios')).toBeTruthy();
});

it('says when a strategy has no settled scenario yet, and marks those admins built', () => {
	render(StrategyRow, {
		strategy: {
			...box,
			structure: 'custom_abcdefgh',
			family: 'custom',
			record: { ideas: 0, settled: 0, won: 0 }
		}
	});
	expect(screen.getByText('No idea yet · no past scenario settled')).toBeTruthy();
	expect(screen.getByText('built')).toBeTruthy();
});
