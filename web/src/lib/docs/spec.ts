import { t } from '#lib/i18n/i18n.svelte.ts';

export type Schema = {
	$ref?: string;
	type?: string;
	format?: string;
	description?: string;
	enum?: string[];
	pattern?: string;
	minimum?: number;
	maximum?: number;
	minLength?: number;
	maxLength?: number;
	maxItems?: number;
	default?: unknown;
	required?: string[];
	properties?: Record<string, Schema>;
	items?: Schema;
};
type Body = { content?: Record<string, { schema: Schema }> };
type Referable<T> = T & { $ref?: string };
export type Parameter = {
	name: string;
	in: string;
	required?: boolean;
	description?: string;
	schema: Schema;
};
export type Operation = {
	tags: string[];
	operationId: string;
	summary: string;
	description?: string;
	parameters?: Referable<Parameter>[];
	requestBody?: Body;
	responses: Record<string, Referable<Body & { description?: string }>>;
};
export type Spec = {
	info: { version: string };
	tags: { name: string; description: string }[];
	paths: Record<string, Record<string, Operation>>;
	components: Record<string, Record<string, unknown>>;
};

export function resolve<T extends { $ref?: string }>(spec: Spec, node: T): T {
	if (!node.$ref) return node;
	const [, , kind = '', name = ''] = node.$ref.split('/');
	const found = spec.components[kind]?.[name] as T;
	// A description next to the reference is more specific.
	return { ...resolve(spec, found), ...node, $ref: undefined };
}

export type Row = { name: string; depth: number; type: string; required: boolean; text: string };

/** Lists the fields of an object, each followed by its own fields. */
export function rowsOf(spec: Spec, schema: Schema, depth = 0): Row[] {
	const object = resolve(spec, schema);
	if (object.type === 'array' && object.items) return rowsOf(spec, object.items, depth);
	return Object.entries(object.properties ?? {}).flatMap(([name, property]) => [
		{
			name,
			depth,
			type: typeOf(spec, property),
			required: object.required?.includes(name) ?? false,
			text: limitsOf(resolve(spec, property))
		},
		...rowsOf(spec, property, depth + 1)
	]);
}

export function typeOf(spec: Spec, schema: Schema): string {
	const found = resolve(spec, schema);
	if (found.type === 'array' && found.items) return t('docs.list_of', { type: typeOf(spec, found.items) });
	return found.format ?? found.type ?? 'any';
}

export function limitsOf(schema: Schema): string {
	const parts = [schema.description];
	if (schema.enum) parts.push(t('docs.one_of', { values: schema.enum.join(', ') }));
	if (schema.minimum !== undefined && schema.maximum !== undefined)
		parts.push(t('docs.from_to', { min: schema.minimum, max: schema.maximum }));
	else if (schema.minimum !== undefined) parts.push(t('docs.at_least', { min: schema.minimum }));
	if (schema.maxLength !== undefined) parts.push(t('docs.at_most_chars', { max: schema.maxLength }));
	if (schema.default !== undefined) parts.push(t('docs.by_default', { value: String(schema.default) }));
	return parts.filter(Boolean).join('. ');
}

export type Route = { method: string; path: string; operation: Operation };

/** Returns the operations of a tag in the order of the contract. */
export function routesOf(spec: Spec, tag: string): Route[] {
	return Object.entries(spec.paths).flatMap(([path, item]) =>
		Object.entries(item)
			.filter(([, operation]) => operation.tags.includes(tag))
			.map(([method, operation]) => ({ method: method.toUpperCase(), path, operation }))
	);
}

/** Returns the schema of the body of a successful answer, if it has one. */
export function answerOf(spec: Spec, operation: Operation): { status: string; schema?: Schema } {
	const [status, response] = Object.entries(operation.responses).find(([code]) => code.startsWith('2'))!;
	const schema = resolve(spec, response).content?.['application/json']?.schema;
	return schema ? { status, schema } : { status };
}
