import { expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { watchLine } from './watchLine.ts';

const watch = {
	confirm: 41.21,
	target: 42.15,
	projected: false,
	stop: 38.73,
	reward_risk: 0.5,
	pace: 1,
	turns: [],
	rsi: 44
} as Schemas['Watch'];

it('tells the plan in one line', () => {
	expect(watchLine(watch, 'bullish')).toBe('Confirms above 41.21, target 42.15, stop 38.73, 0.5 : 1');
	expect(watchLine({ ...watch, stop: undefined, reward_risk: undefined }, 'bearish')).toBe(
		'Confirms below 41.21, target 42.15'
	);
});
