import type { Schemas } from '#lib/api/client.ts';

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
	protected_short_call: true
};

/** The structures the engine suggests, in the order of the contract. */
export const engineStructures = Object.keys(listed) as EngineStructure[];

/** isEngineStructure tells whether a query value names one of them. */
export function isEngineStructure(value: string | null): value is EngineStructure {
	return value !== null && Object.hasOwn(listed, value);
}
