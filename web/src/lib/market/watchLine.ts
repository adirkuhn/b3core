import type { Schemas } from '#lib/api/client.ts';
import { formatDecimal, formatPrice } from '#lib/i18n/format.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';

/** The plan of a decision in one line: what confirms it, where it aims and where it fails. */
export function watchLine(watch: Schemas['Watch'], direction: 'bullish' | 'bearish'): string {
	const parts = [
		t(direction === 'bullish' ? 'watch_line.confirm_above' : 'watch_line.confirm_below', {
			price: formatPrice(watch.confirm)
		}),
		t('watch_line.target', { price: formatPrice(watch.target) })
	];
	if (watch.stop !== undefined) parts.push(t('watch_line.stop', { price: formatPrice(watch.stop) }));
	if (watch.reward_risk !== undefined) parts.push(`${formatDecimal(watch.reward_risk)} : 1`);
	return parts.join(', ');
}
