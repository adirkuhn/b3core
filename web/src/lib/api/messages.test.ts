import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { expect, it } from 'vitest';
import { t } from '#lib/i18n/i18n.svelte.ts';
import { messageFor } from './messages';

// The codes of the errors of the domain, as the API maps them.
const problems = readFileSync(resolve(process.cwd(), '../infrastructure/http/problem.go'), 'utf8');
const codes = [...problems.matchAll(/^\s*\{[\w.]+, http\.Status\w+, "([A-Z_]+)"/gm)].map((m) => m[1] ?? '');

it('reads the codes of the API', () => {
	expect(codes).toContain('OUTDATED_PRICES');
	expect(codes.length).toBeGreaterThan(20);
});

it('explains every code of an error of the domain', () => {
	const unexplained = codes.filter((code) => messageFor(code) === t('error.unexpected'));
	expect(unexplained).toEqual([]);
});
