import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { formatPrice } from './format.ts';

export type OutlookLines = { aim: string; fit: string; timing: string };

/** The outlook of an idea in three lines: its aim, the chart, and when to enter. */
export function outlookLines(o: Schemas['Outlook']): OutlookLines {
	// A position that pays the same at every price does not need the chart.
	const fit = o.aim === 'any' ? t('outlook.fit.any') : t(`outlook.fit.${o.fit}`);
	let timing: string;
	if (o.now) timing = t('outlook.now');
	else if (!o.trigger) timing = t('outlook.no_trigger');
	else {
		timing = t(`outlook.trigger.${o.trigger.kind}`, { price: formatPrice(o.trigger.price) });
		if (o.trigger.cases) timing += t('outlook.before', { wins: o.trigger.wins ?? 0, cases: o.trigger.cases });
	}
	return {
		aim: t('outlook.aim', { aim: t(`outlook.aim.${o.aim}`) }),
		fit: o.reason && o.aim !== 'any' ? `${fit}: ${t(`outlook.reason.${o.reason}`)}` : fit,
		timing
	};
}
