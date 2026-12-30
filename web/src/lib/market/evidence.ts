import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { formatDecimal, formatPrice, formatWhole } from '#lib/i18n/format.ts';

type Outlook = Schemas['Outlook'];
type Condition = Schemas['EntryCondition'];

/** The side an idea wants, or undefined for one that follows no direction. */
export function wantedSide(outlook: Outlook): 'up' | 'down' | undefined {
	if (outlook.aim === 'up' || outlook.aim === 'fast_up') return 'up';
	if (outlook.aim === 'down' || outlook.aim === 'fast_down') return 'down';
	return undefined;
}

/** The rules of the entry, only when the chart reads the side the idea wants. */
export function entryConditions(outlook: Outlook): Condition[] {
	return outlook.fit === 'for' && wantedSide(outlook) ? (outlook.evidence?.conditions ?? []) : [];
}

/** Why the idea can be entered now, in one line. */
export function reasonLine(outlook: Outlook): string | undefined {
	const conditions = entryConditions(outlook);
	const regime = outlook.evidence?.regime;
	if (!outlook.now || !regime || conditions.length === 0) return undefined;
	const parts = conditions.map((c) =>
		c.name === 'trend' ? t(`regime.${regime}`) : t(`condition.short.${c.name}`)
	);
	const last = parts.pop();
	const text = parts.length
		? t('condition.join', { first: parts.join(', '), last: last ?? '' })
		: (last ?? '');
	return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

/** The value of a condition against its limit. */
export function conditionValue(c: Condition): string {
	switch (c.name) {
		case 'trend':
			return t('condition.checks', { value: formatWhole(c.value), limit: formatWhole(c.limit) });
		case 'rsi_not_overbought':
		case 'rsi_not_oversold':
			return formatDecimal(c.value);
		default:
			return t('condition.against', { value: formatPrice(c.value), limit: formatPrice(c.limit) });
	}
}

export const conditionLabel = (c: Condition): string =>
	t(`condition.${c.name}`, { limit: formatWhole(c.limit) });

export type Sign = { key: string; name: string; now: string; stronger: string };

/** What to follow after an entry, or before one: what each sign says now, and what would make it stronger. */
export function signsToFollow(outlook: Outlook): Sign[] {
	const { evidence } = outlook;
	const watch = evidence?.watch;
	const side = wantedSide(outlook);
	if (!evidence || !watch || !side || outlook.fit !== 'for') return [];
	const up = side === 'up';
	const signs: Sign[] = [
		{
			key: 'close',
			name: t('follow.close'),
			now: formatPrice(evidence.price),
			stronger: t(up ? 'follow.close_above' : 'follow.close_below', { price: formatPrice(watch.confirm) })
		}
	];
	if (watch.volume_ratio !== undefined) {
		signs.push({
			key: 'volume',
			name: t('follow.volume'),
			now: t('follow.volume_now', { ratio: formatDecimal(watch.volume_ratio) }),
			stronger: t('follow.volume_high', { ratio: formatDecimal(1.5) })
		});
	}
	signs.push({
		key: 'rsi',
		name: t('follow.rsi'),
		now: formatDecimal(watch.rsi),
		stronger: t(up ? 'follow.rsi_up' : 'follow.rsi_down')
	});
	for (const turn of watch.turns) {
		const weekly = turn.horizon === 'long';
		signs.push({
			key: turn.horizon,
			name: t('follow.trend', { horizon: t(`horizon.${turn.horizon}`) }),
			now: t('follow.against'),
			stronger: t(
				weekly
					? up
						? 'follow.weekly_above'
						: 'follow.weekly_below'
					: up
						? 'follow.close_above'
						: 'follow.close_below',
				{ price: formatPrice(turn.price) }
			)
		});
	}
	return signs;
}
