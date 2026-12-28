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
