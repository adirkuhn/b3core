import type { Schemas } from '#lib/api/client.ts';
import { i18n, isKey, t, type Params } from '#lib/i18n/i18n.svelte.ts';
import { formatDecimal, formatPercent, formatPrice, formatWhole } from '#lib/i18n/format.ts';
import type { MessageKey } from '#lib/i18n/messages.ts';

// The API sends codes; these turn them into sentences in the language of the
// reader, with the values of this asset.

type Chart = Schemas['ChartAnalysis'];
type Direction = 'up' | 'down' | undefined;

const key = (text: string) => text as MessageKey;

/** A price with a true minus sign, so that negative values read well. */
const signed = (n: number) => (n < 0 ? `−${formatPrice(-n)}` : formatPrice(n));

function directionOf(regime: Schemas['Regime']): Direction {
	if (regime === 'uptrend' || regime === 'bullish_reversal') return 'up';
	if (regime === 'downtrend' || regime === 'bearish_reversal') return 'down';
	return undefined;
}

const side = (value: number, reference: number) => t(value >= reference ? 'word.above' : 'word.under');
const price = (n: number | undefined) => (n === undefined ? t('check.no_value') : formatPrice(n));

export type CheckNote = { name: string; label: string; supports: boolean; text: string };

/** What each check of the regime tested and found for the asset. */
export function checkNotes(
	chart: Pick<Chart, 'regime' | 'checks' | 'indicators' | 'support' | 'resistance'>,
	close: number
): CheckNote[] {
	const i = chart.indicators;
	const direction = directionOf(chart.regime);
	const params: Params = {
		close: formatPrice(close),
		sma20: price(i.sma20),
		sma50: price(i.sma50),
		sma200: price(i.sma200),
		adx: i.adx === undefined ? t('check.no_value') : formatWhole(i.adx),
		rsi: i.rsi === undefined ? t('check.no_value') : formatWhole(i.rsi),
		lower: price(i.bollinger_lower),
		upper: price(i.bollinger_upper),
		support: formatPrice(chart.support),
		resistance: formatPrice(chart.resistance),
		leaders: t(direction === 'up' ? 'word.buyers' : 'word.sellers'),
		strength: t(direction === 'up' ? 'word.stronger' : 'word.weaker'),
		moving: t(direction === 'up' ? 'word.rising' : 'word.falling')
	};
	return chart.checks.map((check) => {
		const local: Params = { ...params };
		switch (check.name) {
			case 'beyond_sma20':
				local.side = i.sma20 === undefined ? '' : side(close, i.sma20);
				break;
			case 'beyond_sma200':
				local.side = i.sma200 === undefined ? '' : side(close, i.sma200);
				break;
			case 'sma20_beyond_sma50':
				local.side = i.sma20 === undefined || i.sma50 === undefined ? '' : side(i.sma20, i.sma50);
				break;
			case 'sma20_slope': {
				// A supporting slope goes the way of the trend.
				const up = (direction === 'up') === check.supports;
				local.level = t(up ? 'word.higher' : 'word.lower');
				break;
			}
		}
		const known = isCheck(check.name);
		return {
			name: check.name,
			label: known ? t(key(`check.label.${check.name}`)) : check.name,
			supports: check.supports,
			text: known ? t(key(`check.${check.name}.${check.supports ? 'yes' : 'no'}`), local) : ''
		};
	});
}

// A check that the page does not know yet keeps its code and no sentence.
const isCheck = (name: string) => isKey(`check.label.${name}`);

/** One sentence on what the checks mean together. */
export function combined(chart: Chart): string {
	const n = chart.checks.length;
	const agreeing = chart.checks.filter((c) => c.supports);
	const regime = t(key(`regime_a.${chart.regime}`));
	if (agreeing.length === n) {
		return t('combined.all', { n, regime, meaning: t(key(`meaning.${chart.regime}`)) });
	}
	const against = chart.checks
		.filter((c) => !c.supports)
		.map((c) => t(key(`check.${c.name}.against`)))
		.join('; ');
	return t('combined.some', { k: agreeing.length, n, regime, against });
}

export type IndicatorNote = { key: string; label: string; value: string; what: string; now: string };

/** For each indicator with a value: its name, what it measures and what it says for the asset now. */
export function indicatorNotes(chart: Chart, close: number): IndicatorNote[] {
	const i = chart.indicators;
	const r = chart.readings;
	const notes: IndicatorNote[] = [];
	const add = (name: string, value: string, what: string, now: string) =>
		notes.push({ key: name, label: t(key(`ind.${name}`)), value, what, now: now || t('now.none') });

	if (i.rsi !== undefined) {
		const v = formatWhole(i.rsi);
		let code: string = r.rsi ?? '';
		if (code === 'bullish') code = i.rsi >= 60 ? 'bullish_near' : 'bullish_far';
		if (code === 'bearish') code = i.rsi <= 40 ? 'bearish_near' : 'bearish_far';
		add('rsi', v, t('what.rsi'), code ? t(key(`now.rsi.${code}`), { v }) : '');
	}
	const averages = [
		['ema9', i.ema9, r.ema9, 'what.ema', 9],
		['ema21', i.ema21, r.ema21, 'what.ema', 21],
		['sma20', i.sma20, r.sma20, 'what.sma', 20],
		['sma50', i.sma50, r.sma50, 'what.sma', 50],
		['sma200', i.sma200, r.sma200, 'what.sma', 200]
	] as const;
	for (const [name, value, reading, what, n] of averages) {
		if (value === undefined) continue;
		const gap = formatPercent(Math.abs(close / value - 1));
		const now = reading ? t(key(`now.side.${reading}`), { close: formatPrice(close), gap }) : '';
		add(name, formatPrice(value), t(what, { n }), now);
	}
	if (i.macd !== undefined && i.macd_signal !== undefined) {
		const above = i.macd > i.macd_signal;
		const meaning = t(
			above
				? i.macd < 0
					? 'now.macd.fall_weakens'
					: 'now.macd.rise_holds'
				: i.macd > 0
					? 'now.macd.rise_weakens'
					: 'now.macd.fall_holds'
		);
		const params = { macd: signed(i.macd), signal: signed(i.macd_signal), meaning };
		add('macd', signed(i.macd), t('what.macd'), r.macd ? t(key(`now.macd.${r.macd}`), params) : '');
	}
	if (i.stochastic_k !== undefined && i.stochastic_d !== undefined) {
		const params = { k: formatWhole(i.stochastic_k), d: formatWhole(i.stochastic_d) };
		const now = r.stochastic ? t(key(`now.stochastic.${r.stochastic}`), params) : '';
		add('stochastic', params.k, t('what.stochastic'), now);
	}
	if (i.adx !== undefined) {
		const params = {
			v: formatWhole(i.adx),
			plus: formatWhole(i.plus_di ?? 0),
			minus: formatWhole(i.minus_di ?? 0)
		};
		add('adx', params.v, t('what.adx'), r.adx ? t(key(`now.adx.${r.adx}`), params) : '');
	}
	if (i.bollinger_upper !== undefined && i.bollinger_lower !== undefined) {
		const params = {
			upper: formatPrice(i.bollinger_upper),
			lower: formatPrice(i.bollinger_lower),
			mid: formatPrice((i.bollinger_upper + i.bollinger_lower) / 2)
		};
		const now = r.bollinger ? t(key(`now.bollinger.${r.bollinger}`), params) : '';
		add('bollinger', `${params.lower} – ${params.upper}`, t('what.bollinger'), now);
	}
	if (i.atr !== undefined) {
		const params = { atr: formatPrice(i.atr), share: formatPercent(close > 0 ? i.atr / close : 0) };
		add('atr', params.atr, t('what.atr'), r.atr ? t(key(`now.atr.${r.atr}`), params) : '');
	}
	if (i.volume !== undefined && i.volume_average) {
		const x = formatDecimal(i.volume / i.volume_average);
		add('volume', `${x}×`, t('what.volume'), r.volume ? t(key(`now.volume.${r.volume}`), { x }) : '');
	}
	if (i.obv !== undefined) {
		// The total itself says nothing; only its direction against the price does.
		add('obv', '', t('what.obv'), r.obv ? t(key(`now.obv.${r.obv}`)) : '');
	}
	return notes;
}

export type DecisionText = { title: string; reason: string; against?: string };

/** The title and the reason of an enter-or-wait decision. */
export function decisionText(decision: Schemas['Decision'], chart: Chart): DecisionText {
	const title =
		decision.action === 'enter'
			? t(decision.direction === 'bearish' ? 'decision.enter_bearish' : 'decision.enter_bullish')
			: t('decision.wait');
	const params = {
		trigger: decision.trigger === undefined ? '' : formatPrice(decision.trigger),
		regime: t(key(`regime_lead.${chart.regime}`)),
		support: formatPrice(chart.support),
		resistance: formatPrice(chart.resistance),
		held: decision.held ?? 20
	};
	const r = decision.reason;
	const reason =
		r === 'above_average' || r === 'below_average' || r === 'unconfirmed'
			? t(key(`decision.${r}.${decision.direction ?? 'bullish'}`), params)
			: t(key(`decision.${r}`), params);
	const against = decision.against?.length ? againstText(decision.against) : undefined;
	return { title, reason, against };
}

export const candleName = (candle: Schemas['Candle']) => t(key(`candle.${candle}`));
export const figureName = (kind: Schemas['Figure']['kind']) => t(key(`figure.${kind}`));
export const horizonName = (horizon: Schemas['Horizon']) => t(key(`horizon.${horizon}`));
export const trendName = (trend: Schemas['Trend']) => t(key(`trend.${trend}`));
export const regimeName = (regime: Schemas['Regime']) => t(key(`regime.${regime}`));

/** What a figure waits for, or what confirmed it, and its target. */
export function figureText(figure: Schemas['Figure']): string {
	const name = figureName(figure.kind);
	if (!figure.direction) {
		return t('figure.open', {
			name,
			upper: formatPrice(Math.max(figure.line.to.price, figure.other?.to.price ?? 0)),
			lower: formatPrice(Math.min(figure.line.to.price, figure.other?.to.price ?? figure.line.to.price))
		});
	}
	const params = {
		name,
		side: t(figure.direction === 'bullish' ? 'word.over' : 'word.below'),
		line: formatPrice(figure.line.to.price)
	};
	let text = t(figure.broken ? 'figure.confirmed' : 'figure.pending', params);
	if (figure.target !== undefined) text += t('figure.aim', { target: formatPrice(figure.target) });
	return `${text}.`;
}

/** How the horizons relate, in one or two sentences. */
export function agreementText(agreement: Schemas['Agreement']): string {
	const direction = t(agreement.direction === 'down' ? 'word.down' : 'word.up');
	return t(key(`agreement.${agreement.kind}`), { direction });
}

/** A count of sessions from the last one: today, the next session, or in n sessions. */
export function sessionsAway(n: number): string {
	if (n === 0) return t('common.today');
	if (n === 1) return t('common.next_session');
	return t('common.in_sessions', { n });
}

/** Which horizons trend the other way, and what to do about it. */
function againstText(horizons: Schemas['Horizon'][]): string {
	const names = new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(
		horizons.map((h) => t(key(`horizon_term.${h}`)))
	);
	return t(horizons.length > 1 ? 'decision.against_many' : 'decision.against_one', { horizons: names });
}
