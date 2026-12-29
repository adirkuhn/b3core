import type { Schemas } from '#lib/api/client.ts';
import { isFresh } from '#lib/watch/watch.ts';

export type Quote = Schemas['RealtimeQuote'];

/** How often the page reads again without the live quotes of Profit. */
export const pollEvery = 15_000;
/** How often it reads again while Profit sends the share open, in focus. */
export const livePoll = 5_000;
/** How often the page tells the server that the share is open. */
export const focusEvery = 30_000;
/** How often the ideas are built again while the share is live. */
export const ideasEvery = 60_000;
const longest = 120_000;

/** The wait before the next read: longer after each failure in a row. */
export const nextDelay = (failures: number, every = pollEvery) => Math.min(every * 2 ** failures, longest);

/** The quotes still fresh, by ticker. */
export function freshQuotes(items: Quote[], now: Date): Map<string, Quote> {
	return new Map(items.filter((q) => isFresh(q.quoted_at, now, q.fresh_until)).map((q) => [q.ticker, q]));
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

/** The candle of today from Profit, drawn as not closed. */
export interface LiveCandle {
	date: string;
	open: number;
	high: number;
	low: number;
	close: number;
}

const saoPauloDay = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Sao_Paulo' });

/**
 * The session of today from the quote of Profit, while it is fresh and the
 * official bar of today has not come; it replaces a provisional one.
 */
export function liveCandle(
	daily: { date: string; provisional?: true }[],
	quote: Quote | undefined,
	now: Date
): LiveCandle | undefined {
	if (!quote || !isFresh(quote.quoted_at, now, quote.fresh_until)) return undefined;
	const { open, high, low, last } = quote;
	if (open === null || high === null || low === null || last === null) return undefined;
	const date = saoPauloDay.format(now);
	const official = daily.filter((b) => !b.provisional).at(-1);
	if (official && official.date >= date) return undefined;
	return { date, open, high: Math.max(high, last, open), low: Math.min(low, last, open), close: last };
}

/** A median spread over this share of the mid makes an option hard to trade. */
export const illiquidSpread = 0.1;

export const illiquid = (stat: Schemas['SpreadStat'] | undefined) =>
	stat?.median !== undefined && stat.median > illiquidSpread;

/**
 * An idea at the prices of Profit in the shape of a saved one, for its card:
 * it is not saved, so its id only names it in the page.
 */
export function liveCard(idea: Schemas['LiveIdea'], i: number, quotedAt: string): Schemas['Suggestion'] {
	const { priced: _priced, ...rest } = idea;
	return { ...rest, id: `live-${i}`, uri: '', status: 'open', created_at: quotedAt };
}
