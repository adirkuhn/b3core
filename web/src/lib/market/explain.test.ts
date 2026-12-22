import { afterEach, describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { i18n } from '#lib/i18n/i18n.svelte.ts';
import {
	agreementText,
	candleName,
	checkNotes,
	combined,
	decisionText,
	figureText,
	indicatorNotes,
	sessionsAway
} from './explain.ts';

afterEach(() => i18n.set('en'));

// PETR4 on 18 Dec 2026, as the local data gave it.
const chart = {
	regime: 'downtrend',
	score: 1,
	checks: [
		{ name: 'strong_trend', supports: true },
		{ name: 'beyond_sma20', supports: true },
		{ name: 'sma20_beyond_sma50', supports: true },
		{ name: 'sma20_slope', supports: true }
	],
	indicators: {
		sma20: 41.03,
		sma50: 47.19,
		ema9: 40.29,
		ema21: 41.63,
		rsi: 41.13,
		atr: 1.32,
		adx: 36.48,
		plus_di: 19.25,
		minus_di: 32.17,
		bollinger_upper: 43.21,
		bollinger_lower: 38.85,
		macd: -1.71,
		macd_signal: -1.93,
		stochastic_k: 49.62,
		stochastic_d: 28.99,
		obv: -9292974375,
		volume: 3593648574,
		volume_average: 2312549905
	},
	readings: {
		ema9: 'above',
		ema21: 'below',
		sma20: 'below',
		sma50: 'below',
		rsi: 'bearish',
		stochastic: 'rising',
		macd: 'above_signal',
		adx: 'strong_down',
		bollinger: 'lower_half',
		atr: 'high',
		volume: 'high',
		obv: 'confirms_fall'
	},
	support: 38.73,
	resistance: 44.87,
	ranges: [
		{ sessions: 20, low: 38.73, high: 44.87 },
		{ sessions: 50, low: 38.73, high: 59.79 }
	],
	pivots: [],
	patterns: [],
	setups: [],
	decision: { action: 'enter', direction: 'bearish', reason: 'below_average', trigger: 42.35 }
} satisfies Schemas['ChartAnalysis'];

describe('checks', () => {
	it('says what each check found for the asset', () => {
		expect(checkNotes(chart, 40.69).map((n) => n.text)).toEqual([
			'The ADX, 36, is above 25 and the sellers lead: the trend is strong.',
			'The close, 40.69, is under the 20-day average, 41.03.',
			'The 20-day average, 41.03, is under the 50-day one, 47.19: the last month is weaker than the last ten weeks.',
			'The 20-day average is lower than 5 sessions ago: it is still falling.'
		]);
	});

	it('ends in one sentence', () => {
		expect(combined(chart)).toBe(
			'All 4 signs of a downtrend agree: the price is under its averages, the short average is under the long one and still falling.'
		);
		const unknown = { ...chart, checks: [{ name: 'new_check', supports: true }] };
		expect(checkNotes(unknown, 40.69)).toEqual([
			{ name: 'new_check', label: 'new_check', supports: true, text: '' }
		]);
		const mixed = {
			...chart,
			score: 0.75,
			checks: chart.checks.map((c, i) => ({ ...c, supports: i !== 0 }))
		};
		expect(combined(mixed)).toBe('3 of 4 signs of a downtrend agree. Against it: the trend is weak.');
	});

	it('speaks Portuguese', () => {
		i18n.set('pt-BR');
		expect(checkNotes(chart, 40.69)[1]?.text).toBe(
			'O fechamento, 40,69, está abaixo da média de 20 dias, 41,03.'
		);
		expect(combined(chart)).toBe(
			'Os 4 sinais de tendência de baixa concordam: o preço está abaixo das médias, e a média curta está abaixo da longa e ainda cai.'
		);
	});
});

describe('indicators', () => {
	const notes = indicatorNotes(chart, 40.69);
	const note = (name: string) => notes.find((n) => n.key === name);

	it('explains what each indicator measures and what it says now', () => {
		expect(note('rsi')?.value).toBe('41');
		expect(note('rsi')?.now).toBe('41: under 50, so sellers have had the edge, but far from oversold (30).');
		expect(note('rsi')?.what).toMatch(/^Relative strength index/);
		expect(note('sma20')?.now).toBe('The close, 40.69, is under it, 0.8% below.');
		expect(note('macd')?.now).toBe(
			'The MACD, −1.71, is above its signal, −1.93: the fall is losing strength.'
		);
		expect(note('volume')?.now).toBe('1.6 times the average of 20 sessions: an unusually busy session.');
		expect(note('obv')?.now).toBe(
			'The volume backs the fall: more money left on down days than came in on up days.'
		);
	});

	it('leaves out indicators without a value', () => {
		expect(indicatorNotes({ ...chart, indicators: {}, readings: {} }, 40.69)).toEqual([]);
		expect(note('sma200')).toBeUndefined();
		expect(note('obv')?.value).toBe('');
	});
});

describe('names and sentences', () => {
	it('names patterns and figures', () => {
		expect(candleName('three_white_soldiers')).toBe('Three white soldiers');
		i18n.set('pt-BR');
		expect(candleName('hammer')).toBe('Martelo');
	});

	it('tells the decision', () => {
		expect(decisionText(chart.decision, chart)).toEqual({
			title: 'Enter on the fall',
			reason: 'A downtrend with the price under its 20-day average. The idea fails above 42.35.'
		});
		const wait = { action: 'wait', reason: 'mid_range' } as const;
		expect(decisionText(wait, chart).title).toBe('Wait');
	});

	it('tells a decision at the edge of a range', () => {
		const at = (decision: Schemas['Decision']) => decisionText(decision, chart).reason;
		expect(
			at({ action: 'enter', direction: 'bullish', reason: 'near_support', trigger: 38.73, held: 200 })
		).toBe(
			'Sideways and within a day’s range of the 20-session low, 38.73, which held for 200 sessions. The idea fails below it.'
		);
		expect(at({ action: 'wait', direction: 'bullish', reason: 'weak_support', trigger: 34 })).toBe(
			'Sideways and near the 20-session low, but the 50-session low is further down, at 34.00. Wait: the support is not confirmed.'
		);
		expect(at({ action: 'wait', reason: 'little_room' })).toBe(
			'Sideways between 38.73 and 44.87: the way to the other edge is less than twice the risk. Wait.'
		);
		i18n.set('pt-BR');
		expect(
			at({ action: 'enter', direction: 'bearish', reason: 'near_resistance', trigger: 44.87, held: 50 })
		).toContain('que segurou por 50 pregões');
	});

	it('says which horizons a decision goes against', () => {
		const decision = { ...chart.decision, against: ['short', 'medium'] } satisfies Schemas['Decision'];
		expect(decisionText(decision, chart).against).toBe(
			'It goes against the short-term and medium-term trends: a smaller position, or wait for them to turn.'
		);
		i18n.set('pt-BR');
		expect(decisionText({ ...decision, against: ['long'] }, chart).against).toBe(
			'Vai contra a tendência de longo prazo: posição menor, ou espere ela virar.'
		);
		i18n.set('en');
	});

	it('tells a figure', () => {
		const figure = {
			kind: 'double_bottom',
			points: [],
			line: { from: { date: '2026-11-27', price: 16.9 }, to: { date: '2026-12-18', price: 16.9 } },
			direction: 'bullish',
			broken: false,
			target: 20.31
		} satisfies Schemas['Figure'];
		expect(figureText(figure)).toBe('Double bottom: confirmed by a close above 16.90, aiming at 20.31.');
		expect(figureText({ ...figure, broken: true })).toBe(
			'Double bottom: confirmed above 16.90, aiming at 20.31.'
		);
	});

	it('tells how the horizons agree', () => {
		expect(agreementText({ kind: 'aligned', direction: 'down', shared: [] })).toBe(
			'All horizons point down. This is the strongest case.'
		);
	});

	it('counts sessions from today', () => {
		expect(sessionsAway(0)).toBe('today');
		expect(sessionsAway(1)).toBe('next session');
		expect(sessionsAway(24)).toBe('in 24 sessions');
		i18n.set('pt-BR');
		expect(sessionsAway(0)).toBe('hoje');
	});
});
