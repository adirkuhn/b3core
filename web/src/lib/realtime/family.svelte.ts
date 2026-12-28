import { SvelteMap, SvelteSet } from 'svelte/reactivity';
import { freshQuotes, moved, nextDelay, type Quote } from './live';

/**
 * The quotes of Profit of a share and its options, read again every 15
 * seconds while the tab is shown, and less often after failures.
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
		let timer: ReturnType<typeof setTimeout> | undefined;
		let failures = 0;
		let stopped = false;
		const schedule = (wait: number) => {
			clearTimeout(timer);
			if (!stopped && document.visibilityState === 'visible') timer = setTimeout(tick, wait);
		};
		const tick = async () => {
			try {
				this.replace((await this.read(share)) ?? [], true);
				failures = 0;
			} catch {
				failures++;
			}
			schedule(nextDelay(failures));
		};
		const shown = () => {
			if (document.visibilityState === 'visible') schedule(0);
			else clearTimeout(timer);
		};
		document.addEventListener('visibilitychange', shown);
		schedule(nextDelay(0));
		return () => {
			stopped = true;
			clearTimeout(timer);
			document.removeEventListener('visibilitychange', shown);
		};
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
