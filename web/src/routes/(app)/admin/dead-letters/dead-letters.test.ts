import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import DeadLetter from './DeadLetter.svelte';

const invalidateAll = vi.hoisted(() => vi.fn());
vi.mock('$app/navigation', () => ({ invalidateAll }));
beforeEach(() => invalidateAll.mockReset());

const open = {
	id: 'd1',
	event_id: 'e1',
	event_type: 'tenancy.tenant.created',
	tenant_id: 't1',
	entity_uri: 'urn:b3lab:tenant:t1',
	source: 'consumer' as const,
	consumer: 'welcome',
	reason: '<img src=x onerror=alert(1)>',
	attempts: 5,
	status: 'open' as const,
	created_at: '2026-12-20T10:00:00Z'
};

it.each([
	['Retry', 'retry'],
	['Archive', 'archive']
])('%s resolves the dead letter', async (name, action) => {
	const sent = answerWith(204);
	render(DeadLetter, { letter: open });
	await fireEvent.click(screen.getByRole('button', { name }));
	await waitFor(() => expect(invalidateAll).toHaveBeenCalled());
	expect(sent).toEqual([
		{ method: 'POST', path: `/api/v1/admin/dead-letters/d1/${action}`, body: undefined }
	]);
});

it('shows the reason as text', () => {
	render(DeadLetter, { letter: open });
	expect(screen.getByText(open.reason)).toBeTruthy();
	expect(document.querySelector('img')).toBeNull();
});

it('offers no action once resolved', () => {
	render(DeadLetter, { letter: { ...open, status: 'archived', resolved_at: '2026-12-20T11:00:00Z' } });
	expect(screen.queryByRole('button')).toBeNull();
});

it('explains that somebody else was faster', async () => {
	answerWith(409, problem(409, 'ALREADY_RESOLVED'));
	render(DeadLetter, { letter: open });
	await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
	expect((await screen.findByRole('alert')).textContent).toContain('already');
});
