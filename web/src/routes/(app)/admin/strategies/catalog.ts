import type { Schemas } from '#lib/api/client.ts';
import { t } from '#lib/i18n/i18n.svelte.ts';

type Strategy = Schemas['CatalogStrategy'];
type Family = Strategy['family'];

/** The order of the page, as the contract lists the families. */
const order: Family[] = ['directional', 'income', 'volatility', 'rate', 'lines', 'calendars'];

/** Groups the strategies by family, keeping the order of each family. */
export function familiesOf(strategies: Strategy[]): { family: Family; strategies: Strategy[] }[] {
	return order
		.map((family) => ({ family, strategies: strategies.filter((s) => s.family === family) }))
		.filter((g) => g.strategies.length > 0);
}

/** The name of a strategy in the language of the page. */
export const nameOf = (s: Strategy) => t(`structure.${s.structure}`);

/** Tells a strategy whose name or key contains the search. */
export function matches(s: Strategy, search: string): boolean {
	const q = search.trim().toLowerCase();
	return q === '' || nameOf(s).toLowerCase().includes(q) || s.structure.includes(q.replaceAll(' ', '_'));
}

/** The values an admin chose, by key. */
export function chosen(s: Strategy): Record<string, number> {
	return Object.fromEntries(s.parameters.flatMap((p) => (p.value === undefined ? [] : [[p.key, p.value]])));
}
