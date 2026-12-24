import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { answerWith, problem } from '#lib/testing.ts';
import Page from './+page.svelte';

const navigation = vi.hoisted(() => ({ invalidate: vi.fn(), invalidateAll: vi.fn() }));
vi.mock('$app/navigation', () => navigation);
beforeEach(() => {
	navigation.invalidate.mockReset();
	navigation.invalidateAll.mockReset();
});

const rule: Schemas['AlertRule'] = {
	bullish: true,
	bearish: false,
	tickers: ['PETR4'],
	on_confirm: true,
	telegram: true,
	watch_levels: true,
	watch_setups: false,
	watch_ideas: true,
	journal: false,
	updated_at: '2026-12-22T21:00:00Z'
};
const inbox: Schemas['NotificationInbox'] = {
	unread: 1,
	items: [
		{
			id: 'n1',
			uri: 'urn:b3lab:notification:n1',
			kind: 'confirmed',
			ticker: 'PETR4',
			setup: 'rsi_early_breakout',
			direction: 'bullish',
			date: '2026-12-18',
			level: 40,
			confirmed_on: '2026-12-21',
			created_at: '2026-12-21T21:00:00Z'
		}
	]
};

function show(
	rule?: Schemas['AlertRule'],
	telegram: Schemas['TelegramStatus'] = { available: true, linked: false }
) {
	render(Page, { props: { data: { rule, telegram, inbox } } as never });
}

it('starts from the stored rule and sends the tickers in capitals', async () => {
	const sent = answerWith(200, rule);
	show(rule);
	expect((screen.getByLabelText('Breakouts down') as HTMLInputElement).checked).toBe(false);
	await fireEvent.input(screen.getByLabelText('Only these shares'), { target: { value: 'petr4 vale3' } });
	await fireEvent.click(screen.getByRole('button', { name: 'Save the alerts' }));
	await waitFor(() => expect(sent.length).toBe(1));
	expect(sent[0]).toMatchObject({
		method: 'PUT',
		path: '/api/v1/alerts/rules',
		body: {
			bullish: true,
			bearish: false,
			tickers: ['PETR4', 'VALE3'],
			on_confirm: true,
			telegram: true,
			watch_levels: true,
			watch_setups: false,
			watch_ideas: true,
			journal: false
		}
	});
	await screen.findByText('Alerts saved.');
});

it('refuses what is not a share and a rule that asks for nothing', async () => {
	show();
	await fireEvent.input(screen.getByLabelText('Only these shares'), { target: { value: 'PETR4 nope' } });
	expect(screen.getByText('These are not shares: NOPE')).toBeTruthy();
	expect((screen.getByRole('button', { name: 'Save the alerts' }) as HTMLButtonElement).disabled).toBe(true);
	await fireEvent.input(screen.getByLabelText('Only these shares'), { target: { value: '' } });
	for (const label of [
		'Breakouts up',
		'Breakouts down',
		'When a share reaches my price to buy or to sell',
		'Every setup of a share I watch',
		'A new idea of options on a share I watch',
		'The stop, target and point to manage of my open trades, rolls due and steps of a mesh'
	]) {
		await fireEvent.click(screen.getByLabelText(label));
	}
	expect(screen.getByText('Choose at least one thing to hear about.')).toBeTruthy();
	expect((screen.getByRole('button', { name: 'Save the alerts' }) as HTMLButtonElement).disabled).toBe(true);
});

it('shows the link to the bot only for t.me', async () => {
	answerWith(201, { url: 'https://t.me/b3core_bot?start=abc', expires_at: '2026-12-22T21:15:00Z' });
	show(rule);
	await fireEvent.click(screen.getByRole('button', { name: 'Link a Telegram chat' }));
	const link = await screen.findByRole('link', { name: 'Open the bot and press Start' });
	expect(link.getAttribute('href')).toBe('https://t.me/b3core_bot?start=abc');
	expect(link.getAttribute('rel')).toBe('noopener noreferrer');
});

it('ignores a link to anywhere else', async () => {
	answerWith(201, { url: 'javascript:alert(1)', expires_at: '2026-12-22T21:15:00Z' });
	show(rule);
	await fireEvent.click(screen.getByRole('button', { name: 'Link a Telegram chat' }));
	await waitFor(() =>
		expect(screen.queryByRole('link', { name: 'Open the bot and press Start' })).toBeNull()
	);
});

it('says when the platform has no bot', async () => {
	answerWith(409, problem(409, 'TELEGRAM_NOT_CONFIGURED'));
	show(rule, { available: false, linked: false });
	expect(screen.getByText(/has no Telegram bot yet/)).toBeTruthy();
	expect((screen.getByLabelText('Send to Telegram too') as HTMLInputElement).disabled).toBe(true);
});

it('tells the notification in words and marks all read', async () => {
	const sent = answerWith(200, { count: 1 });
	show(rule, { available: true, linked: true });
	expect(
		screen.getByRole('link', {
			name: /PETR4 confirmed the Early RSI breakout, breakout up of Dec 18, 2026 on Dec 21, 2026/
		})
	).toBeTruthy();
	await fireEvent.click(screen.getByRole('button', { name: 'Mark all read' }));
	await waitFor(() => expect(navigation.invalidate).toHaveBeenCalledWith('app:notifications'));
	expect(sent[0]).toMatchObject({ method: 'POST', path: '/api/v1/notifications/read' });
});
