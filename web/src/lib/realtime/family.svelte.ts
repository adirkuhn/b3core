import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { freshQuotes, livePoll, moved, pollEvery, type Quote } from './live';
import { poll } from './poll';

/**
 * The quotes of Profit of a share and its options, read again every 5
 * seconds while the share is live and every 15 otherwise, while the tab is
 * shown, and less often after failures.
 */
export class LiveFamily {
	readonly quotes = new SvelteMap<string, Quote>();
	readonly moved = new SvelteSet<string>();

	constructor(
		private readonly read: (share: string) => Promise<Quote[] | undefined>,
		private readonly now: () => Date = () => new Date()
	) {}

	/** Takes the quotes the page loaded with. */
	seed(items: Quote[]) {
		this.replace(items, false);
	}

	/** Starts reading; the function returned stops it. */
	start(share: string): () => void {
		return poll(
			async () => (await this.read(share)) ?? [],
			(items) => this.replace(items, true),
			{ every: () => (this.get(share) ? livePoll : pollEvery) }
		);
	}

	private replace(items: Quote[], tell: boolean) {
		const next = freshQuotes(items, this.now());
		const changed = tell ? moved(this.quotes, next) : new Set<string>();
		this.quotes.clear();
		for (const [ticker, q] of next) this.quotes.set(ticker, q);
		this.moved.clear();
		for (const t of changed) this.moved.add(t);
	}

	/** The fresh quote of a ticker, if Profit sent it. */
	get(ticker: string): Quote | undefined {
		const q = this.quotes.get(ticker);
		return q && freshQuotes([q], this.now()).has(ticker) ? q : undefined;
	}
}
