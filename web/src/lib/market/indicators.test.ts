import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import {
	bollinger,
	directional,
	exponentialAverage,
	macd,
	onBalanceVolume,
	relativeStrength,
	stochastic,
	volumeAverage
} from './indicators.ts';
import { movingAverage } from './series.ts';

// The same series and values as domain/chart/chart_test.go, so that the page
// draws what the server reads.
function bars(n: number, close: (i: number) => number, volume: (i: number) => number = () => 0) {
	const out: Schemas['Bar'][] = [];
	let previous = close(0);
	for (let i = 0; i < n; i++) {
		const c = close(i);
		const date = new Date(Date.UTC(2026, 0, 1 + i)).toISOString().slice(0, 10);
		out.push({
			date,
			open: previous,
			high: Math.max(previous, c) + 0.3,
			low: Math.min(previous, c) - 0.3,
			close: c,
			average: c,
			trades: 1,
			quantity: 1,
			volume: volume(i)
		});
		previous = c;
	}
	return out;
}

const last = (points: { value: number }[]) => points[points.length - 1]?.value;
const line = bars(250, (i) => 100 + i);

describe('indicators of a straight line', () => {
	it('averages', () => {
		expect(last(movingAverage(line, 20))).toBeCloseTo(339.5, 2);
		// An exponential average of a straight line lags it by (n-1)/2 sessions.
		expect(last(exponentialAverage(line, 9))).toBeCloseTo(345, 2);
		expect(last(exponentialAverage(line, 21))).toBeCloseTo(339, 2);
		expect(exponentialAverage(line, 9)[0]).toEqual({ time: line[8]?.date, value: 104 });
	});

	it('bands', () => {
		const bands = bollinger(line);
		expect(last(bands.upper)).toBeCloseTo(339.5 + 2 * Math.sqrt(33.25), 2);
		expect(last(bands.lower)).toBeCloseTo(339.5 - 2 * Math.sqrt(33.25), 2);
	});

	it('momentum', () => {
		expect(last(relativeStrength(line))).toBeCloseTo(100, 2);
		const m = macd(line);
		expect(last(m.line)).toBeCloseTo(7, 2);
		expect(last(m.signal)).toBeCloseTo(7, 2);
		expect(last(m.histogram)).toBeCloseTo(0, 2);
		const s = stochastic(line);
		expect(last(s.k)).toBeCloseTo((100 * 14.3) / 14.6, 2);
		expect(last(s.d)).toBeCloseTo((100 * 14.3) / 14.6, 2);
	});

	it('trend strength', () => {
		const d = directional(line);
		expect(last(d.adx)).toBeCloseTo(100, 2);
		expect(last(d.atr)).toBeCloseTo(1.6, 2);
		expect(last(d.minus)).toBeCloseTo(0, 2);
	});
});

describe('reference values', () => {
	it('matches the RSI example of StockCharts', () => {
		const closes = [
			44.3389, 44.0902, 44.1497, 43.6124, 44.3278, 44.8264, 45.0955, 45.4245, 45.8433, 46.0826, 45.8931,
			46.0328, 45.614, 46.282, 46.282, 46.0028
		];
		expect(last(relativeStrength(bars(15, (i) => closes[i] ?? NaN)))).toBeCloseTo(70.53, 2);
		expect(last(relativeStrength(bars(16, (i) => closes[i] ?? NaN)))).toBeCloseTo(66.32, 2);
	});

	it('adds the volume of rises and takes away that of falls', () => {
		const closes = [10, 11, 10.5, 10.5, 12];
		const series = bars(
			25,
			(i) => closes[Math.max(0, i - 20)] ?? NaN,
			(i) => (i >= 20 ? 100 * (i - 19) : 100)
		);
		expect(last(onBalanceVolume(series))).toBe(400);
		expect(last(volumeAverage(series))).toBe((15 * 100 + 100 + 200 + 300 + 400 + 500) / 20);
	});

	it('leaves out what a short history cannot give', () => {
		const short = bars(10, () => 10);
		expect(exponentialAverage(short, 21)).toEqual([]);
		expect(macd(short).line).toEqual([]);
		expect(directional(short).adx).toEqual([]);
		expect(relativeStrength(short)).toEqual([]);
	});
});
