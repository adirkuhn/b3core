import type { Schemas } from '#lib/api/client.ts';

type Body = Schemas['CustomStrategyBody'];
type Template = Schemas['StrategyTemplate'];
type LegBody = Schemas['LegTemplate'];

/** A leg as the form holds it: every number is the text typed. */
export type LegDraft = {
	side: LegBody['side'];
	instrument: LegBody['instrument'];
	ratio: string;
	strike: NonNullable<LegBody['strike']>;
	/** A delta as it is; a distance as a percentage, such as 10 for 10%. */
	value: string;
	from: string;
	later: boolean;
};

export type Draft = {
	name: string;
	description: string;
	enabled: boolean;
	legs: LegDraft[];
	regimes: Schemas['Regime'][];
	brackets: NonNullable<Template['iv_brackets']>;
	direction: '' | NonNullable<Template['direction']>;
	beforeResults: boolean;
	expiryNearest: string;
	expiryTypical: string;
	expiryFarthest: string;
	laterNearest: string;
	laterTypical: string;
	laterFarthest: string;
	/** Percentages, empty for none. */
	takeProfit: string;
	stopLoss: string;
	exitSessions: string;
};

export const maxLegs = 4;

const leg = (): LegDraft => ({
	side: 'buy',
	instrument: 'call',
	ratio: '1',
	strike: 'atm',
	value: '',
	from: '',
	later: false
});

/** A new strategy: one call bought at the money, on the usual expiries. */
export const emptyDraft = (): Draft => ({
	name: '',
	description: '',
	enabled: true,
	legs: [leg()],
	regimes: [],
	brackets: [],
	direction: '',
	beforeResults: false,
	expiryNearest: '10',
	expiryTypical: '21',
	expiryFarthest: '45',
	laterNearest: '10',
	laterTypical: '21',
	laterFarthest: '130',
	takeProfit: '',
	stopLoss: '',
	exitSessions: ''
});

/** A strike chosen by a distance takes a percentage; by a delta, the delta. */
export const inPercent = (strike: LegDraft['strike']) => strike === 'distance' || strike === 'from_leg';

const text = (n: number | undefined) => (n === undefined ? '' : String(n));
const percent = (n: number | undefined) => (n ? String(Math.round(n * 10000) / 100) : '');

/** The form of a stored strategy. */
export function draftOf(c: Schemas['CustomStrategy'], enabled: boolean): Draft {
	const t = c.template;
	return {
		name: c.name,
		description: c.description,
		enabled,
		legs: t.legs.map((l) => ({
			side: l.side,
			instrument: l.instrument,
			ratio: String(l.ratio),
			strike: l.strike ?? 'atm',
			value: l.strike && inPercent(l.strike) ? percent(l.value) || '0' : text(l.value),
			from: text(l.from),
			later: l.later ?? false
		})),
		regimes: t.regimes ?? [],
		brackets: t.iv_brackets ?? [],
		direction: t.direction ?? '',
		beforeResults: t.before_results ?? false,
		expiryNearest: String(t.expiry.nearest),
		expiryTypical: String(t.expiry.typical),
		expiryFarthest: String(t.expiry.farthest),
		laterNearest: String(t.later_expiry?.nearest ?? 10),
		laterTypical: String(t.later_expiry?.typical ?? 21),
		laterFarthest: String(t.later_expiry?.farthest ?? 130),
		takeProfit: percent(t.take_profit),
		stopLoss: percent(t.stop_loss),
		exitSessions: t.exit_sessions ? String(t.exit_sessions) : ''
	};
}

export function addLeg(d: Draft) {
	if (d.legs.length < maxLegs) d.legs.push(leg());
}

/** Removes a leg; a leg whose strike followed it goes back to the money. */
export function removeLeg(d: Draft, i: number) {
	if (d.legs.length <= 1) return;
	d.legs.splice(i, 1);
	for (const l of d.legs) {
		if (l.strike !== 'from_leg') continue;
		const from = Number(l.from);
		if (from === i) Object.assign(l, { strike: 'atm', from: '', value: '' });
		else if (from > i) l.from = String(from - 1);
	}
}

export const needsLater = (d: Draft) => d.legs.some((l) => l.instrument !== 'stock' && l.later);

export type Built = { ok: true; body: Body } | { ok: false; field: string };

const number = (s: string) => {
	const n = Number(s.trim().replace(',', '.'));
	return s.trim() === '' || !Number.isFinite(n) ? undefined : n;
};

/** The request of the form, or the first field it cannot read. */
export function bodyOf(d: Draft): Built {
	const legs: LegBody[] = [];
	for (const [i, l] of d.legs.entries()) {
		const field = `template.legs.${i}`;
		const ratio = number(l.ratio);
		if (ratio === undefined || !Number.isInteger(ratio)) return { ok: false, field: `${field}.ratio` };
		if (l.instrument === 'stock') {
			legs.push({ side: l.side, instrument: 'stock', ratio });
			continue;
		}
		const out: LegBody = { side: l.side, instrument: l.instrument, ratio, strike: l.strike };
		if (l.strike !== 'atm') {
			const value = number(l.value || (l.strike === 'from_leg' ? '0' : ''));
			if (value === undefined) return { ok: false, field: `${field}.value` };
			out.value = inPercent(l.strike) ? Math.round(value * 100) / 10000 : value;
		}
		if (l.strike === 'from_leg') {
			const from = number(l.from);
			if (from === undefined) return { ok: false, field: `${field}.from` };
			out.from = from;
		}
		if (l.later) out.later = true;
		legs.push(out);
	}
	const window = (a: string, b: string, c: string) => {
		const [nearest, typical, farthest] = [a, b, c].map(number);
		return nearest === undefined || typical === undefined || farthest === undefined
			? undefined
			: { nearest, typical, farthest };
	};
	const expiry = window(d.expiryNearest, d.expiryTypical, d.expiryFarthest);
	if (!expiry) return { ok: false, field: 'template.expiry' };
	const template: Template = { legs, expiry };
	if (needsLater(d)) {
		const later = window(d.laterNearest, d.laterTypical, d.laterFarthest);
		if (!later) return { ok: false, field: 'template.later_expiry' };
		template.later_expiry = later;
	}
	if (d.regimes.length) template.regimes = d.regimes;
	if (d.brackets.length) template.iv_brackets = d.brackets;
	if (d.direction) template.direction = d.direction;
	if (d.beforeResults) template.before_results = true;
	for (const [key, value] of [
		['take_profit', d.takeProfit],
		['stop_loss', d.stopLoss]
	] as const) {
		if (value.trim() === '') continue;
		const n = number(value);
		if (n === undefined) return { ok: false, field: `template.${key}` };
		template[key] = n / 100;
	}
	if (d.exitSessions.trim() !== '') {
		const n = number(d.exitSessions);
		if (n === undefined) return { ok: false, field: 'template.exit_sessions' };
		template.exit_sessions = n;
	}
	const body: Body = { name: d.name.trim(), enabled: d.enabled, template };
	if (d.description.trim()) body.description = d.description.trim();
	return { ok: true, body };
}
