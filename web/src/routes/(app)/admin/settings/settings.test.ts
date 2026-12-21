import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import SettingForm from './SettingForm.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const plain = {
	key: 'google.client_id',
	description: 'Client ID',
	secret: false,
	is_set: true,
	value: 'old'
};
const secret = { key: 'google.client_secret', description: 'Client secret', secret: true, is_set: true };

it('changes a setting', async () => {
	const sent = answerWith(204);
	render(SettingForm, { setting: plain });
	const input = screen.getByLabelText<HTMLInputElement>('google.client_id');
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
	const input = screen.getByLabelText<HTMLInputElement>('google.client_secret');
	expect([input.type, input.value, input.autocomplete]).toEqual(['password', '', 'off']);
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
	await fireEvent.input(screen.getByLabelText('google.client_id'), { target: { value: 'new' } });
	expect(save.disabled).toBe(false);
});

it('explains an invalid value', async () => {
	answerWith(400, problem(400, 'VALIDATION_FAILED', [{ field: 'value', code: 'INVALID_VALUE' }]));
	render(SettingForm, { setting: plain });
	await fireEvent.input(screen.getByLabelText('google.client_id'), { target: { value: 'bad' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save' }));
	expect((await screen.findByRole('alert')).textContent).toContain('not valid');
	expect(invalidateAll).not.toHaveBeenCalled();
});
