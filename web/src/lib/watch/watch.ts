/** Reads a price typed with a comma or a point. Empty is none; anything else is NaN. */
export function parsePrice(text: string): number | undefined {
	const trimmed = text.trim();
	if (trimmed === '') return undefined;
	if (!/^\d+([.,]\d+)?$/.test(trimmed)) return NaN;
	return Number(trimmed.replace(',', '.'));
}

export type Side = 'credit' | 'debit';

/** The net price the API keeps: money received is negative. */
export const toTarget = (value: number, side: Side) => (side === 'credit' ? -value : value);

export function fromTarget(target: number): { value: number; side: Side } {
	return target < 0 ? { value: -target, side: 'credit' } : { value: target, side: 'debit' };
}

/** An idea reaches an entry when it costs no more. */
export const reached = (entry: { target: number; idea?: { cost: number } }) =>
	entry.idea !== undefined && entry.idea.cost <= entry.target;

/** How far a close is from a level, as a share of the level. */
export const distance = (close: number, level: number | undefined) =>
	level === undefined || level <= 0 ? undefined : close / level - 1;
