import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import SettingForm from './SettingForm.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const base = { zero_turns_off: false, secret: false, is_set: true } as const;
const plain = {
	...base,
	key: 'google.client_id',
	description: 'Client ID',
	group: 'site',
	kind: 'text',
	value: 'old'
} as const;
const secret = {
	...base,
	key: 'google.client_secret',
	description: 'Client secret',
	group: 'site',
	kind: 'secret',
	secret: true
} as const;

it('changes a setting', async () => {
	const sent = answerWith(204);
	render(SettingForm, { setting: plain });
	const input = screen.getByLabelText<HTMLInputElement>('Google client ID');
	expect(input.value).toBe('old');
	await fireEvent.input(input, { target: { value: 'new' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{ method: 'PUT', path: '/api/v1/admin/settings/google.client_id', body: { value: 'new' } }
	]);
	expect(screen.getByRole('status').textContent).toContain('Saved');
});

it('never shows a secret, not even after saving it', async () => {
	answerWith(204);
	render(SettingForm, { setting: secret });
	const input = screen.getByLabelText<HTMLInputElement>('Google client secret');
	expect([input.type, input.value, input.autocomplete]).toEqual(['password', '', 'new-password']);
	await fireEvent.input(input, { target: { value: 'hidden' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(input.value).toBe(''));
});

it('removes a value', async () => {
	const sent = answerWith(204);
	render(SettingForm, { setting: secret });
	await fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.method).toBe('DELETE');
});

it('saves only a value that changed', async () => {
	render(SettingForm, { setting: plain });
	const save = screen.getByRole<HTMLButtonElement>('button', { name: 'Save' });
	expect(save.disabled).toBe(true);
	await fireEvent.input(screen.getByLabelText('Google client ID'), { target: { value: 'new' } });
	expect(save.disabled).toBe(false);
});

it('explains an invalid value', async () => {
	answerWith(400, problem(400, 'VALIDATION_FAILED', [{ field: 'value', code: 'INVALID_VALUE' }]));
	render(SettingForm, { setting: plain });
	await fireEvent.input(screen.getByLabelText('Google client ID'), { target: { value: 'bad' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	expect((await screen.findByRole('alert')).textContent).toContain('not valid');
	expect(invalidateAll).not.toHaveBeenCalled();
});

it('shows a share as a percentage within its bounds and saves the fraction', async () => {
	const sent = answerWith(204);
	render(SettingForm, {
		setting: {
			...base,
			key: 'strategy.max_debit_share',
			description: 'Most a debit spread may cost',
			group: 'strategy',
			kind: 'share',
			min: 0.1,
			max: 0.5,
			default: '0.25',
			value: '0.25'
		}
	});
	const input = screen.getByLabelText<HTMLInputElement>('Most to pay for a debit spread');
	expect([input.type, input.value, input.min, input.max]).toEqual(['number', '25', '10', '50']);
	expect(screen.getByText('% of the width')).toBeTruthy();
	expect(screen.getByText(/From 10 to 50/)).toBeTruthy();
	await fireEvent.input(input, { target: { value: '30' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent[0]?.body).toEqual({ value: '0.3' });
});

it('switches a setting on and off', async () => {
	const sent = answerWith(204);
	render(SettingForm, {
		setting: { ...base, key: 'api.market_data', description: 'x', group: 'api', kind: 'switch', value: 'on' }
	});
	await fireEvent.change(screen.getByLabelText('Prices through API keys'), { target: { value: 'off' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	await waitFor(() => expect(sent[0]?.body).toEqual({ value: 'off' }));
});

it('falls back to the key and description of a setting it does not know', () => {
	render(SettingForm, {
		setting: {
			...base,
			key: 'new.thing',
			description: 'Something new',
			group: 'site',
			kind: 'text',
			is_set: false
		}
	});
	expect(screen.getByLabelText('new.thing')).toBeTruthy();
	expect(screen.getByText(/Something new/)).toBeTruthy();
});
