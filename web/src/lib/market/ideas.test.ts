import { describe, expect, it } from 'vitest';
import type { Schemas } from '#lib/api/client.ts';
import { engineStructures, isEngineStructure, oddsOf, sortByOdds, type Odds } from './ideas.ts';

describe('engine structures', () => {
	it('lists the structures of the engine, not one built by hand', () => {
		expect(engineStructures).toContain('iron_condor');
		expect(engineStructures).not.toContain('custom');
		expect(isEngineStructure('time_slide')).toBe(true);
		expect(isEngineStructure('custom')).toBe(false);
		expect(isEngineStructure('custom_abcdefgh')).toBe(true);
		expect(isEngineStructure('toString')).toBe(false);
		expect(isEngineStructure(null)).toBe(false);
	});
});

describe('order by chance', () => {
	const idea = (id: string, chart: number, theory: number, rate?: number) =>
		({
			id,
			prob_chart: chart,
			prob_theoretical: theory,
			...(rate === undefined
				? {}
				: { prob_historical: { rate, wins: 1, cases: 20, scope: 'same_situation' } })
		}) as Schemas['Suggestion'];
	const list = [
		idea('1', 0.9, 0.4),
		idea('2', 0.5, 0.7, 0.5),
		idea('3', 0.7, 0.7, 0.9),
		idea('4', 0.2, 0.55, 0.95)
	];

	it('puts the highest chance first, the others breaking ties, like the server', () => {
		const ids = (odds: Odds) => sortByOdds(list, odds).map((s) => s.id);
		expect(ids('theoretical')).toEqual(['3', '2', '4', '1']);
		expect(ids('historical')).toEqual(['4', '3', '2', '1']);
		expect(ids('chart')).toEqual(['1', '3', '2', '4']);
		expect(list[0]?.id).toBe('1');
	});

	it('reads only a known order from the query', () => {
		expect(oddsOf('chart', ['theoretical', 'chart'])).toBe('chart');
		expect(oddsOf('historical', ['theoretical', 'chart'])).toBeUndefined();
		expect(oddsOf(null, ['theoretical'])).toBeUndefined();
	});
});
