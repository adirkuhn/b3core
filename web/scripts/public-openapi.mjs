// Writes the part of the contract that API keys can use to static/openapi.json.
// With --check it only compares, and fails when the file is stale.
import { readFileSync, writeFileSync } from 'node:fs';
import yaml from 'js-yaml';

const target = new URL('../static/openapi.json', import.meta.url);
const contract = yaml.load(readFileSync(new URL('../../api/openapi.yaml', import.meta.url), 'utf8'));
const methods = ['get', 'put', 'post', 'delete', 'patch'];

const paths = {};
for (const [path, item] of Object.entries(contract.paths)) {
	const open = Object.entries(item).filter(
		([method, operation]) => methods.includes(method) && operation.security?.some((way) => 'apiKey' in way)
	);
	if (open.length)
		paths[path] = Object.fromEntries(
			open.map(([method, o]) => [method, { ...o, security: [{ apiKey: [] }] }])
		);
}

const components = { securitySchemes: { apiKey: contract.components.securitySchemes.apiKey } };
function collect(node) {
	if (typeof node !== 'object' || node === null) return;
	if (typeof node.$ref === 'string') {
		const [, , kind, name] = node.$ref.split('/');
		if (components[kind]?.[name]) return;
		(components[kind] ??= {})[name] = contract.components[kind][name];
		return collect(components[kind][name]);
	}
	Object.values(node).forEach(collect);
}
collect(paths);

const used = new Set(Object.values(paths).flatMap((item) => Object.values(item).flatMap((o) => o.tags)));
const { openapi, info, tags } = contract;
const text = `${JSON.stringify({ openapi, info, servers: [{ url: '/' }], tags: tags.filter((t) => used.has(t.name)), paths, components }, null, '\t')}\n`;

if (!process.argv.includes('--check')) writeFileSync(target, text);
else if (readFileSync(target, 'utf8') !== text) {
	console.error('static/openapi.json is stale. Run npm run generate.');
	process.exit(1);
}
