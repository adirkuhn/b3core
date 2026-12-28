import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import type { Schemas } from '#lib/api/client.ts';
import StrategyForm from './StrategyForm.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const strangle: Schemas['CatalogStrategy'] = {
	structure: 'short_put',
	family: 'income',
	unlimited_loss: false,
	enabled: true,
	configured: true,
	parameters: [
		{ key: 'typical_sessions', kind: 'sessions', default: 31, min: 1, max: 250 },
		{ key: 'sold_delta', kind: 'delta', default: 0.16, min: 0.03, max: 0.5, value: 0.2 },
		{ key: 'buy_back', kind: 'share', default: 0.35, min: 0.05, max: 0.95 }
	]
};

it('shows each parameter with its default and saves only what differs', async () => {
	const sent = answerWith(200, strangle);
	render(StrategyForm, { strategy: strangle });
	const delta = screen.getByLabelText<HTMLInputElement>('Delta sold');
	expect(delta.value).toBe('0.2');
	const share = screen.getByLabelText<HTMLInputElement>('Buy back at');
	expect(share.value).toBe('');
	expect(share.placeholder).toBe('35');
	expect(screen.getByText(/Default 35%/)).toBeTruthy();
	await fireEvent.input(share, { target: { value: '50' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{
			method: 'PUT',
			path: '/api/v1/admin/strategies/short_put/config',
			body: { enabled: true, parameters: { sold_delta: 0.2, buy_back: 0.5 } }
		}
	]);
});

it('clears a field back to its default', async () => {
	const sent = answerWith(200, strangle);
	render(StrategyForm, { strategy: strangle });
	await fireEvent.click(screen.getByRole('button', { name: 'Use the default of Delta sold' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(sent).toHaveLength(1));
	expect(sent[0]?.body).toEqual({ enabled: true, parameters: {} });
});

it('brings the whole strategy back to its defaults', async () => {
	const sent = answerWith(204);
	render(StrategyForm, { strategy: strangle });
	await fireEvent.click(screen.getByRole('button', { name: 'Restore all defaults' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{ method: 'DELETE', path: '/api/v1/admin/strategies/short_put/config', body: undefined }
	]);
});

it('tells which value the server refused', async () => {
	answerWith(
		400,
		problem(400, 'VALIDATION_FAILED', [{ field: 'parameters.sold_delta', code: 'INVALID_VALUE' }])
	);
	render(StrategyForm, { strategy: strangle });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(screen.getByRole('alert').textContent).toContain('Delta sold'));
});
