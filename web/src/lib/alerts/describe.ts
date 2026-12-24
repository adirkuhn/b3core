import type { Schemas } from '#lib/api/client.ts';
import { formatDay, formatPrice } from '#lib/i18n/format.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';

/** A net price in words: money received is a credit. */
export function netPrice(cost: number): string {
	if (cost < 0) return t('alerts.credit', { value: formatPrice(-cost) });
	if (cost > 0) return t('alerts.debit', { value: formatPrice(cost) });
	return t('alerts.no_cost');
}

/** What a notification tells, in the language of the page. */
export function describeNotification(n: Schemas['Notification']): string {
	const day = formatDay(n.date);
	switch (n.kind) {
		case 'level_reached':
			return t(n.mark === 'sell_above' ? 'alerts.kind_sell' : 'alerts.kind_buy', {
				ticker: n.ticker,
				price: formatPrice(n.price ?? 0),
				level: formatPrice(n.level ?? 0),
				day
			});
		case 'idea_new':
		case 'entry_reached': {
			const values = {
				ticker: n.ticker,
				structure: n.structure ? t(`structure.${n.structure}`) : '',
				expiry: n.expiry ? formatDay(n.expiry) : '',
				cost: netPrice(n.cost ?? 0),
				day
			};
			return n.kind === 'idea_new'
				? t('alerts.kind_idea', values)
				: t('alerts.kind_entry', { ...values, target: netPrice(n.level ?? 0) });
		}
	}
	const values = {
		ticker: n.ticker,
		setup: n.setup ? t(`setup.${n.setup}`) : '',
		direction: n.direction ? t(`signals.${n.direction}`).toLowerCase() : '',
		day
	};
	if (n.kind === 'confirmed' && n.confirmed_on) {
		return t('alerts.kind_confirmed', {
			...values,
			confirmed: formatDay(n.confirmed_on),
			level: formatPrice(n.level ?? 0)
		});
	}
	return n.level === undefined
		? t('alerts.kind_detected_plain', values)
		: t('alerts.kind_detected', { ...values, level: formatPrice(n.level) });
}
