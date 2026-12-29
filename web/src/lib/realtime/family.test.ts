import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Quote } from './live';
import { LiveFamily } from './family.svelte';

const now = new Date('2026-12-28T15:00:30Z');
const quote = (bid: number): Quote => ({
	ticker: 'PETRA359',
	last: 7.75,
	bid,
	ask: 7.8,
	spread: 0.1,
	open: null,
	high: null,
	low: null,
	previous_close: null,
	trades: null,
	volume: null,
	traded_at: null,
	quoted_at: '2026-12-28T15:00:00Z',
	fresh_until: '2026-12-28T15:15:00Z'
});

let visibility: DocumentVisibilityState = 'visible';
beforeEach(() => {
	vi.useFakeTimers();
	visibility = 'visible';
	vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility);
});
afterEach(() => vi.useRealTimers());

function hide(state: DocumentVisibilityState) {
	visibility = state;
	document.dispatchEvent(new Event('visibilitychange'));
}

describe('LiveFamily', () => {
	it('reads every 15 seconds and tells what moved', async () => {
		const read = vi
			.fn()
			.mockResolvedValueOnce([quote(7.7)])
			.mockResolvedValueOnce([quote(7.72)]);
		const family = new LiveFamily(read, () => now);
		family.seed([quote(7.6)]);
		const stop = family.start('PETR4');
		expect(read).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(15_000);
		expect(read).toHaveBeenCalledWith('PETR4');
		expect(family.quotes.get('PETRA359')?.bid).toBe(7.7);
		expect([...family.moved]).toEqual(['PETRA359']);
		stop();
		await vi.advanceTimersByTimeAsync(60_000);
		expect(read).toHaveBeenCalledTimes(1);
	});

	it('reads every 5 seconds while the share is live', async () => {
		const share = { ...quote(0), ticker: 'PETR4', bid: null, last: 41 };
		const read = vi.fn().mockResolvedValue([share]);
		const family = new LiveFamily(read, () => now);
		family.seed([share]);
		const stop = family.start('PETR4');
		await vi.advanceTimersByTimeAsync(5_000);
		await vi.advanceTimersByTimeAsync(5_000);
		expect(read).toHaveBeenCalledTimes(2);
		stop();
	});

	it('reads nothing while the tab is hidden, and at once when it shows again', async () => {
		const read = vi.fn().mockResolvedValue([quote(7.7)]);
		const stop = new LiveFamily(read, () => now).start('PETR4');
		hide('hidden');
		await vi.advanceTimersByTimeAsync(120_000);
		expect(read).not.toHaveBeenCalled();
		hide('visible');
		await vi.advanceTimersByTimeAsync(0);
		expect(read).toHaveBeenCalledTimes(1);
		stop();
	});

	it('waits longer after a failure and keeps what it had', async () => {
		const read = vi
			.fn()
			.mockRejectedValueOnce(new Error('busy'))
			.mockResolvedValue([quote(7.7)]);
		const family = new LiveFamily(read, () => now);
		family.seed([quote(7.6)]);
		const stop = family.start('PETR4');
		await vi.advanceTimersByTimeAsync(15_000);
		expect(family.quotes.get('PETRA359')?.bid).toBe(7.6);
		await vi.advanceTimersByTimeAsync(29_000);
		expect(read).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1_000);
		expect(read).toHaveBeenCalledTimes(2);
		stop();
	});
});
