/** Options trade in lots of 100. */
export const lot = 100;

/** The most units, in whole lots, whose largest loss stays within the risk. */
export function fitUnits(risk: number, maxLoss: number | undefined): number {
	if (!(risk > 0) || maxLoss === undefined || !(maxLoss > 0)) return 0;
	// The small margin keeps 250 / 0.25 at 1000 despite floating point.
	return Math.floor(risk / maxLoss / lot + 1e-9) * lot;
}
