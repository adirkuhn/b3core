import { describe, expect, it } from 'vitest';
import { fitUnits } from './sizing.ts';

describe('fitUnits', () => {
	it('fits whole lots of 100 within the risk', () => {
		expect(fitUnits(100, 0.25)).toBe(400);
		expect(fitUnits(250, 0.24)).toBe(1000);
		expect(fitUnits(99.99, 0.25)).toBe(300);
	});
	it('fits nothing below one lot or without a limit', () => {
		expect(fitUnits(10, 0.25)).toBe(0);
		expect(fitUnits(100, undefined)).toBe(0);
		expect(fitUnits(100, 0)).toBe(0);
		expect(fitUnits(Number.NaN, 0.25)).toBe(0);
	});
});
