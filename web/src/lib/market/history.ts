import type { Schemas } from '#lib/api/client.ts';

type Point = Schemas['StrategyHistory']['points'][number];

export type HistoryPlot = {
	xs: number[];
	ys: number[];
	/** Height of the zero line, which is always inside the box. */
	zero: number;
	path: string;
	low: number;
	high: number;
	/** Last value minus the first. */
	change: number;
};

/** Scales the price of a structure to a box of width by height, top down. */
export function plotHistory(points: Point[], width: number, height: number): HistoryPlot {
	const values = points.map((p) => p.value);
	const low = Math.min(0, ...values);
	const high = Math.max(0, ...values);
	const span = high - low || 1;
	const y = (v: number) => ((high - v) / span) * height;
	const step = points.length > 1 ? width / (points.length - 1) : 0;
	const xs = points.map((_, i) => i * step);
	const ys = values.map(y);
	const path = ys.map((v, i) => `${i ? 'L' : 'M'}${round(i * step)},${round(v)}`).join('');
	const change = (values.at(-1) ?? 0) - (values[0] ?? 0);
	return { xs, ys, zero: y(0), path, low, high, change };
}

const round = (n: number) => Math.round(n * 100) / 100;
