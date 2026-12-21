import type { Schemas } from '#lib/api/client.ts';
import { barTime, movingAverage, type Point } from './series.ts';

// The page draws the series; the server reads their last values with the same
// definitions (domain/chart/indicators.go). Both test the same reference values.

type Bar = Schemas['Bar'];

/** Wilder's period of the RSI, ATR and ADX. */
const period = 14;

/** The exponential average of values from the n-th on, started at their simple average. */
function emaOf(values: number[], n: number): number[] {
	if (values.length < n) return [];
	let value = values.slice(0, n).reduce((sum, v) => sum + v, 0) / n;
	const out = [value];
	const k = 2 / (n + 1);
	for (const v of values.slice(n)) {
		value += k * (v - value);
		out.push(value);
	}
	return out;
}

/** Dates the last values with the last sessions. */
function dated(bars: Bar[], values: number[]): Point[] {
	return bars
		.slice(bars.length - values.length)
		.map((bar, i) => ({ time: barTime(bar), value: values[i] ?? NaN }));
}

/** Each session with the one before it, from the second session on. */
function pairs(bars: Bar[]): [Bar, Bar, number][] {
	return bars.slice(1).map((bar, k) => [bars[k] as Bar, bar, k + 1]);
}

export function exponentialAverage(bars: Bar[], n: number): Point[] {
	return dated(
		bars,
		emaOf(
			bars.map((b) => b.close),
			n
		)
	);
}

/** Bands 2 standard deviations around the 20-session average. */
export function bollinger(bars: Bar[], n = 20, width = 2) {
	const upper: Point[] = [];
	const lower: Point[] = [];
	for (const [k, mid] of movingAverage(bars, n).entries()) {
		const window = bars.slice(k, k + n);
		const deviation = Math.sqrt(window.reduce((sum, b) => sum + (b.close - mid.value) ** 2, 0) / n);
		upper.push({ time: mid.time, value: mid.value + width * deviation });
		lower.push({ time: mid.time, value: mid.value - width * deviation });
	}
	return { upper, lower };
}

const smooth = (average: number, next: number) => (average * (period - 1) + next) / period;

/** Wilder's RSI, from the 15th session on. */
export function relativeStrength(bars: Bar[]): Point[] {
	const out: Point[] = [];
	let gain = 0;
	let loss = 0;
	for (const [previous, bar, i] of pairs(bars)) {
		const change = bar.close - previous.close;
		const up = Math.max(change, 0);
		const down = Math.max(-change, 0);
		if (i <= period) {
			gain += up / period;
			loss += down / period;
		} else {
			gain = smooth(gain, up);
			loss = smooth(loss, down);
		}
		if (i >= period) {
			out.push({ time: barTime(bar), value: gain + loss === 0 ? 50 : (100 * gain) / (gain + loss) });
		}
	}
	return out;
}

/** MACD (12, 26, 9): the line, its signal and the gap between them. */
export function macd(bars: Bar[]) {
	const closes = bars.map((b) => b.close);
	const fast = emaOf(closes, 12);
	const slow = emaOf(closes, 26);
	const full = slow.map((value, k) => (fast[k + 14] ?? NaN) - value);
	const signal = emaOf(full, 9);
	const lineValues = full.slice(full.length - signal.length);
	return {
		line: dated(bars, lineValues),
		signal: dated(bars, signal),
		histogram: dated(
			bars,
			signal.map((value, k) => (lineValues[k] ?? NaN) - value)
		)
	};
}

/** Stochastic (14, 3): where the close stands in the range of 14 sessions, and its 3-session average. */
export function stochastic(bars: Bar[], n = 14, smoothing = 3) {
	const k: number[] = [];
	for (let end = n; end <= bars.length; end++) {
		const window = bars.slice(end - n, end);
		const low = Math.min(...window.map((b) => b.low));
		const high = Math.max(...window.map((b) => b.high));
		const close = window[window.length - 1]?.close ?? NaN;
		k.push(high > low ? (100 * (close - low)) / (high - low) : 50);
	}
	const d: number[] = [];
	for (let i = smoothing; i <= k.length; i++) {
		d.push(k.slice(i - smoothing, i).reduce((sum, v) => sum + v, 0) / smoothing);
	}
	return { k: dated(bars, k), d: dated(bars, d) };
}

/** ATR, +DI and −DI from the 15th session on, and the ADX from the 28th. */
export function directional(bars: Bar[]) {
	const atr: Point[] = [];
	const plusDI: Point[] = [];
	const minusDI: Point[] = [];
	const adx: Point[] = [];
	let tr = 0;
	let plus = 0;
	let minus = 0;
	let strength = 0;
	for (const [previous, b, i] of pairs(bars)) {
		const up = b.high - previous.high;
		const down = previous.low - b.low;
		const plusMove = up > down ? Math.max(up, 0) : 0;
		const minusMove = down > up ? Math.max(down, 0) : 0;
		const range = Math.max(
			b.high - b.low,
			Math.abs(b.high - previous.close),
			Math.abs(b.low - previous.close)
		);
		if (i <= period) {
			tr += range / period;
			plus += plusMove / period;
			minus += minusMove / period;
		} else {
			tr = smooth(tr, range);
			plus = smooth(plus, plusMove);
			minus = smooth(minus, minusMove);
		}
		const dx = plus + minus > 0 ? (100 * Math.abs(plus - minus)) / (plus + minus) : 0;
		if (i < period) continue;
		strength = i < 2 * period ? strength + dx / period : smooth(strength, dx);
		atr.push({ time: barTime(b), value: tr });
		if (tr > 0) {
			plusDI.push({ time: barTime(b), value: (100 * plus) / tr });
			minusDI.push({ time: barTime(b), value: (100 * minus) / tr });
		}
		if (i >= 2 * period - 1) adx.push({ time: barTime(b), value: strength });
	}
	return { atr, plus: plusDI, minus: minusDI, adx };
}

/** On-balance volume, starting at zero on the first session. */
export function onBalanceVolume(bars: Bar[]): Point[] {
	let total = 0;
	let previous = bars[0];
	return bars.map((b) => {
		if (previous) total += Math.sign(b.close - previous.close) * b.volume;
		previous = b;
		return { time: barTime(b), value: total };
	});
}

/** The average financial volume of 20 sessions. */
export function volumeAverage(bars: Bar[], n = 20): Point[] {
	const points: Point[] = [];
	let sum = 0;
	bars.forEach((bar, i) => {
		sum += bar.volume - (bars[i - n]?.volume ?? 0);
		if (i >= n - 1) points.push({ time: barTime(bar), value: sum / n });
	});
	return points;
}
