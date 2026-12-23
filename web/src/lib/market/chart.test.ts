import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import {
	candlesOf,
	levelsFor,
	nearestLevels,
	nearPrices,
	patternMarks,
	setupMarks,
	rsiLines,
	placeLabels,
	visibleBars
} from './chart.ts';
import { barTime } from './series.ts';

const zone = (low: number, high: number, strength = 2): Schemas['Zone'] => ({
	low,
	high,
	strength,
	touches: []
});

function horizon(name: Schemas['Horizon'], zones: Schemas['Zone'][], support?: number, resistance?: number) {
	return {
		horizon: name,
		interval: name === 'long' ? 'week' : 'day',
		trend: 'down',
		average: { name: 'ema21', value: 41 },
		pivots: [],
		zones,
		support: zones.find((z) => z.low === support),
		resistance: zones.find((z) => z.low === resistance),
		patterns: []
	} satisfies Schemas['HorizonAnalysis'];
}

// Zones close to those of PETR4: the short and medium supports meet near 40.5.
const horizons = [
	horizon('short', [zone(40.3, 40.5), zone(42.6, 43.2), zone(44.8, 44.9)], 40.3, 42.6),
	horizon('medium', [zone(30, 31), zone(40.5, 40.7), zone(47, 47.5), zone(60, 61)], 40.5, 47)
];

describe('levels', () => {
	it('shows the nearest support and resistance of each horizon, and joins the shared ones', () => {
		const got = levelsFor(horizons, 'all', 40.69);
		expect(got.map((l) => [l.kind, l.horizons, l.shared])).toEqual([
			['resistance', ['medium'], false],
			['resistance', ['short'], false],
			['support', ['short', 'medium'], true]
		]);
		expect(got[2]?.low).toBe(40.3);
		expect(got[2]?.high).toBe(40.7);
	});

	it('shows the zones of one horizon near the price, at most six', () => {
		const got = levelsFor(horizons, 'medium', 40.69);
		// 30 to 31 and 60 to 61 are more than 20% away.
		expect(got.map((l) => l.low)).toEqual([47, 40.5]);
		expect(got.every((l) => l.horizons[0] === 'medium' && !l.shared)).toBe(true);
		const many = [
			horizon(
				'short',
				Array.from({ length: 10 }, (_, i) => zone(40 + i * 0.4, 40.1 + i * 0.4))
			)
		];
		expect(levelsFor(many, 'short', 41)).toHaveLength(6);
	});

	it('shows nothing for a horizon without history', () => {
		expect(levelsFor(horizons, 'long', 40.69)).toEqual([]);
	});
});

describe('nearest levels', () => {
	it('are the first ones under and over the price', () => {
		const { support, resistance } = nearestLevels(horizons, 40.69);
		expect([support?.price, support?.horizons]).toEqual([40.5, ['short', 'medium']]);
		expect([resistance?.low, resistance?.horizons]).toEqual([42.6, ['short']]);
		expect(nearestLevels([], 40.69)).toEqual({ support: undefined, resistance: undefined });
	});
});

describe('labels', () => {
	it('stays inside the chart, pushing the ones above up', () => {
		expect(placeLabels([{ y: 180 }, { y: 190 }, { y: 20 }], 26, 200).map((l) => l.ly)).toEqual([
			20, 174, 200
		]);
	});

	it('pushes apart labels that would touch, in order from the top', () => {
		expect(placeLabels([{ y: 100 }, { y: 50 }, { y: 60 }, { y: 200 }], 26).map((l) => l.ly)).toEqual([
			50, 76, 102, 200
		]);
	});
});

describe('chart range', () => {
	it('counts the bars of a period', () => {
		expect(visibleBars('1Y', 'day')).toBe(252);
		expect(visibleBars('2Y', 'week')).toBe(101);
		expect(visibleBars('6M', 'month')).toBe(6);
	});
});

describe('candles of minutes', () => {
	const bar = (date: string, clock?: string) =>
		({ date, ...(clock ? { time: `${date}T${clock}:00-03:00` } : {}) }) as Schemas['Bar'];

	it('counts the candles of the last sessions', () => {
		const bars = [bar('2026-12-16', '10:00'), bar('2026-12-17', '10:00'), bar('2026-12-17', '14:00')];
		bars.push(bar('2026-12-18', '10:00'));
		expect(candlesOf(bars, '1D')).toBe(1);
		expect(candlesOf(bars.slice(0, 3), '1D')).toBe(2);
		expect(candlesOf(bars, '5D')).toBe(4);
		expect(candlesOf(bars, 'max')).toBe(4);
		expect(candlesOf([], '5D')).toBe(0);
	});

	it('places them at their time in São Paulo, whatever the zone of the reader', () => {
		expect(barTime(bar('2026-12-18', '10:05'))).toBe(Date.UTC(2026, 11, 18, 10, 5) / 1000);
		expect(barTime(bar('2026-12-18'))).toBe('2026-12-18');
	});

	it('keeps only levels near the candles, so that these stay readable', () => {
		const bars = [
			{ low: 40, high: 41 },
			{ low: 39, high: 40.5 }
		] as Schemas['Bar'][];
		expect(nearPrices([30, 38.1, 40, 41.9, 50], bars)).toEqual([38.1, 40, 41.9]);
		expect(nearPrices([30], [])).toEqual([]);
	});
});

describe('pattern marks', () => {
	it('names the last patterns and abbreviates the others', () => {
		const patterns: Schemas['Pattern'][] = [
			{ date: '2026-08-19', candle: 'shooting_star' },
			{ date: '2026-09-22', candle: 'bullish_engulfing' },
			{ date: '2026-11-24', candle: 'inverted_hammer' },
			{ date: '2026-12-07', candle: 'doji' }
		];
		const got = patternMarks(patterns, 2);
		expect(got.map((m) => [m.text, m.bias])).toEqual([
			['SS', 'bearish'],
			['BE', 'bullish'],
			['Inverted hammer', 'bullish'],
			['Doji', undefined]
		]);
	});
});

describe('setupMarks', () => {
	it('marks a turn up below the bar and a turn down above it', () => {
		const got = setupMarks([
			{ name: 'bollinger_reentry', direction: 'bullish', date: '2026-12-01' },
			{ name: 'bollinger_reentry', direction: 'bearish', date: '2026-12-10' }
		]);
		expect(got.map((m) => [m.date, m.position, m.bias])).toEqual([
			['2026-12-01', 'belowBar', 'bullish'],
			['2026-12-10', 'aboveBar', 'bearish']
		]);
		expect(got.map((m) => m.text)).toEqual(['Bollinger ↑', 'Bollinger ↓']);
	});

	it('names the RSI setups and ticks those the price confirmed', () => {
		const got = setupMarks([
			{
				name: 'rsi_early_breakout',
				direction: 'bullish',
				date: '2026-12-01',
				level: 32,
				status: 'confirmed'
			},
			{ name: 'rsi_divergence', direction: 'bearish', date: '2026-12-10', level: 30, status: 'pending' }
		]);
		expect(got.map((m) => m.text)).toEqual(['RSI breakout ↑ ✓', 'RSI divergence ↓']);
	});
});

describe('rsiLines', () => {
	it('draws the line of each RSI setup shown, in its direction', () => {
		const got = rsiLines(
			[
				{ name: 'bollinger_reentry', direction: 'bullish', date: '2026-12-01' },
				{
					name: 'rsi_early_breakout',
					direction: 'bearish',
					date: '2026-12-10',
					rsi_line: { from: { date: '2026-11-01', value: 30 }, to: { date: '2026-12-10', value: 40 } }
				}
			],
			new Set(['2026-11-01', '2026-12-10'])
		);
		expect(got).toEqual([
			{
				bias: 'bearish',
				points: [
					{ time: '2026-11-01', value: 30 },
					{ time: '2026-12-10', value: 40 }
				]
			}
		]);
		expect(rsiLines(got.length ? [] : [], new Set())).toEqual([]);
	});
});
