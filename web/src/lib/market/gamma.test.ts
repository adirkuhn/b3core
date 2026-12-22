import { expect, it } from 'vitest';
import { gammaPlace } from './gamma.ts';

const levels = {
	call_wall: 44,
	put_wall: 36,
	flip: 39,
	max_pain: 40,
	max_pain_expiry: '2027-01-15',
	net: 100,
	containment: true
};

it('places the price between, above or below the walls', () => {
	expect(gammaPlace(levels, 40)).toBe('between');
	expect(gammaPlace(levels, 45)).toBe('above_call');
	expect(gammaPlace(levels, 35)).toBe('below_put');
	// On a wall counts as at it, not past it.
	expect(gammaPlace(levels, 44)).toBe('between');
});
