import type { Schemas } from '#lib/api/client.ts';
import { formatDay, formatMoney, formatPrice, formatTime } from '#lib/i18n/format.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { structureName } from '#lib/market/strategies.svelte.ts';

/** A net price in words: money received is a credit. */
export function netPrice(cost: number): string {
	if (cost < 0) return t('alerts.credit', { value: formatPrice(-cost) });
	if (cost > 0) return t('alerts.debit', { value: formatPrice(cost) });
	return t('alerts.no_cost');
}

/** Where a notification leads: the trade in the journal, or the share. */
export function notificationLink(n: Schemas['Notification']): string {
	return n.trade_id
		? `/journal#trade-${encodeURIComponent(n.trade_id)}`
		: `/assets/${encodeURIComponent(n.ticker)}`;
}

function describeTrade(n: Schemas['Notification'], day: string): string {
	const structure = n.structure ? structureName(n.structure) : '';
	const values = { ticker: n.ticker, structure, day };
	switch (n.kind) {
		case 'stop_reached':
			return t('alerts.kind_stop', {
				...values,
				loss: formatMoney(-(n.price ?? 0)),
				level: formatMoney(n.level ?? 0)
			});
		case 'target_reached':
			return t('alerts.kind_target', {
				...values,
				gain: formatMoney(n.price ?? 0),
				level: formatMoney(n.level ?? 0)
			});
		case 'manage_point':
			return t('alerts.kind_manage', {
				...values,
				level: formatPrice(n.level ?? 0),
				price: formatPrice(n.price ?? 0)
			});
		case 'roll_due':
			return t('alerts.kind_roll', {
				...values,
				leg: n.leg ?? '',
				expiry: n.expiry ? formatDay(n.expiry) : '',
				price: formatPrice(n.price ?? 0),
				level: formatPrice(n.level ?? 0),
				quantity: String(n.quantity ?? 0)
			});
	}
	return t(n.direction === 'bearish' ? 'alerts.kind_mesh_down' : 'alerts.kind_mesh_up', {
		...values,
		price: formatPrice(n.price ?? 0),
		level: formatPrice(n.level ?? 0)
	});
}

/** Names the prices of a notification of the session: delayed or from MetaTrader 5. */
export function notificationSource(n: Schemas['Notification']): string | undefined {
	if (!n.quoted_at || !n.source) return undefined;
	const time = formatTime(n.quoted_at);
	if (n.source === 'mt5') return t('alerts.source_mt5', { time });
	if (n.source === 'profit') return t('alerts.source_profit', { time });
	return t('alerts.source_b3', { time });
}

/** What a notification tells, in the language of the page. */
export function describeNotification(n: Schemas['Notification']): string {
	const day = formatDay(n.date);
	switch (n.kind) {
		case 'stop_reached':
		case 'target_reached':
		case 'manage_point':
		case 'roll_due':
		case 'mesh_step':
			return describeTrade(n, day);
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
				structure: n.structure ? structureName(n.structure) : '',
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
	if (n.kind === 'previewed') {
		return t('alerts.kind_previewed', {
			...values,
			price: formatPrice(n.price ?? 0),
			level: formatPrice(n.level ?? 0)
		});
	}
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
