import type { Schemas } from '#lib/api/client.ts';
import { isFresh } from '#lib/watch/watch.ts';

export type Quote = Schemas['RealtimeQuote'];

/** How often the page reads the quotes again: as often as Profit sends them. */
export const pollEvery = 15_000;
const longest = 120_000;

/** The wait before the next read: longer after each failure in a row. */
export const nextDelay = (failures: number) => Math.min(pollEvery * 2 ** failures, longest);

/** The quotes of the last 15 minutes, by ticker. */
export function freshQuotes(items: Quote[], now: Date): Map<string, Quote> {
	return new Map(items.filter((q) => isFresh(q.quoted_at, now)).map((q) => [q.ticker, q]));
}

/** The tickers whose last, bid or ask changed between two reads. */
export function moved(before: Map<string, Quote>, after: Map<string, Quote>): Set<string> {
	const out = new Set<string>();
	for (const [ticker, q] of after) {
		const was = before.get(ticker);
		if (was && (was.last !== q.last || was.bid !== q.bid || was.ask !== q.ask)) out.add(ticker);
	}
	return out;
}

/** The prices a row of the chain shows: those of Profit where it sent them. */
export interface Cells {
	last: number;
	bid?: number;
	ask?: number;
	at?: string;
	live: boolean;
}

export function cellsOf(
	option: { close: number; bid?: number; ask?: number },
	quote: Quote | undefined
): Cells {
	if (!quote) return { last: option.close, bid: option.bid, ask: option.ask, live: false };
	return {
		last: quote.last ?? option.close,
		bid: quote.bid ?? option.bid,
		ask: quote.ask ?? option.ask,
		at: quote.quoted_at,
		live: true
	};
}
