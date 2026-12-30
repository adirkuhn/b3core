import type { Schemas } from '#lib/api/client.ts';
import { formatMoney } from '#lib/i18n/format.ts';

type Leg = Schemas['Leg'];
type Point = Schemas['ExitPoint'];

/** When the legs were priced, and the price of the share then. */
export type Priced = { spot: number; day: string };

/** The body that asks what the legs would be worth on a day. */
export function exitRequest(
	idea: Pick<Schemas['Suggestion'], 'structure' | 'expiry' | 'legs'>,
	priced: Priced,
	day: string
): Schemas['ExitRequest'] {
	return {
		structure: idea.structure,
		spot: priced.spot,
		date: priced.day,
		day,
		expiry: idea.expiry,
		legs: idea.legs.map((l) => ({
			side: l.side,
			instrument: l.instrument,
			price: l.price,
			quantity: l.quantity ?? 1,
			...(l.strike !== undefined && { strike: l.strike }),
			...(l.expiry !== undefined && { expiry: l.expiry })
		}))
	};
}

/** The places of the legs in the order to unwind: what was sold is bought back first, so that nothing is left uncovered. */
export const unwindOrder = (legs: Leg[]): number[] =>
	[...legs.keys()].sort((a, b) => Number(legs[a]?.side === 'buy') - Number(legs[b]?.side === 'buy') || a - b);

/** The money paid to buy back what was sold, and received for what was bought. */
export function moneyFlow(legs: Leg[], point: Point, units: number): { pay: number; receive: number } {
	const flow = { pay: 0, receive: 0 };
	legs.forEach((l, i) => {
		flow[l.side === 'sell' ? 'pay' : 'receive'] += (point.legs[i] ?? 0) * (l.quantity ?? 1) * units;
	});
	return flow;
}

/** The day to start on: the last session of the plan, unless it is gone. */
export function firstDay(
	idea: { expiry: string; plan?: { exit_by: string } | undefined },
	pricedOn: string,
	today: string
): string {
	const by = idea.plan?.exit_by;
	return by && by >= today && by >= pricedOn && by <= idea.expiry ? by : idea.expiry;
}

/** The days still to come. */
export const exitDays = (days: string[], today: string) => days.filter((d) => d >= today);

/** The place of the point closest to a price. */
export function nearestPoint(points: Point[], price: number): number {
	let best = 0;
	points.forEach((p, i) => {
		if (Math.abs(p.price - price) < Math.abs((points[best]?.price ?? Infinity) - price)) best = i;
	});
	return best;
}

const fewestRows = 7;

/** The places of the prices to list: the strikes, other prices that matter and the one chosen, filled in evenly. */
export function tableOf(points: Point[], legs: Leg[], others: number[], chosen: number): number[] {
	const places = new Set([chosen]);
	for (const price of [...legs.flatMap((l) => l.strike ?? []), ...others])
		places.add(nearestPoint(points, price));
	for (let i = 1; places.size < Math.min(fewestRows, points.length) && i < fewestRows; i++) {
		places.add(Math.round((i * (points.length - 1)) / fewestRows));
	}
	return [...places].sort((a, b) => a - b);
}

/** Whether two readings of an idea have the same prices. */
export const pricedLike = (a: Leg[], b: Leg[]) =>
	a.length === b.length && a.every((l, i) => l.ticker === b[i]?.ticker && l.price === b[i]?.price);

/** Money with its sign, which tells a gain from a loss without colour. */
export function signedMoney(n: number): string {
	const cents = Math.round(n * 100) / 100;
	if (cents === 0) return formatMoney(0);
	return cents < 0 ? `−${formatMoney(-cents)}` : `+${formatMoney(cents)}`;
}
