import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { mergeLevels, recentSignals, zoomRange } from './declutter.ts';

const pattern = (date: string, candle: Schemas['Candle']): Schemas['Pattern'] =>
	({ date, candle }) as Schemas['Pattern'];
const setup = (date: string, name: Schemas['Setup']['name'], direction: 'bullish' | 'bearish') =>
	({ date, name, direction, status: 'confirmed' }) as Schemas['Setup'];

it('keeps the last signals, newest first, with what each means', () => {
	const shown = new Set(['2026-12-01', '2026-12-10', '2026-12-15', '2026-12-18', '2026-12-21', '2026-12-22']);
	const got = recentSignals(
		[
			pattern('2026-12-01', 'hammer'),
			pattern('2026-12-15', 'doji'),
			pattern('2026-12-21', 'bearish_engulfing'),
			pattern('2025-01-02', 'hammer')
		],
		[
			setup('2026-12-10', 'rsi_divergence', 'bullish'),
			setup('2026-12-18', 'false_breakout', 'bearish'),
			setup('2026-12-22', 'rsi_early_breakout', 'bullish')
		],
		shown,
		5
	);
	expect(got.map((s) => s.date)).toEqual([
		'2026-12-22',
		'2026-12-21',
		'2026-12-18',
		'2026-12-15',
		'2026-12-10'
	]);
	expect(got[0]).toMatchObject({ name: 'Early RSI breakout ✓', bias: 'bullish' });
	expect(got[0]?.meaning).toMatch(/The RSI closed through the line/);
	expect(got[1]).toMatchObject({ name: 'Bearish engulfing', bias: 'bearish' });
	expect(got[1]?.meaning).toBe('A candle pattern that often comes before a fall.');
	expect(got[3]?.meaning).toBe('A candle of doubt: neither side won the session.');
});

it('joins the levels closer than the gap and keeps those nearest the close', () => {
	const level = (value: number, text: string) => ({ y: 0, value, text, color: 'c' });
	const got = mergeLevels(
		[
			level(38.7, 'Support'),
			level(38.9, 'Trigger'),
			level(44, 'Resistance'),
			level(52, 'Call wall'),
			level(20, 'Put wall'),
			level(41.6, 'Today')
		],
		0.5,
		4,
		41.57
	);
	expect(got.map((l) => [l.value, l.text])).toEqual([
		[38.7, 'Support + Trigger'],
		[41.6, 'Today'],
		[44, 'Resistance'],
		[52, 'Call wall']
	]);
});

it('keeps every pinned level apart and named, beyond the most', () => {
	const level = (value: number, text: string, pinned?: boolean) => ({
		y: 0,
		value,
		text,
		color: 'c',
		pinned
	});
	const got = mergeLevels(
		[
			level(38.7, 'Support'),
			level(38.8, 'Stop', true),
			level(41.6, 'Today'),
			level(41.7, 'Entry', true),
			level(60, 'Target', true)
		],
		0.5,
		1,
		41.57
	);
	expect(got.map((l) => [l.value, l.text])).toEqual([
		[38.8, 'Stop'],
		[41.6, 'Today'],
		[41.7, 'Entry'],
		[60, 'Target']
	]);
});

it('zooms around the point under the mouse and never below ten bars', () => {
	expect(zoomRange({ from: 0, to: 100 }, 50, 0.5)).toEqual({ from: 25, to: 75 });
	expect(zoomRange({ from: 0, to: 100 }, 100, 2)).toEqual({ from: -100, to: 100 });
	expect(zoomRange({ from: 40, to: 60 }, 50, 0.1)).toEqual({ from: 45, to: 55 });
});
