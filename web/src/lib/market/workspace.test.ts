import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { i18n } from '#lib/i18n/i18n.svelte.ts';
import { formatMarketMoment } from '#lib/i18n/format.ts';
import {
	formatChange,
	headline,
	mergeRows,
	rankMatches,
	sparkline,
	strikeInterest,
	summary
} from './workspace.ts';

const zone = (low: number, high: number) => ({ low, high, strength: 1, touches: [] });

// The server reads the volatility; the fixture follows its default thresholds.
const readingOf = (rank: number) => (rank < 0.25 ? 'cheap' : rank >= 0.5 ? 'rich' : 'fair');

const analysis = (chart?: Partial<Schemas['ChartAnalysis']>, rank?: number) =>
	({
		sessions: 96,
		close: 40.69,
		horizons: [
			{ horizon: 'short', support: zone(40.41, 40.41), resistance: zone(42.68, 43.23) },
			{ horizon: 'medium', support: zone(40.41, 40.97), resistance: zone(48, 48) }
		],
		chart: chart && { regime: 'downtrend', support: 38.73, resistance: 44.87, ...chart },
		volatility_rank: rank === undefined ? undefined : { value: rank, percentile: rank / 2, sessions: 96 },
		iv_reading: rank === undefined ? 'unknown' : readingOf(rank)
	}) as unknown as Schemas['Analysis'];

describe('summary', () => {
	it('says where the price stands and what options cost', () => {
		expect(summary(analysis({}, 0.12))).toBe(
			'Downtrend, between support at 40.69 and resistance at 42.96. Options are cheap: IV Rank 12% and IV Percentile 6% of 96 sessions.'
		);
		expect(summary(analysis({ regime: 'range' }, 0.4))).toContain('Moving sideways');
		expect(summary(analysis({ regime: 'range' }, 0.4))).toContain('fairly priced');
		expect(summary(analysis({ regime: 'bullish_reversal', candle: 'hammer' }, 0.8))).toContain('expensive');
		expect(summary(analysis({ regime: 'uptrend', candle: 'morning_star' }))).toContain(
			'The last session formed a morning star.'
		);
		// The reading is the server's: it needs the IV Percentile to agree.
		const spiked = { ...analysis({ regime: 'range' }, 0.1), iv_reading: 'fair' } as Schemas['Analysis'];
		expect(summary(spiked)).toContain('fairly priced');
		expect(summary(analysis({ regime: 'range' }))).not.toContain('IV');
	});

	it('leaves out what it does not know', () => {
		expect(summary(analysis({ regime: 'uptrend' }))).toBe(
			'Uptrend, between support at 40.69 and resistance at 42.96.'
		);
		expect(summary(analysis())).toBe('Too few sessions since the last corporate action to read the chart.');
	});

	it('names only the levels that the chart shows', () => {
		const low = { ...analysis({}), horizons: [{ horizon: 'short', resistance: zone(43, 43) }] };
		expect(summary(low as unknown as Schemas['Analysis'])).toBe('Downtrend, under resistance at 43.00.');
		expect(summary({ ...analysis({}), horizons: [] })).toBe('Downtrend.');
	});

	it('speaks Portuguese', () => {
		i18n.set('pt-BR');
		expect(summary(analysis({}, 0.12))).toBe(
			'Tendência de baixa, entre o suporte em 40,69 e a resistência em 42,96. Opções baratas: IV Rank 12% e IV Percentil 6% de 96 pregões.'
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

describe('headline', () => {
	const quote: Schemas['DelayedQuote'] = {
		price: 40.7,
		open: 40,
		high: 41,
		low: 39.9,
		change: 0.01,
		delay_minutes: 15,
		fetched_at: '2026-12-22T18:05:00Z'
	};
	const bar = (date: string, close: number) => ({ date, close });

	it('shows the last close while it is current', () => {
		expect(headline(false, bar('2026-12-21', 40.1), quote)).toEqual({
			price: 40.1,
			source: 'close',
			outdated: false,
			closeDay: '2026-12-21'
		});
	});
	it('shows the delayed quote over an outdated close', () => {
		expect(headline(true, bar('2025-01-28', 37.13), quote)).toEqual({
			price: 40.7,
			source: 'quote',
			outdated: true,
			closeDay: '2025-01-28'
		});
	});
	it('keeps the outdated close, marked, without a quote', () => {
		expect(headline(true, bar('2025-01-28', 37.13), undefined)).toEqual({
			price: 37.13,
			source: 'close',
			outdated: true,
			closeDay: '2025-01-28'
		});
	});
});

describe('formatMarketMoment', () => {
	it('tells the time of the exchange and its zone', () => {
		i18n.set('pt-BR');
		expect(formatMarketMoment('2026-12-22T18:05:00Z')).toBe('22/12/2026, 15:05 BRT');
		i18n.set('en');
		expect(formatMarketMoment('2026-12-22T18:05:00Z')).toMatch(/^12\/22\/26, 3:05\sPM (BRT|GMT-3)$/);
	});
});
