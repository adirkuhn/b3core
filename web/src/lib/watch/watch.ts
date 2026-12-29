/** Reads a price typed with a comma or a point. Empty is none; anything else is NaN. */
export function parsePrice(text: string): number | undefined {
	const trimmed = text.trim();
	if (trimmed === '') return undefined;
	if (!/^\d+([.,]\d+)?$/.test(trimmed)) return NaN;
	return Number(trimmed.replace(',', '.'));
}

export type Side = 'credit' | 'debit';

/** The net price the API keeps: money received is negative. */
export const toTarget = (value: number, side: Side) => (side === 'credit' ? -value : value);

export function fromTarget(target: number): { value: number; side: Side } {
	return target < 0 ? { value: -target, side: 'credit' } : { value: target, side: 'debit' };
}

/** An idea reaches an entry when it costs no more. */
export const reached = (entry: { target: number; idea?: { cost: number } }) =>
	entry.idea !== undefined && entry.idea.cost <= entry.target;

/** How far a close is from a level, as a share of the level. */
export const distance = (close: number, level: number | undefined) =>
	level === undefined || level <= 0 ? undefined : close / level - 1;

const saoPaulo = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/Sao_Paulo' });

/** The last bar from MetaTrader 5 of the day of now in São Paulo, if any. */
export function liveBar<T extends { at: string }>(bars: T[], now: Date): T | undefined {
	const last = bars.at(-1);
	if (!last) return undefined;
	return saoPaulo.format(new Date(last.at)) === saoPaulo.format(now) ? last : undefined;
}

/** A price of the session: the last bar of MetaTrader 5 or a quote of Profit. */
export interface Live {
	price: number;
	at: string;
	source: 'mt5' | 'profit';
}

/** How long a quote of Profit counts, as the check of the server does. */
const freshFor = 15 * 60 * 1000;

/**
 * A quote of Profit counts for 15 minutes, or until the time the server says
 * it is fresh for, and only on its day in São Paulo.
 */
export function isFresh(quotedAt: string, now: Date, freshUntil?: string): boolean {
	const at = new Date(quotedAt);
	const until = freshUntil ? new Date(freshUntil).getTime() : at.getTime() + freshFor;
	return now.getTime() <= until && saoPaulo.format(at) === saoPaulo.format(now);
}

/**
 * The price of the session to show: the quote of Profit while it is fresh,
 * else the last bar of MetaTrader 5 of the day, if any.
 */
export function liveOf(
	bars: { at: string; close: number }[] | undefined,
	quote: { last: number | null; quoted_at: string; fresh_until?: string } | undefined,
	now: Date
): Live | undefined {
	if (quote && quote.last !== null && isFresh(quote.quoted_at, now, quote.fresh_until)) {
		return { price: quote.last, at: quote.quoted_at, source: 'profit' };
	}
	const bar = liveBar(bars ?? [], now);
	return bar ? { price: bar.close, at: bar.at, source: 'mt5' } : undefined;
}
