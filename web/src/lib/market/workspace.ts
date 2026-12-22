import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { formatPrice, formatShare } from '#lib/i18n/format.ts';
import type { MessageKey } from '#lib/i18n/messages.ts';
import { nearestLevels } from './chart.ts';
import { candleName } from './explain.ts';

export { formatChange } from '#lib/i18n/format.ts';

/** The orders of the asset list, with the key of their name. */
export const orders = [
	{ value: 'turnover', label: 'list.turnover' },
	{ value: 'gain', label: 'list.gain' },
	{ value: 'loss', label: 'list.loss' }
] as const satisfies { value: Schemas['AssetOrder']; label: MessageKey }[];

export type Order = (typeof orders)[number]['value'];

/** The kinds of asset the list can show. Indices have no options and stay out. */
export const kinds = [
	{ value: 'all', label: 'list.all' },
	{ value: 'stock', label: 'list.stock' },
	{ value: 'fund', label: 'list.fund' },
	{ value: 'bdr', label: 'list.bdr' }
] as const satisfies { value: Schemas['AssetKind'] | 'all'; label: MessageKey }[];

export type Kind = (typeof kinds)[number]['value'];

/** What the chart and the volatility say, in one or two plain sentences. */
export function summary(analysis: Schemas['Analysis']): string {
	const chart = analysis.chart;
	if (!chart) return t('decision.none');
	const { support, resistance } = nearestLevels(analysis.horizons, analysis.close);
	const place =
		support && resistance
			? 'page.sentence'
			: support
				? 'page.sentence_above'
				: resistance
					? 'page.sentence_under'
					: 'page.sentence_alone';
	let text = t(place, {
		regime: t(`regime.${chart.regime}`),
		support: support ? formatPrice(support.price) : '',
		resistance: resistance ? formatPrice(resistance.price) : ''
	});
	if (chart.candle)
		text += ` ${t('page.sentence_candle', { candle: candleName(chart.candle).toLowerCase() })}`;
	// The server reads the volatility, by the thresholds that also pick the ideas.
	const rank = analysis.volatility_rank;
	const cost = { cheap: 'page.cheap', fair: 'page.fair', rich: 'page.expensive' } as const;
	if (rank && analysis.iv_reading !== 'unknown') {
		text += ` ${t(cost[analysis.iv_reading], {
			rank: formatShare(rank.value),
			percentile: formatShare(rank.percentile),
			sessions: rank.sessions
		})}`;
	}
	return text;
}

export type StrikeInterest = { strike: number; calls: number; puts: number };

/** Open contracts per strike within a share of the price, highest strike first. */
export function strikeInterest(
	options: Schemas['OptionQuote'][],
	spot: number,
	within = 0.1
): StrikeInterest[] {
	const rows = new Map<number, StrikeInterest>();
	for (const o of options) {
		if (Math.abs(o.strike / spot - 1) > within) continue;
		const row = rows.get(o.strike) ?? { strike: o.strike, calls: 0, puts: 0 };
		row[o.kind === 'call' ? 'calls' : 'puts'] += o.open_interest ?? 0;
		rows.set(o.strike, row);
	}
	return [...rows.values()].sort((a, b) => b.strike - a.strike);
}

/** Points of a line through the closes, scaled to a box. */
export function sparkline(closes: number[], width: number, height: number): string {
	if (closes.length < 2) return '';
	const low = Math.min(...closes);
	const span = Math.max(...closes) - low;
	const step = width / (closes.length - 1);
	return closes
		.map((c, i) => `${round(i * step)},${round(span ? height - ((c - low) / span) * height : height / 2)}`)
		.join(' ');
}

const round = (n: number) => Math.round(n * 10) / 10;

/**
 * Orders search results: the ticker typed, then tickers that start with it, then
 * companies whose name contains it. The API orders them by ticker only.
 */
export function rankMatches(found: Schemas['Asset'][], query: string, limit = 8): Schemas['Asset'][] {
	const text = query.trim().toUpperCase();
	const rank = (a: Schemas['Asset']) => (a.ticker === text ? 0 : a.ticker.startsWith(text) ? 1 : 2);
	return found
		.map((asset, i) => ({ asset, i, rank: rank(asset) }))
		.sort((a, b) => a.rank - b.rank || a.i - b.i)
		.slice(0, limit)
		.map((r) => r.asset);
}

export type PlacedStrike = StrikeInterest & { y: number };

/**
 * Merges strikes drawn too close to read. A merged row adds the contracts and
 * stands at the strike that has most of them, so that every row is a real strike.
 */
export function mergeRows(rows: PlacedStrike[], gap: number): PlacedStrike[] {
	const merged: (PlacedStrike & { most: number })[] = [];
	for (const row of rows.toSorted((a, b) => a.y - b.y)) {
		const last = merged.at(-1);
		const size = row.calls + row.puts;
		if (!last || row.y - last.y >= gap) {
			merged.push({ ...row, most: size });
			continue;
		}
		last.calls += row.calls;
		last.puts += row.puts;
		// Rows come from the top, so a group only moves down and keeps its distance.
		if (size > last.most) Object.assign(last, { strike: row.strike, y: row.y, most: size });
	}
	return merged.map(({ most: _, ...row }) => row);
}

export type Headline = {
	price: number;
	/** The delayed quote stands in for a close that is outdated. */
	source: 'close' | 'quote';
	outdated: boolean;
	closeDay: string;
};

/** The main price of an asset: its last close, unless sessions are missing and a delayed quote is newer. */
export function headline(
	outdated: boolean,
	last: { date: string; close: number },
	quote: Schemas['DelayedQuote'] | undefined
): Headline {
	const useQuote = outdated && quote !== undefined;
	return {
		price: useQuote ? quote.price : last.close,
		source: useQuote ? 'quote' : 'close',
		outdated,
		closeDay: last.date
	};
}
