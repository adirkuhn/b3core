import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith } from '#lib/testing.ts';
import type { Schemas } from '#lib/api/client.ts';
import CustomEditor from './CustomEditor.svelte';

const navigation = vi.hoisted(() => ({ goto: vi.fn(), invalidateAll: vi.fn() }));
vi.mock('$app/navigation', () => navigation);
beforeEach(() => {
	navigation.goto.mockReset();
	navigation.invalidateAll.mockReset();
});

const built: Schemas['CatalogStrategy'] = {
	structure: 'custom_abcdefgh',
	family: 'custom',
	unlimited_loss: false,
	enabled: true,
	configured: true,
	parameters: [],
	custom: {
		id: '0190c0de-0000-7000-8000-000000000000',
		uri: 'urn:b3lab:strategy:custom:0190c0de-0000-7000-8000-000000000000',
		name: 'Naked call',
		description: '',
		created_at: '2026-12-28T10:00:00Z',
		updated_at: '2026-12-28T10:00:00Z',
		template: {
			legs: [{ side: 'sell', instrument: 'call', ratio: 1, strike: 'delta', value: 0.2 }],
			expiry: { nearest: 10, typical: 21, farthest: 45 }
		}
	}
};

it('builds a strategy and opens it', async () => {
	const sent = answerWith(201, built);
	render(CustomEditor);
	await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Trava de alta' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Add a leg' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Save strategy' }));
	await waitFor(() => expect(navigation.goto).toHaveBeenCalledWith('/admin/strategies/custom_abcdefgh'));
	expect(sent[0]).toMatchObject({ method: 'POST', path: '/api/v1/admin/strategies' });
	expect(sent[0]?.body).toMatchObject({ name: 'Trava de alta', enabled: true });
});

it('previews the legs on an asset and warns of a loss without a limit', async () => {
	const preview: Schemas['StrategyPreview'] = {
		underlying: 'PETR4',
		date: '2026-12-18',
		regime: 'range',
		iv_bracket: 'high',
		called: true,
		reasons: [],
		ideas: [
			{
				underlying: 'PETR4',
				date: '2026-12-18',
				structure: 'custom_aaaaaaaa',
				regime: 'range',
				iv_bracket: 'high',
				season: 'ordinary',
				expiry: '2027-01-15',
				legs: [{ side: 'sell', instrument: 'call', ticker: 'PETRA40', strike: 40, price: 0.8, quantity: 1 }],
				cost: -0.8,
				max_profit: 0.8,
				breakevens: [40.8],
				levels: { entry: 38 },
				prob_chart: 0.6,
				prob_theoretical: 0.8
			}
		]
	};
	const sent = answerWith(200, preview);
	render(CustomEditor, { strategy: built });
	await fireEvent.click(screen.getByRole('button', { name: 'Try' }));
	await screen.findByText(/Its loss has no limit/);
	expect(sent[0]).toMatchObject({ method: 'POST', path: '/api/v1/strategies/preview' });
	expect(sent[0]?.body).toMatchObject({ ticker: 'PETR4', template: built.custom?.template });
	expect(screen.getByText('Theoretical chance of profit')).toBeTruthy();
	expect(screen.getByText('Share of the chart checks for it')).toBeTruthy();
});

it('says why a template gives no idea', async () => {
	answerWith(200, {
		underlying: 'PETR4',
		date: '2026-12-18',
		called: true,
		reasons: ['no_strikes', 'no_strikes'],
		ideas: []
	});
	render(CustomEditor, { strategy: built });
	await fireEvent.click(screen.getByRole('button', { name: 'Try' }));
	await screen.findByText('No idea on PETR4: the strikes or deltas asked are not traded.');
});
