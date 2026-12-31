import type { Schemas } from '#lib/api/client.ts';
import { formatDecimal, formatPrice } from '#lib/i18n/format.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';

export const swingSetups = [
	'trend',
	'range_edge',
	'reversal',
	'bollinger_reentry',
	'rsi_early_breakout',
	'rsi_divergence',
	'false_breakout'
] as const satisfies readonly Schemas['SwingSetup'][];

export type SwingQuery = { direction?: Schemas['SwingIdea']['direction']; setup?: Schemas['SwingSetup'] };

/** The filter of the address, without what the server would refuse. */
export function swingQuery(params: URLSearchParams): SwingQuery {
	const direction = params.get('direction');
	const setup = swingSetups.find((s) => s === params.get('setup'));
	return {
		...((direction === 'bullish' || direction === 'bearish') && { direction }),
		...(setup && { setup })
	};
}

/** The name of a setup; those of the decision depend on the side. */
export function setupLabel(setup: Schemas['SwingSetup'], direction: 'bullish' | 'bearish'): string {
	switch (setup) {
		case 'trend':
		case 'range_edge':
		case 'reversal':
			return t(`swing.setup.${setup}.${direction}`);
		default:
			return t(`setup.${setup}`);
	}
}

/** What the setup means, in a sentence. */
export function setupHelp(setup: Schemas['SwingSetup'], direction: 'bullish' | 'bearish'): string {
	switch (setup) {
		case 'trend':
		case 'range_edge':
		case 'reversal':
			return t(`swing.setup.${setup}.${direction}.help`);
		default:
			return t(`setup.${setup}.help`);
	}
}

/** Why a share has no idea. */
export function missingText(m: Schemas['SwingMissing']): string {
	const setup = m.setup && m.direction ? setupLabel(m.setup, m.direction) : '';
	switch (m.cause) {
		case 'losing':
			return t('swing.missing.losing', { setup });
		case 'little_reward':
			return t('swing.missing.little_reward', { setup });
		case 'far_stop':
			return t('swing.missing.far_stop', { setup });
		case 'short_history':
			return t('swing.missing.short_history');
		case 'not_read':
			return t('swing.missing.not_read');
	}
	const price = m.trigger === undefined ? undefined : formatPrice(m.trigger);
	if (price !== undefined) {
		if (m.reason === 'overbought') return t('swing.wait.overbought', { price });
		if (m.reason === 'oversold') return t('swing.wait.oversold', { price });
		if (m.reason === 'weak_support') return t('swing.wait.weak_support', { price });
		if (m.reason === 'weak_resistance') return t('swing.wait.weak_resistance', { price });
		if (m.direction === 'bullish') return t('swing.wait.above', { price });
		if (m.direction === 'bearish') return t('swing.wait.below', { price });
	}
	return t(m.reason === 'little_room' ? 'swing.wait.little_room' : 'swing.wait.middle');
}

/** The value of a sign, and what it is read against. */
export function signValue(s: Schemas['SwingSign'], direction: 'bullish' | 'bearish'): string {
	switch (s.name) {
		case 'sma20':
		case 'sma200':
			return t('condition.against', { value: formatPrice(s.value), limit: formatPrice(s.limit) });
		case 'rsi':
			return t(direction === 'bullish' ? 'swing.sign.rsi_up' : 'swing.sign.rsi_down', {
				value: formatDecimal(s.value)
			});
		default:
			return t(`swing.sign.${s.name}_value`, {
				value: formatDecimal(s.value),
				limit: formatDecimal(s.limit)
			});
	}
}
