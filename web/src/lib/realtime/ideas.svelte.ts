import type { Schemas } from '#lib/api/client.ts';
import { focusEvery, ideasEvery, livePoll } from './live';
import { poll } from './poll';

/** Tells the server, at once and every 30 seconds while shown, that a share is open. */
export function keepFocus(share: string, mark: (share: string) => Promise<unknown>): () => void {
	return poll(
		() => mark(share),
		() => {},
		{ now: true, every: focusEvery }
	);
}

/**
 * The ideas of a share at the prices of Profit: built at once and every
 * minute, and priced again at the book every 5 seconds in between. A failed
 * read keeps the ideas there were.
 */
export class LiveIdeasFeed {
	ideas = $state.raw<Schemas['LiveIdeas']>();

	constructor(
		private readonly build: (share: string) => Promise<Schemas['LiveIdeas']>,
		private readonly price: (share: string) => Promise<Schemas['LiveIdeas']>
	) {}

	/** Takes the ideas built by hand. */
	set(ideas: Schemas['LiveIdeas']) {
		this.ideas = ideas;
	}

	/** Starts both reads; the function returned stops them. */
	start(share: string): () => void {
		const keep = (got: Schemas['LiveIdeas']) => (this.ideas = got);
		const stops = [
			poll(() => this.build(share), keep, { now: true, every: ideasEvery }),
			poll(() => this.price(share), keep, { every: livePoll })
		];
		return () => stops.forEach((stop) => stop());
	}
}
