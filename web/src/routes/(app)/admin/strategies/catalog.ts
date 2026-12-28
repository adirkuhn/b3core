import type { Schemas } from '#lib/api/client.ts';
import { isKey, t } from '#lib/i18n/i18n.svelte.ts';
import { structureName } from '#lib/market/strategies.svelte.ts';
import { formatDay, formatShare } from '#lib/i18n/format.ts';

type Strategy = Schemas['CatalogStrategy'];
type Family = Strategy['family'];

/** The order of the page, as the contract lists the families. */
const order: Family[] = ['directional', 'income', 'volatility', 'rate', 'lines', 'calendars', 'custom'];

/** Groups the strategies by family, keeping the order of each family. */
export function familiesOf(strategies: Strategy[]): { family: Family; strategies: Strategy[] }[] {
	return order
		.map((family) => ({ family, strategies: strategies.filter((s) => s.family === family) }))
		.filter((g) => g.strategies.length > 0);
}

/** The name of a strategy in the language of the page. */
export const nameOf = (s: Strategy) => s.custom?.name ?? structureName(s.structure);

/** Tells a strategy whose name or key contains the search. */
export function matches(s: Strategy, search: string): boolean {
	const q = search.trim().toLowerCase();
	return q === '' || nameOf(s).toLowerCase().includes(q) || s.structure.includes(q.replaceAll(' ', '_'));
}

/** The values an admin chose, by key. */
export function chosen(s: Strategy): Record<string, number> {
	return Object.fromEntries(s.parameters.flatMap((p) => (p.value === undefined ? [] : [[p.key, p.value]])));
}

type Parameter = Strategy['parameters'][number];

/** A share is typed in percent; the other kinds as they are. */
export const toField = (p: Parameter, n: number) => (p.kind === 'share' ? tidy(n * 100) : tidy(n));
export const fromField = (p: Parameter, text: string) =>
	p.kind === 'share' ? Number(text) / 100 : Number(text);

function tidy(n: number): string {
	return String(Math.round(n * 1e6) / 1e6);
}

/** The unit shown beside a value of a parameter. */
export function unitOf(p: Parameter): string {
	switch (p.kind) {
		case 'share':
			return '%';
		case 'ratio':
			return '×';
		case 'sessions':
			return ` ${t('strategies.unit.sessions')}`;
		case 'days':
			return ` ${t('strategies.unit.days')}`;
		default:
			return '';
	}
}

/** The name of a parameter in the language of the page, its key if unknown. */
export const labelOf = (p: Parameter) => {
	const key = `strategies.param.${p.key}`;
	return isKey(key) ? t(key) : p.key;
};

/** What the engine did with a strategy, in a line; empty without a record. */
export function recordOf(s: Strategy): string {
	const r = s.record;
	if (!r) return '';
	const ideas =
		r.ideas > 0 && r.session
			? t('strategies.record_ideas', { n: r.ideas, day: formatDay(r.session) })
			: t('strategies.record_no_ideas');
	const past =
		r.settled > 0
			? t('strategies.record_won', { share: formatShare(r.won / r.settled), n: r.settled })
			: t('strategies.record_unsettled');
	return `${ideas} · ${past}`;
}
