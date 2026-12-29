import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { poll } from './poll';

let visibility: DocumentVisibilityState = 'visible';
beforeEach(() => {
	vi.useFakeTimers();
	visibility = 'visible';
	vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility);
});
afterEach(() => vi.useRealTimers());

it('reads at once when asked, then every 15 seconds, and hands each answer on', async () => {
	const read = vi.fn().mockResolvedValue(1);
	const got: number[] = [];
	const stop = poll(read, (n: number) => got.push(n), { now: true });
	await vi.advanceTimersByTimeAsync(0);
	await vi.advanceTimersByTimeAsync(15_000);
	expect(got).toEqual([1, 1]);
	stop();
	await vi.advanceTimersByTimeAsync(60_000);
	expect(read).toHaveBeenCalledTimes(2);
});

it('reads at the pace asked', async () => {
	const read = vi.fn().mockResolvedValue(1);
	let every = 5_000;
	const stop = poll(read, () => {}, { every: () => every });
	await vi.advanceTimersByTimeAsync(5_000);
	// The pace is read when the next read is planned.
	every = 30_000;
	await vi.advanceTimersByTimeAsync(5_000);
	expect(read).toHaveBeenCalledTimes(2);
	await vi.advanceTimersByTimeAsync(25_000);
	expect(read).toHaveBeenCalledTimes(2);
	await vi.advanceTimersByTimeAsync(5_000);
	expect(read).toHaveBeenCalledTimes(3);
	stop();
});

it('stops while the tab is hidden', async () => {
	const read = vi.fn().mockResolvedValue(1);
	const stop = poll(read, () => {});
	visibility = 'hidden';
	document.dispatchEvent(new Event('visibilitychange'));
	await vi.advanceTimersByTimeAsync(60_000);
	expect(read).not.toHaveBeenCalled();
	stop();
});
