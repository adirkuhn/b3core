import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { keepFocus, LiveIdeasFeed } from './ideas.svelte';

let visibility: DocumentVisibilityState = 'visible';
beforeEach(() => {
	vi.useFakeTimers();
	visibility = 'visible';
	vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility);
});
afterEach(() => vi.useRealTimers());

const ideas = (spot: number) => ({ spot }) as Schemas['LiveIdeas'];

it('marks the share in focus at once and every 30 seconds', async () => {
	const mark = vi.fn().mockResolvedValue(undefined);
	const stop = keepFocus('BOVA11', mark);
	await vi.advanceTimersByTimeAsync(0);
	await vi.advanceTimersByTimeAsync(30_000);
	expect(mark).toHaveBeenCalledTimes(2);
	expect(mark).toHaveBeenCalledWith('BOVA11');
	stop();
	await vi.advanceTimersByTimeAsync(60_000);
	expect(mark).toHaveBeenCalledTimes(2);
});

it('builds the ideas at once and every minute, and prices them again every 5 seconds', async () => {
	const build = vi.fn().mockResolvedValueOnce(ideas(150)).mockResolvedValue(ideas(152));
	const price = vi.fn().mockResolvedValue(ideas(151));
	const feed = new LiveIdeasFeed(build, price);
	const stop = feed.start('BOVA11');
	await vi.advanceTimersByTimeAsync(0);
	expect(feed.ideas?.spot).toBe(150);
	await vi.advanceTimersByTimeAsync(5_000);
	expect(price).toHaveBeenCalledWith('BOVA11');
	expect(feed.ideas?.spot).toBe(151);
	await vi.advanceTimersByTimeAsync(55_000);
	expect(build).toHaveBeenCalledTimes(2);
	stop();
	await vi.advanceTimersByTimeAsync(120_000);
	expect(build).toHaveBeenCalledTimes(2);
});

it('keeps the ideas it had when a read fails', async () => {
	const build = vi.fn().mockResolvedValue(ideas(150));
	const price = vi.fn().mockRejectedValue(new Error('NO_LIVE_IDEAS'));
	const feed = new LiveIdeasFeed(build, price);
	const stop = feed.start('BOVA11');
	await vi.advanceTimersByTimeAsync(5_000);
	expect(feed.ideas?.spot).toBe(150);
	stop();
});
