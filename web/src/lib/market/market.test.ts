import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { formatDay, formatNet, words } from './format.ts';
import { chainRows, levelLines, movingAverage } from './series.ts';

const bar = (date: string, close: number) => ({ date, close }) as Schemas['Bar'];
const option = (kind: 'call' | 'put', strike: number, ticker: string) =>
	({ kind, strike, ticker }) as Schemas['OptionQuote'];

describe('series', () => {
	it('averages full windows only', () => {
		const bars = [bar('2026-01-02', 1), bar('2026-01-05', 2), bar('2026-01-06', 6)];
		expect(movingAverage(bars, 2)).toEqual([
			{ time: '2026-01-05', value: 1.5 },
			{ time: '2026-01-06', value: 4 }
		]);
		expect(movingAverage(bars, 4)).toEqual([]);
	});

	it('draws only the levels that exist', () => {
		expect(levelLines({ entry: 40, stop_lower: 38, target_upper: 44 })).toEqual([
			{ price: 40, title: 'Entry', kind: 'entry' },
			{ price: 38, title: 'Stop', kind: 'stop' },
			{ price: 44, title: 'Target', kind: 'target' }
		]);
	});

	it('pairs calls and puts and loses none', () => {
		const rows = chainRows([
			option('call', 41, 'B'),
			option('put', 40, 'C'),
			option('call', 40, 'A'),
			option('call', 40, 'D')
		]);
		expect(rows.map((r) => [r.strike, r.call?.ticker, r.put?.ticker])).toEqual([
			[40, 'A', 'C'],
			[40, 'D', undefined],
			[41, 'B', undefined]
		]);
	});
});

describe('format', () => {
	it('says who pays', () => {
		expect(formatNet(-0.5)).toMatch(/^0[.,]50 received$/);
		expect(formatNet(1.5)).toMatch(/^1[.,]50 paid$/);
	});

	it('keeps days', () => {
		expect(formatDay('2026-12-18')).toContain('18');
	});

	it('spells out codes', () => {
		expect(words('sma20_beyond_sma50')).toBe('SMA20 beyond SMA50');
		expect(words('strong_trend')).toBe('Strong trend');
	});
});
