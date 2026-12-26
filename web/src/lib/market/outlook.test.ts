import { expect, it } from 'vitest';
import { outlookLines } from './outlook.ts';

it('tells the aim, whether the chart agrees and when to enter', () => {
	expect(
		outlookLines({
			aim: 'fast_up',
			fit: 'for',
			reason: 'unconfirmed',
			now: false,
			trigger: { kind: 'confirm_above', price: 41.21, wins: 14, cases: 29 }
		})
	).toEqual({
		aim: 'Aims at: fast rise',
		fit: 'For the chart: turn not confirmed yet',
		timing:
			'Wait for a close above 41.21, which confirms the reading. Before: 14 of 29 reached the target first (the past, not a forecast).'
	});
	expect(outlookLines({ aim: 'sideways', fit: 'for', reason: 'mid_range', now: true })).toEqual({
		aim: 'Aims at: sideways',
		fit: 'For the chart: middle of the range',
		timing: 'Can enter now.'
	});
	expect(outlookLines({ aim: 'up', fit: 'against', reason: 'below_average', now: false }).timing).toBe(
		'Wait: the chart shows no clear trigger.'
	);
});
