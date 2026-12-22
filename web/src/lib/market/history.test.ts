import { expect, it } from 'vitest';
import { plotHistory } from './history.ts';

const points = [
	{ date: '2026-12-16', value: 1, spot: 39 },
	{ date: '2026-12-17', value: -1, spot: 40 },
	{ date: '2026-12-18', value: 3, spot: 41 }
];

it('scales the series to the box, with zero inside the range', () => {
	const p = plotHistory(points, 100, 50);
	expect(p.xs).toEqual([0, 50, 100]);
	// Highest value at the top, lowest at the bottom.
	expect(p.ys[2]).toBe(0);
	expect(p.ys[1]).toBe(50);
	expect(p.zero).toBeCloseTo(37.5);
	expect(p.path).toBe('M0,25L50,50L100,0');
	expect(p.change).toBe(2);
});

it('keeps zero visible when every value is a credit', () => {
	const p = plotHistory(
		[
			{ date: '2026-12-17', value: -2, spot: 40 },
			{ date: '2026-12-18', value: -1, spot: 40 }
		],
		100,
		50
	);
	expect(p.zero).toBe(0);
	expect(p.ys).toEqual([50, 25]);
});

it('draws nothing without points', () => {
	expect(plotHistory([], 100, 50).path).toBe('');
});
