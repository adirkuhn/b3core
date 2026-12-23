import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { canDust } from './legs.ts';

const leg: Schemas['TradeLeg'] = {
	position: 1,
	side: 'sell',
	instrument: 'put',
	ticker: 'ABCDM380',
	expiry: '2027-01-15',
	quantity: 100,
	entry_price: 1,
	dust: false
};

it('lets an option turn to dust from its expiry on', () => {
	expect(canDust(leg, '2027-01-14')).toBe(false);
	expect(canDust(leg, '2027-01-15')).toBe(true);
	expect(canDust({ ...leg, exit_day: '2027-01-10', exit_price: 0.1 }, '2027-01-20')).toBe(false);
	expect(canDust({ ...leg, instrument: 'stock' }, '2027-01-20')).toBe(false);
});
