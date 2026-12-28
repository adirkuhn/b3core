import { expect, it } from 'vitest';
import { messages } from '#lib/i18n/messages.ts';
import spec from '../../../static/openapi.json';

it('names and explains every structure of the contract, in both languages', () => {
	const structures: string[] = spec.components.schemas.Structure.anyOf[0]?.enum ?? [];
	expect(structures).toContain('hexabox');
	for (const lang of [messages.en, messages.pt] as Record<string, string>[]) {
		for (const s of structures) {
			expect(lang[`structure.${s}`], s).toBeTruthy();
			expect(lang[`structure.${s}.help`], s).toBeTruthy();
		}
	}
});
