import type { Schemas } from '#lib/api/client.ts';

const price = new Intl.NumberFormat(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const money = new Intl.NumberFormat(undefined, { style: 'currency', currency: 'BRL' });
const whole = new Intl.NumberFormat(undefined, { maximumFractionDigits: 0 });
const share = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 0 });
const precise = new Intl.NumberFormat(undefined, {
	style: 'percent',
	minimumFractionDigits: 1,
	maximumFractionDigits: 1
});
const day = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeZone: 'UTC' });

export const formatPrice = (n: number) => price.format(n);
export const formatMoney = (n: number) => money.format(n);
export const formatWhole = (n: number) => whole.format(n);
export const formatShare = (n: number) => share.format(n);
export const formatPercent = (n: number) => precise.format(n);
/** Days have no time zone, so they must not shift with the one of the reader. */
export const formatDay = (text: string) => day.format(new Date(`${text}T00:00:00Z`));

/** A net price is positive when paid and negative when received. */
export const formatNet = (n: number) => `${formatPrice(Math.abs(n))} ${n < 0 ? 'received' : 'paid'}`;

export const structures: Record<Schemas['Structure'], string> = {
	bull_call_spread: 'Bull call spread',
	bull_put_spread: 'Bull put spread',
	bear_put_spread: 'Bear put spread',
	bear_call_spread: 'Bear call spread',
	iron_condor: 'Iron condor',
	covered_call: 'Covered call',
	collar: 'Collar',
	long_straddle: 'Long straddle'
};

export const regimes: Record<Schemas['Regime'], string> = {
	uptrend: 'Uptrend',
	downtrend: 'Downtrend',
	range: 'Range',
	bullish_reversal: 'Bullish reversal',
	bearish_reversal: 'Bearish reversal'
};

export const scopes: Record<Schemas['HistoricalRate']['scope'], string> = {
	same_situation: 'same asset and season',
	any_season: 'same asset, any season',
	any_asset: 'any asset, any season'
};

/** Turns a code such as "strong_trend" into words. */
export function words(code: string): string {
	const text = code.replaceAll('_', ' ').replace(/\b(sma|rsi|adx|atr|di)(?=\d|\b)/g, (s) => s.toUpperCase());
	return text.charAt(0).toUpperCase() + text.slice(1);
}
