import type { Schemas } from '#lib/api/client.ts';
import { isCustom } from './strategies.svelte.ts';

type EngineStructure = Schemas['EngineStructure'];

// A record makes the compiler check that every structure of the contract is listed.
const listed: Record<EngineStructure, true> = {
	bull_call_spread: true,
	bull_put_spread: true,
	bear_put_spread: true,
	bear_call_spread: true,
	iron_condor: true,
	covered_call: true,
	collar: true,
	long_straddle: true,
	rate_trade: true,
	call_backspread: true,
	sigo: true,
	broken_wing_put: true,
	equity_butterfly: true,
	covered_strangle: true,
	covered_straddle: true,
	slide: true,
	monster_slide: true,
	leveraged_fence: true,
	hexabox: true,
	booster_vertical: true,
	booster_reverse: true,
	diagonal_booster: true,
	horizontal_call_booster: true,
	horizontal_put_booster: true,
	reverse_diagonal_booster: true,
	time_slide: true,
	slide_leao: true,
	put_backspread: true,
	fence: true,
	thl: true,
	thl_mesh: true,
	thl_straddle: true,
	thl_strangle: true,
	short_put: true,
	protected_short_call: true,
	itm_gut: true,
	covered_gut: true,
	leveraged_seagull: true,
	locked_seagull: true,
	tlad: true,
	atlas: true,
	strangle_long_put: true,
	box: true,
	pmcc: true,
	pmcp: true,
	short_strangle: true,
	short_straddle: true,
	long_strangle: true
};

/** The structures the engine suggests, in the order of the contract. */
export const engineStructures = Object.keys(listed) as EngineStructure[];

/** isEngineStructure tells whether a query value names one of them. */
export function isEngineStructure(value: string | null): value is EngineStructure {
	return value !== null && (Object.hasOwn(listed, value) || isCustom(value));
}

/** The chance by which ideas are listed, the highest first. */
export type Odds = 'theoretical' | 'historical' | 'chart';

const historical = (s: Schemas['Suggestion']) => s.prob_historical?.rate ?? -1;
const keys: Record<Odds, ((s: Schemas['Suggestion']) => number)[]> = {
	theoretical: [(s) => s.prob_theoretical, historical, (s) => s.prob_chart],
	historical: [historical, (s) => s.prob_theoretical, (s) => s.prob_chart],
	chart: [(s) => s.prob_chart, (s) => s.prob_theoretical, historical]
};

/** A sorted copy, by the same rule as the server: one chance first, the others break ties. */
export function sortByOdds(list: Schemas['Suggestion'][], odds: Odds): Schemas['Suggestion'][] {
	return list.toSorted((a, b) => {
		for (const key of keys[odds]) {
			const d = key(b) - key(a);
			if (d) return d;
		}
		return b.id.localeCompare(a.id);
	});
}

/** oddsOf reads an order of the query, only among those allowed. */
export function oddsOf<T extends string>(value: string | null, allowed: readonly T[]): T | undefined {
	return allowed.find((o) => o === value);
}
