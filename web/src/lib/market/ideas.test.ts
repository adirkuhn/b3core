import { describe, expect, it } from 'vitest';
import { engineStructures, isEngineStructure } from './ideas.ts';

describe('engine structures', () => {
	it('lists the structures of the engine, not one built by hand', () => {
		expect(engineStructures).toContain('iron_condor');
		expect(engineStructures).not.toContain('custom');
		expect(isEngineStructure('time_slide')).toBe(true);
		expect(isEngineStructure('custom')).toBe(false);
		expect(isEngineStructure('toString')).toBe(false);
		expect(isEngineStructure(null)).toBe(false);
	});
});
