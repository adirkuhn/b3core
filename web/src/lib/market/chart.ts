import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { candleName } from './explain.ts';

export type HorizonChoice = Schemas['Horizon'] | 'all';
export type Period = '3M' | '6M' | '1Y' | '2Y';
export type Minutes = '5m' | '15m' | '30m' | '60m' | '120m' | '240m';
export type LongInterval = 'day' | 'week' | 'month';
export type Interval = LongInterval | Minutes;
export type ShortPeriod = '1D' | '5D' | '1M' | 'max';

export const minutes: Minutes[] = ['5m', '15m', '30m', '60m', '120m', '240m'];
export const isIntraday = (interval: Interval): interval is Minutes =>
	(minutes as Interval[]).includes(interval);

export type Level = {
	low: number;
	high: number;
	price: number;
	kind: 'support' | 'resistance';
	horizons: Schemas['Horizon'][];
	shared: boolean;
	strength: number;
};

/** Zones further than this share of the price are left out of a horizon. */
const reach = 0.2;
/** Levels of different horizons closer than this share of the price are one. */
const sharedGap = 0.01;
const mostLevels = 6;

const mid = (z: Schemas['Zone']) => (z.low + z.high) / 2;

function levelOf(z: Schemas['Zone'], horizon: Schemas['Horizon'], close: number): Level {
	const price = mid(z);
	return {
		low: z.low,
		high: z.high,
		price,
		kind: price <= close ? 'support' : 'resistance',
		horizons: [horizon],
		shared: false,
		strength: z.strength
	};
}

/**
 * The levels to draw, from the top down. All shows the nearest support and
 * resistance of each horizon and joins those that horizons share; one horizon
 * shows its zones nearest the price. Never more than six, so that they stay readable.
 */
export function levelsFor(
	horizons: Schemas['HorizonAnalysis'][],
	choice: HorizonChoice,
	close: number
): Level[] {
	let levels: Level[];
	if (choice === 'all') {
		levels = [];
		for (const h of horizons) {
			for (const z of [h.support, h.resistance]) {
				if (!z) continue;
				const level = levelOf(z, h.horizon, close);
				const near = levels.find(
					(l) => l.kind === level.kind && Math.abs(l.price - level.price) <= sharedGap * close
				);
				if (near) {
					near.low = Math.min(near.low, level.low);
					near.high = Math.max(near.high, level.high);
					near.price = (near.low + near.high) / 2;
					near.horizons.push(h.horizon);
					near.shared = true;
					near.strength += level.strength;
				} else {
					levels.push(level);
				}
			}
		}
	} else {
		const h = horizons.find((x) => x.horizon === choice);
		levels = (h?.zones ?? [])
			.filter((z) => Math.abs(mid(z) / close - 1) <= reach)
			.map((z) => levelOf(z, choice, close))
			.toSorted((a, b) => Math.abs(a.price - close) - Math.abs(b.price - close))
			.slice(0, mostLevels);
	}
	return levels.slice(0, mostLevels).toSorted((a, b) => b.price - a.price);
}

/** The first support under the price and the first resistance over it, of any horizon. */
export function nearestLevels(horizons: Schemas['HorizonAnalysis'][], close: number) {
	const levels = levelsFor(horizons, 'all', close);
	return {
		support: levels.find((l) => l.kind === 'support'),
		resistance: levels.findLast((l) => l.kind === 'resistance')
	};
}

/** Labels at the height of their line, moved apart where they would touch and kept above the end. */
export function placeLabels<T extends { y: number }>(
	items: T[],
	gap: number,
	end = Infinity
): (T & { ly: number })[] {
	const placed: (T & { ly: number })[] = [];
	for (const item of items.toSorted((a, b) => a.y - b.y)) {
		const above = placed.at(-1);
		placed.push({ ...item, ly: above && item.y - above.ly < gap ? above.ly + gap : item.y });
	}
	let limit = end;
	for (const item of placed.toReversed()) {
		item.ly = Math.min(item.ly, limit);
		limit = item.ly - gap;
	}
	return placed;
}

const sessions: Record<Period, number> = { '3M': 63, '6M': 126, '1Y': 252, '2Y': 504 };
const perBar: Record<LongInterval, number> = { day: 1, week: 5, month: 21 };

/** How many bars of an interval cover a period. */
export const visibleBars = (period: Period, interval: LongInterval) =>
	Math.ceil(sessions[period] / perBar[interval]);

const shortSessions: Record<ShortPeriod, number> = { '1D': 1, '5D': 5, '1M': 21, max: Infinity };

/** How many candles of minutes the last sessions of a period have. */
export function candlesOf(bars: Schemas['Bar'][], period: ShortPeriod): number {
	const days = [...new Set(bars.map((b) => b.date))].slice(-shortSessions[period]);
	return bars.filter((b) => b.date >= (days[0] ?? '')).length;
}

/** The prices within half a height of the bars; further ones would flatten candles of minutes. */
export function nearPrices(prices: number[], bars: Schemas['Bar'][]): number[] {
	const low = Math.min(...bars.map((b) => b.low));
	const high = Math.max(...bars.map((b) => b.high));
	const room = (high - low) / 2;
	return prices.filter((p) => p >= low - room && p <= high + room);
}

const bullish = new Set<Schemas['Candle']>([
	'hammer',
	'inverted_hammer',
	'bullish_engulfing',
	'bullish_harami',
	'piercing_line',
	'morning_star',
	'three_white_soldiers',
	'bullish_marubozu'
]);
const bearish = new Set<Schemas['Candle']>([
	'hanging_man',
	'shooting_star',
	'bearish_engulfing',
	'bearish_harami',
	'dark_cloud_cover',
	'evening_star',
	'three_black_crows',
	'bearish_marubozu'
]);

export const biasOf = (c: Schemas['Candle']) =>
	bullish.has(c) ? ('bullish' as const) : bearish.has(c) ? ('bearish' as const) : undefined;

export type PatternMark = {
	date: string;
	text: string;
	name: string;
	bias: 'bullish' | 'bearish' | undefined;
};

export type SetupMark = {
	date: string;
	text: string;
	position: 'aboveBar' | 'belowBar';
	bias: Schemas['Setup']['direction'];
};

/** Marks for setups: a turn up below its bar and a turn down above it. */
export function setupMarks(setups: Schemas['Setup'][]): SetupMark[] {
	return setups.map((s) => ({
		date: s.date,
		text: `${t(`setup.mark.${s.name}`)} ${s.direction === 'bullish' ? '↑' : '↓'}${s.status === 'confirmed' ? ' ✓' : ''}`,
		position: s.direction === 'bullish' ? 'belowBar' : 'aboveBar',
		bias: s.direction
	}));
}

export type RSILine = { bias: Schemas['Setup']['direction']; points: { time: string; value: number }[] };

/** The lines of the RSI setups whose two ends are among the sessions shown, for the RSI pane. */
export function rsiLines(setups: Schemas['Setup'][], dates: Set<string>): RSILine[] {
	return setups.flatMap((s) =>
		s.rsi_line && dates.has(s.rsi_line.from.date) && dates.has(s.rsi_line.to.date)
			? [
					{
						bias: s.direction,
						points: [
							{ time: s.rsi_line.from.date, value: s.rsi_line.from.value },
							{ time: s.rsi_line.to.date, value: s.rsi_line.to.value }
						]
					}
				]
			: []
	);
}

/** Marks for candle patterns: the last ones by name, the others by initials, so that names never pile up. */
export function patternMarks(patterns: Schemas['Pattern'][], named = 3): PatternMark[] {
	return patterns.map((p, i) => {
		const name = candleName(p.candle);
		const initials = name
			.split(/\s+/)
			.map((w) => w.charAt(0).toUpperCase())
			.join('');
		return {
			date: p.date,
			name,
			text: i >= patterns.length - named ? name : initials,
			bias: biasOf(p.candle)
		};
	});
}
