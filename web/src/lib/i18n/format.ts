import { i18n, type Locale } from './i18n.svelte.ts';

// Intl formatters are slow to build, so each is made once per language.
function cached<T>(make: (locale: Locale) => T): () => T {
	const made = new Map<Locale, T>();
	return () => {
		const locale = i18n.locale;
		let value = made.get(locale);
		if (!value) made.set(locale, (value = make(locale)));
		return value;
	};
}

const price = cached((l) => new Intl.NumberFormat(l, { minimumFractionDigits: 2, maximumFractionDigits: 2 }));
const money = cached((l) => new Intl.NumberFormat(l, { style: 'currency', currency: 'BRL' }));
const whole = cached((l) => new Intl.NumberFormat(l, { maximumFractionDigits: 0 }));
const decimal = cached((l) => new Intl.NumberFormat(l, { maximumFractionDigits: 1 }));
const compact = cached((l) => new Intl.NumberFormat(l, { notation: 'compact', maximumFractionDigits: 1 }));
const compactMoney = cached(
	(l) =>
		new Intl.NumberFormat(l, {
			style: 'currency',
			currency: 'BRL',
			notation: 'compact',
			maximumFractionDigits: 1
		})
);
const share = cached((l) => new Intl.NumberFormat(l, { style: 'percent', maximumFractionDigits: 0 }));
const precise = cached(
	(l) => new Intl.NumberFormat(l, { style: 'percent', minimumFractionDigits: 1, maximumFractionDigits: 1 })
);
const day = cached((l) => new Intl.DateTimeFormat(l, { dateStyle: 'medium', timeZone: 'UTC' }));
const shortDay = cached(
	(l) => new Intl.DateTimeFormat(l, { day: 'numeric', month: 'short', timeZone: 'UTC' })
);
const moment = cached((l) => new Intl.DateTimeFormat(l, { dateStyle: 'short', timeStyle: 'medium' }));
// The exchange works in São Paulo, so its times are told there, with the zone.
const marketMoment = cached(
	(l) =>
		new Intl.DateTimeFormat(l, {
			dateStyle: 'short',
			timeStyle: 'short',
			timeZone: 'America/Sao_Paulo'
		})
);
const shortMarketMoment = cached(
	(l) =>
		new Intl.DateTimeFormat(l, {
			day: '2-digit',
			month: '2-digit',
			hour: '2-digit',
			minute: '2-digit',
			hourCycle: 'h23',
			timeZone: 'America/Sao_Paulo'
		})
);
const marketTime = cached(
	(l) =>
		new Intl.DateTimeFormat(l, {
			hour: '2-digit',
			minute: '2-digit',
			hourCycle: 'h23',
			timeZone: 'America/Sao_Paulo'
		})
);
const marketZone = cached(
	(l) => new Intl.DateTimeFormat(l, { timeZone: 'America/Sao_Paulo', timeZoneName: 'short' })
);

export const formatPrice = (n: number) => price().format(n);
export const formatMoney = (n: number) => money().format(n);
export const formatWhole = (n: number) => whole().format(n);
export const formatDecimal = (n: number) => decimal().format(n);
/** Big amounts such as volumes: 3.6B, 3,6 bi. */
export const formatCompact = (n: number) => compact().format(n);
/** Big sums of money: R$ 3.6B, R$ 3,6 bi. */
export const formatCompactMoney = (n: number) => compactMoney().format(n);
export const formatShare = (n: number) => share().format(n);
export const formatPercent = (n: number) => precise().format(n);
/** A change with its sign, so that a fall is not told by colour alone: +1.5%, −0.8%. */
export function formatChange(n: number): string {
	const text = formatPercent(Math.abs(n));
	if (text === formatPercent(0)) return text;
	return `${n > 0 ? '+' : '−'}${text}`;
}
/** Days have no time zone, so they must not shift with the one of the reader. */
export const formatDay = (text: string) => day().format(new Date(`${text}T00:00:00Z`));
export const formatShortDay = (text: string) => shortDay().format(new Date(`${text}T00:00:00Z`));
/** The time in a moment as it was written, such as 10:05. */
export const formatClock = (at: string) => at.slice(11, 16);
/** The time of a moment at the exchange, in São Paulo: 12:42. */
export const formatTime = (at: string) => marketTime().format(new Date(at));
/** The day and the time in São Paulo, for a narrow column. */
export const formatShortMarketMoment = (at: string) => shortMarketMoment().format(new Date(at));

/** A moment at the exchange, with its zone: 22/12/2026, 15:05 BRT. */
export function formatMarketMoment(at: string): string {
	const date = new Date(at);
	const zone = marketZone()
		.formatToParts(date)
		.find((p) => p.type === 'timeZoneName')?.value;
	return `${marketMoment().format(date)}${zone ? ` ${zone}` : ''}`;
}
export const formatMoment = (at: string) => moment().format(new Date(at));
