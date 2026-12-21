import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { i18n } from '#lib/i18n/i18n.svelte.ts';
import { formatChange, mergeRows, rankMatches, sparkline, strikeInterest, summary } from './workspace.ts';

const analysis = (chart?: Partial<Schemas['ChartAnalysis']>, rank?: number) =>
	({
		sessions: 96,
		chart: chart && { regime: 'downtrend', support: 38.73, resistance: 44.87, ...chart },
		volatility_rank: rank === undefined ? undefined : { value: rank, sessions: 96 }
	}) as Schemas['Analysis'];

describe('summary', () => {
	it('says where the price stands and what options cost', () => {
		expect(summary(analysis({}, 0.12))).toBe(
			'Downtrend, between support at 38.73 and resistance at 44.87. Options are cheap: IV Rank 12% of 96 sessions.'
		);
		expect(summary(analysis({ regime: 'range' }, 0.5))).toContain('Moving sideways');
		expect(summary(analysis({ regime: 'range' }, 0.5))).toContain('fairly priced');
		expect(summary(analysis({ regime: 'bullish_reversal', candle: 'hammer' }, 0.8))).toContain('expensive');
		expect(summary(analysis({ regime: 'uptrend', candle: 'morning_star' }))).toContain(
			'The last session formed a morning star.'
		);
	});

	it('leaves out what it does not know', () => {
		expect(summary(analysis({ regime: 'uptrend' }))).toBe(
			'Uptrend, between support at 38.73 and resistance at 44.87.'
		);
		expect(summary(analysis())).toBe('Too few sessions since the last corporate action to read the chart.');
	});

	it('speaks Portuguese', () => {
		i18n.set('pt-BR');
		expect(summary(analysis({}, 0.12))).toBe(
			'Tendência de baixa, entre o suporte em 38,73 e a resistência em 44,87. Opções baratas: IV Rank 12% de 96 pregões.'
		);
		expect(formatChange(-0.004)).toBe('−0,4%');
		i18n.set('en');
	});
});

const option = (kind: 'call' | 'put', strike: number, open_interest?: number) =>
	({ kind, strike, open_interest }) as Schemas['OptionQuote'];

describe('strikeInterest', () => {
	it('adds calls and puts per strike near the price, highest first', () => {
		const options = [
			option('call', 40, 100),
			option('put', 40, 50),
			option('call', 40, 7), // a weekly with the same strike
			option('put', 38),
			option('call', 60, 999) // far from the price
		];
		expect(strikeInterest(options, 40)).toEqual([
			{ strike: 40, calls: 107, puts: 50 },
			{ strike: 38, calls: 0, puts: 0 }
		]);
	});
});

describe('formatChange', () => {
	it('always shows the sign', () => {
		expect(formatChange(0.0123)).toBe('+1.2%');
		expect(formatChange(-0.004)).toBe('−0.4%');
		expect(formatChange(0)).toBe('0.0%');
	});
});

describe('sparkline', () => {
	it('fits the closes into the box', () => {
		expect(sparkline([1, 3, 2], 10, 4)).toBe('0,4 5,0 10,2');
		expect(sparkline([5, 5], 10, 4)).toBe('0,2 10,2');
		expect(sparkline([5], 10, 4)).toBe('');
	});
});

describe('rankMatches', () => {
	const asset = (ticker: string, name: string) => ({ ticker, name }) as Schemas['Asset'];

	it('puts the ticker typed before companies that only contain it', () => {
		const found = [
			asset('E1CO34', 'ECOPETROL'),
			asset('PETR3', 'PETROBRAS'),
			asset('PETR4', 'PETROBRAS'),
			asset('PRIO3', 'PETRORIO')
		];
		expect(rankMatches(found, 'petr').map((a) => a.ticker)).toEqual(['PETR3', 'PETR4', 'E1CO34', 'PRIO3']);
		expect(rankMatches(found, ' petr4 ').map((a) => a.ticker)[0]).toBe('PETR4');
		expect(rankMatches(found, 'petr', 2)).toHaveLength(2);
	});
});

describe('mergeRows', () => {
	it('merges strikes too close to read, under the one with most contracts', () => {
		const rows = [
			{ strike: 42, calls: 10, puts: 0, y: 100 },
			{ strike: 41.5, calls: 50, puts: 5, y: 108 },
			{ strike: 41, calls: 1, puts: 1, y: 116 },
			{ strike: 40, calls: 0, puts: 7, y: 140 }
		];
		expect(mergeRows(rows, 14)).toEqual([
			{ strike: 41.5, calls: 61, puts: 6, y: 108 },
			{ strike: 40, calls: 0, puts: 7, y: 140 }
		]);
	});
});
