import type { Schemas } from '#lib/api/client.ts';

export type GammaPlace = 'between' | 'above_call' | 'below_put';

/** Where the price stands against the walls of open options. */
export function gammaPlace(levels: Schemas['GammaLevels'], price: number): GammaPlace {
	if (price > levels.call_wall) return 'above_call';
	if (price < levels.put_wall) return 'below_put';
	return 'between';
}
