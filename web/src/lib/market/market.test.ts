import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { i18n } from '#lib/i18n/i18n.svelte.ts';
import { formatDay, formatNet, scopeName, structureName } from './format.ts';
import { chainRows, spotRow, levelLines, movingAverage } from './series.ts';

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
		expect(formatNet(-0.5)).toBe('0.50 received');
		expect(formatNet(1.5)).toBe('1.50 paid');
	});

	it('keeps days', () => {
		expect(formatDay('2026-12-18')).toContain('18');
	});

	it('names structures and scopes in the chosen language', () => {
		expect(structureName('bull_put_spread')).toBe('Bull put spread');
		expect(scopeName('any_asset')).toBe('any asset, any season');
		i18n.set('pt-BR');
		expect(structureName('covered_call')).toBe('Venda coberta');
		expect(scopeName('same_situation')).toBe('mesmo ativo e mesma época');
		expect(formatNet(-0.5)).toBe('0,50 recebidos');
		i18n.set('en');
	});
});

describe('option chain', () => {
	it('marks the price before the first strike over it', () => {
		const rows = [38, 40, 42].map((strike) => ({ strike }));
		expect(spotRow(rows, 40.69)).toBe(2);
		expect(spotRow(rows, 40)).toBe(2);
		expect(spotRow(rows, 37)).toBe(0);
		expect(spotRow(rows, 50)).toBe(3);
		expect(spotRow([], 50)).toBe(0);
	});
});
