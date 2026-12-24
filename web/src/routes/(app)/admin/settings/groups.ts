import type { Schemas } from '#lib/api/client.ts';

export type Group = Schemas['Setting']['group'] | 'other';
export type Kind = Schemas['Setting']['kind'];

/** The order of the screen, which is also the order of the contract. */
export const groupOrder: Group[] = [
	'history',
	'schedule',
	'quotes',
	'chart',
	'strategy',
	'screener',
	'alerts',
	'api',
	'site',
	'other'
];

/** The settings by group, in the order of the screen. Empty groups are left out. */
export function groupSettings(
	settings: Schemas['Setting'][]
): { group: Group; settings: Schemas['Setting'][] }[] {
	return groupOrder
		.map((group) => ({
			group,
			settings: settings.filter((s) => (groupOrder.includes(s.group) ? s.group : 'other') === group)
		}))
		.filter((g) => g.settings.length > 0);
}

// Rounding keeps 0.07 * 100 from showing as 7.000000000000001.
const tidy = (n: number) => String(Number(n.toPrecision(12)));

/** A share is typed as a percentage: 0.25 shows as 25. */
export function toInput(kind: Kind, value: string): string {
	if (kind !== 'share' || value === '') return value;
	return tidy(Number(value) * 100);
}

/** The value as the API takes it: 25% is stored as 0.25. */
export function fromInput(kind: Kind, value: string): string {
	if (kind !== 'share' || value === '') return value;
	return tidy(Number(value) / 100);
}

/** The bounds as typed in the field. */
export const inputBound = (kind: Kind, n: number | undefined) =>
	n === undefined ? undefined : kind === 'share' ? Number(toInput(kind, String(n))) : n;
