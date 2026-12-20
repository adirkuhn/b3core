import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import RunForm from './RunForm.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

it('runs a job for a day', async () => {
	const sent = answerWith(202, { id: 'r1' });
	render(RunForm, { job: 'history' });
	await fireEvent.input(screen.getByLabelText('Day'), { target: { value: '2026-01-02' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Run' }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{ method: 'POST', path: '/api/v1/admin/jobs/history/runs', body: { date: '2026-01-02' } }
	]);
	expect(screen.getByRole('status').textContent).toContain('queued');
});

it('runs a job for today when no day is chosen', async () => {
	const sent = answerWith(202, { id: 'r1' });
	render(RunForm, { job: 'rates' });
	await fireEvent.click(screen.getByRole('button', { name: 'Run' }));
	await waitFor(() => expect(sent).toHaveLength(1));
	expect(sent[0]?.body).toEqual({});
});

it.each([
	[409, 'ALREADY_QUEUED', 'already'],
	[400, 'VALIDATION_FAILED', 'session']
])('explains %s %s', async (status, code, text) => {
	answerWith(status, problem(status, code));
	render(RunForm, { job: 'daily_prices' });
	await fireEvent.click(screen.getByRole('button', { name: 'Run' }));
	expect((await screen.findByRole('alert')).textContent).toContain(text);
});
