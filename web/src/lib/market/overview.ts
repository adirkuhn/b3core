import type { Schemas } from '#lib/api/client.ts';

export type Range = { low: number; high: number };

/** The range of the day: of the delayed quote while it is fresh, else of the last session. */
export function dayRange(last: Schemas['Bar'], quote?: Pick<Schemas['DelayedQuote'], 'low' | 'high'>): Range {
	return quote ? { low: quote.low, high: quote.high } : { low: last.low, high: last.high };
}

/** The lowest and highest prices of the 52 weeks up to the last session. */
export function yearRange(bars: readonly Schemas['Bar'][]): Range | undefined {
	const last = bars.at(-1);
	if (!last) return undefined;
	const from = new Date(`${last.date}T00:00:00Z`);
	from.setUTCDate(from.getUTCDate() - 364);
	const since = from.toISOString().slice(0, 10);
	const year = bars.filter((b) => b.date >= since);
	return {
		low: Math.min(...year.map((b) => b.low)),
		high: Math.max(...year.map((b) => b.high))
	};
}

/** The average traded value of the last sessions. A provisional bar has no volume yet. */
export function averageVolume(bars: readonly Schemas['Bar'][], sessions: number): number | undefined {
	const official = bars.filter((b) => !b.provisional).slice(-sessions);
	if (!official.length) return undefined;
	return official.reduce((sum, b) => sum + b.volume, 0) / official.length;
}

/** Where a price sits in a range, from 0 at the low to 1 at the high. */
export function placeIn(range: Range, price: number): number {
	const width = range.high - range.low;
	if (width <= 0) return 0.5;
	return Math.min(1, Math.max(0, (price - range.low) / width));
}
