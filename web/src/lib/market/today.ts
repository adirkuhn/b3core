import type { Schemas } from '#lib/api/client.ts';

/** The quote while it says more than the last close, that is until the close of its day is imported. */
export function freshQuote(
	quote: Schemas['DelayedQuote'] | undefined,
	lastClose: string
): Schemas['DelayedQuote'] | undefined {
	if (!quote) return undefined;
	const day = new Date(quote.fetched_at).toLocaleDateString('en-CA', { timeZone: 'America/Sao_Paulo' });
	return day > lastClose ? quote : undefined;
}

/** A resolved CSS colour at half strength, for candles that are not final. */
export const faded = (color: string) => color.replace(/^rgb\((.+)\)$/, 'rgba($1, 0.5)');

export type Distance = { name: string; price: number; change: number };

/** How far the price has to move to each level. */
export const distances = (from: number, levels: { name: string; price: number | undefined }[]): Distance[] =>
	levels.flatMap(({ name, price }) =>
		price === undefined ? [] : [{ name, price, change: price / from - 1 }]
	);
