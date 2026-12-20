import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';
import { answerOf, routesOf, rowsOf, type Spec } from './spec.ts';

const spec = JSON.parse(readFileSync('static/openapi.json', 'utf8')) as Spec;
const routes = spec.tags.flatMap((tag) => routesOf(spec, tag.name));

it('contains what keys can use and nothing else', () => {
	const paths = routes.map((r) => `${r.method} ${r.path}`);
	expect(paths).toContain('GET /api/v1/assets');
	expect(paths).toContain('POST /api/v1/trades/{id}/close');
	expect(paths.filter((p) => /admin|session|api-keys|users|password|setup|google/.test(p))).toEqual([]);
	expect(Object.values(spec.paths).flatMap(Object.keys)).toHaveLength(routes.length);
});

it('describes nested fields with their limits', () => {
	const route = routes.find((r) => r.operation.operationId === 'listSuggestions')!;
	const rows = rowsOf(spec, answerOf(spec, route.operation).schema!);
	expect(rows[0]).toMatchObject({ name: 'items', depth: 0, required: true });
	expect(rows.find((r) => r.name === 'legs')?.depth).toBe(1);
	expect(rows.find((r) => r.name === 'strike')?.depth).toBe(2);
	expect(rows.find((r) => r.name === 'status')?.text).toContain('One of open, executed, ignored');
});

it('resolves every answer', () => {
	for (const { operation } of routes) {
		const { status, schema } = answerOf(spec, operation);
		expect(status === '204' || rowsOf(spec, schema!).length > 0, operation.operationId).toBe(true);
	}
});
