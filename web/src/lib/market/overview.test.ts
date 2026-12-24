import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { averageVolume, dayRange, placeIn, yearRange } from './overview.ts';

const bar = (date: string, low: number, high: number, volume = 100, provisional = false): Schemas['Bar'] => ({
	date,
	open: low,
	high,
	low,
	close: high,
	average: low,
	trades: 1,
	quantity: 1,
	volume,
	...(provisional ? { provisional: true } : {})
});

describe('overview', () => {
	it('takes the day from a fresh quote, else from the last bar', () => {
		const last = bar('2026-12-21', 40, 42);
		expect(dayRange(last)).toEqual({ low: 40, high: 42 });
		expect(dayRange(last, { low: 39, high: 41 })).toEqual({ low: 39, high: 41 });
	});

	it('spans the last 52 weeks only', () => {
		const bars = [
			bar('2025-12-01', 10, 90),
			bar('2025-12-22', 20, 30),
			bar('2026-06-01', 25, 60),
			bar('2026-12-21', 30, 40)
		];
		expect(yearRange(bars)).toEqual({ low: 20, high: 60 });
		expect(yearRange([])).toBeUndefined();
	});

	it('averages the volume of the official sessions', () => {
		const bars = [bar('a', 1, 1, 100), bar('b', 1, 1, 300), bar('c', 1, 1, 999, true)];
		expect(averageVolume(bars, 21)).toBe(200);
		expect(averageVolume(bars, 1)).toBe(300);
		expect(averageVolume([], 21)).toBeUndefined();
	});

	it('places a price within a range, kept inside it', () => {
		expect(placeIn({ low: 10, high: 20 }, 15)).toBe(0.5);
		expect(placeIn({ low: 10, high: 20 }, 25)).toBe(1);
		expect(placeIn({ low: 10, high: 10 }, 10)).toBe(0.5);
	});
});
