import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import {
	exitDays,
	exitRequest,
	firstDay,
	moneyFlow,
	nearestPoint,
	pricedLike,
	tableOf,
	unwindOrder
} from './exit.ts';

const legs: Schemas['Leg'][] = [
	{ side: 'sell', instrument: 'call', ticker: 'ABCDA168', strike: 168, price: 1.78, quantity: 1 },
	{ side: 'buy', instrument: 'call', ticker: 'ABCDA174', strike: 174, price: 0.38, quantity: 10 },
	{ side: 'sell', instrument: 'call', ticker: 'ABCDA176', strike: 176, price: 0.22, quantity: 10 },
	{
		side: 'buy',
		instrument: 'call',
		ticker: 'ABCDA181',
		strike: 181,
		price: 0.08,
		quantity: 1,
		expiry: '2027-02-19'
	}
];
const point = (price: number, values = [8.58, 3.52, 2.33, 0.74]): Schemas['ExitPoint'] => ({
	price,
	legs: values,
	profit: 4.16,
	profit_at_expiry: 12.1,
	fees: 0.1
});

it('asks for the exit of the legs as they were priced, without their tickers', () => {
	const idea = { structure: 'monster_slide', expiry: '2027-01-15', legs } as Schemas['Suggestion'];
	const body = exitRequest(idea, { spot: 164.5, day: '2026-12-30' }, '2027-01-08');
	expect(body).toMatchObject({
		structure: 'monster_slide',
		spot: 164.5,
		date: '2026-12-30',
		day: '2027-01-08',
		expiry: '2027-01-15'
	});
	expect(body.legs[0]).toEqual({ side: 'sell', instrument: 'call', strike: 168, price: 1.78, quantity: 1 });
	expect(body.legs[3]?.expiry).toBe('2027-02-19');
});

it('buys back what was sold before it sells what was bought', () => {
	expect(unwindOrder(legs).map((i) => legs[i]?.ticker)).toEqual([
		'ABCDA168',
		'ABCDA176',
		'ABCDA174',
		'ABCDA181'
	]);
});

it('tells what is paid and received to unwind', () => {
	const flow = moneyFlow(legs, point(176), 50);
	expect(flow.pay).toBeCloseTo(1594);
	expect(flow.receive).toBeCloseTo(1797);
});

it('starts on the last session to unwind, or on the expiry when it is past', () => {
	const at = (exit_by: string | undefined, today: string) =>
		firstDay({ expiry: '2027-01-15', plan: exit_by ? { exit_by } : undefined }, '2026-12-30', today);
	expect(at('2027-01-08', '2026-12-30')).toBe('2027-01-08');
	expect(at('2027-01-08', '2027-01-11')).toBe('2027-01-15');
	expect(at(undefined, '2026-12-30')).toBe('2027-01-15');
});

it('offers no day that is gone', () => {
	expect(exitDays(['2026-12-30', '2027-01-04', '2027-01-15'], '2027-01-04')).toEqual([
		'2027-01-04',
		'2027-01-15'
	]);
});

it('finds the closest price and lists the strikes with the price chosen', () => {
	const points = Array.from({ length: 101 }, (_, i) => point(140 + i / 2));
	expect(nearestPoint(points, 176.2)).toBe(72);
	const rows = tableOf(points, legs, [164.5], 71).map((i) => points[i]?.price);
	expect(rows).toEqual(expect.arrayContaining([164.5, 168, 174, 175.5, 176, 181]));
	expect(rows).toEqual([...rows].sort((a, b) => (a ?? 0) - (b ?? 0)));
	expect(new Set(rows).size).toBe(rows.length);
});

it('knows when the legs were priced again', () => {
	expect(
		pricedLike(
			legs,
			legs.map((l) => ({ ...l }))
		)
	).toBe(true);
	expect(
		pricedLike(
			legs,
			legs.map((l) => ({ ...l, price: 1 }))
		)
	).toBe(false);
});
