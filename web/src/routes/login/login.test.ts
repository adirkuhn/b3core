import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import Page from './+page.svelte';

const goto = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ goto }));
beforeEach(() => goto.mockReset());

async function logIn() {
	await fireEvent.input(screen.getByLabelText('Email'), { target: { value: 'ana@example.com' } });
	await fireEvent.input(screen.getByLabelText('Password'), { target: { value: 'secret words' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Log in' }));
}

it('logs in and opens the application', async () => {
	const sent = answerWith(201, { expires_at: '2027-01-01T00:00:00Z' });
	render(Page, { data: { errorCode: null } });
	await logIn();
	await waitFor(() => expect(goto).toHaveBeenCalledWith('/', { invalidateAll: true }));
	expect(sent).toEqual([
		{ method: 'POST', path: '/api/v1/session', body: { email: 'ana@example.com', password: 'secret words' } }
	]);
});

it('explains a refused login', async () => {
	answerWith(401, problem(401, 'INVALID_CREDENTIALS'));
	render(Page, { data: { errorCode: null } });
	await logIn();
	expect((await screen.findByRole('alert')).textContent).toContain('email or password');
	expect(goto).not.toHaveBeenCalled();
});

it('explains why Google sent the user back', () => {
	render(Page, { data: { errorCode: 'GOOGLE_NOT_LINKED' } });
	expect(screen.getByRole('alert').textContent).toContain('not linked');
	expect(screen.getByRole('link', { name: 'Log in with Google' }).getAttribute('href')).toBe(
		'/api/v1/google/start'
	);
});
