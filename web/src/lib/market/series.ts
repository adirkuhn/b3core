import type { Schemas } from '#lib/api/client.ts';

export type BarTime = string | number;
export type Point = { time: BarTime; value: number };

/**
 * Where a bar stands on the chart: its day, or its time in São Paulo. The
 * chart shows moments in UTC, so the local time is given as if it were UTC.
 */
export const barTime = (bar: Schemas['Bar']): BarTime =>
	bar.time ? Date.parse(`${bar.time.slice(0, 19)}Z`) / 1000 : bar.date;

/** The moving average of the closing prices, from the first full window on. */
export function movingAverage(bars: Schemas['Bar'][], length: number): Point[] {
	const points: Point[] = [];
	let sum = 0;
	bars.forEach((bar, i) => {
		sum += bar.close - (bars[i - length]?.close ?? 0);
		if (i >= length - 1) points.push({ time: barTime(bar), value: sum / length });
	});
	return points;
}

export type LevelLine = { price: number; title: string; kind: 'entry' | 'stop' | 'target' };

/** The lines to draw for a suggestion. */
export function levelLines(levels: Schemas['Levels']): LevelLine[] {
	const lines: LevelLine[] = [{ price: levels.entry, title: 'Entry', kind: 'entry' }];
	for (const price of [levels.stop_lower, levels.stop_upper]) {
		if (price !== undefined) lines.push({ price, title: 'Stop', kind: 'stop' });
	}
	for (const price of [levels.target_lower, levels.target_upper]) {
		if (price !== undefined) lines.push({ price, title: 'Target', kind: 'target' });
	}
	return lines;
}

export type ChainRow = { strike: number; call?: Schemas['OptionQuote']; put?: Schemas['OptionQuote'] };

/** Puts the calls and puts of each strike side by side. */
export function chainRows(options: Schemas['OptionQuote'][]): ChainRow[] {
	const rows: ChainRow[] = [];
	for (const option of options) {
		// Two options of a kind can share a strike, with different exercise styles.
		let row = rows.find((r) => r.strike === option.strike && !r[option.kind]);
		if (!row) rows.push((row = { strike: option.strike }));
		row[option.kind] = option;
	}
	return rows.sort((a, b) => a.strike - b.strike);
}

/** The first row over the price, where the table marks it. Past the last row when all are under it. */
export function spotRow(rows: ChainRow[], spot: number): number {
	const i = rows.findIndex((r) => r.strike > spot);
	return i < 0 ? rows.length : i;
}
