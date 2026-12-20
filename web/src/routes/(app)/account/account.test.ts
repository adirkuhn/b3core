import { fireEvent, render, screen } from '@testing-library/svelte';
import { expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import Confirm from '#lib/components/Confirm.svelte';
import KeyForm from './keys/KeyForm.svelte';
import PasswordForm from './PasswordForm.svelte';

vi.mock('$app/navigation', () => ({ invalidateAll: vi.fn() }));

it('shows a new key until the user has saved it', async () => {
	const sent = answerWith(201, { token: 'b3k_secret', key: {} });
	render(KeyForm);
	await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'Sheet' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Create key' }));
	expect(await screen.findByText('b3k_secret')).toBeTruthy();
	expect(sent[0]?.body).toEqual({ name: 'Sheet', access: 'read', expires_in_days: 90 });
	await fireEvent.click(screen.getByRole('button', { name: 'I have saved it' }));
	expect(screen.queryByText('b3k_secret')).toBeNull();
});

it('explains a wrong current password', async () => {
	const sent = answerWith(403, problem(403, 'WRONG_PASSWORD'));
	render(PasswordForm);
	await fireEvent.input(screen.getByLabelText('Current password'), { target: { value: 'x' } });
	await fireEvent.input(screen.getByLabelText(/New password/), {
		target: { value: 'another horse battery' }
	});
	await fireEvent.click(screen.getByRole('button', { name: 'Change password' }));
	expect((await screen.findByRole('alert')).textContent).toBe('The current password is wrong.');
	expect(sent[0]).toMatchObject({
		method: 'PUT',
		body: { current_password: 'x', new_password: 'another horse battery' }
	});
});

it('asks before it removes something', async () => {
	const onconfirm = vi.fn();
	render(Confirm, { label: 'Remove', question: 'All data goes.', confirm: 'Remove member', onconfirm });
	await fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
	expect(onconfirm).not.toHaveBeenCalled();
	await fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
	await fireEvent.click(screen.getByRole('button', { name: 'Remove member' }));
	expect(onconfirm).toHaveBeenCalledOnce();
});
