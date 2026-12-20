import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type Schemas = components['schemas'];
export type User = Schemas['CurrentUser'];

/** The only way to reach the API. Its types come from the OpenAPI contract. */
export const api = createClient<paths>({
	baseUrl: globalThis.location?.origin,
	// Looks up fetch for each request, so that tests can replace it.
	fetch: (request) => globalThis.fetch(request)
});

export class ApiError extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		readonly fields: string[] = [],
		readonly requestId = ''
	) {
		super(code);
	}
}

type Answer<T> = { data?: T; error?: unknown; response: Response };

/** Returns the data of an answer, or throws an ApiError. */
export async function call<T>(request: Promise<Answer<T>>): Promise<T> {
	let answer: Answer<T>;
	try {
		answer = await request;
	} catch {
		throw new ApiError(503, 'UNREACHABLE');
	}
	if (answer.response.ok) return answer.data as T;
	if (isProblem(answer.error)) {
		const { status, code, errors, request_id } = answer.error;
		throw new ApiError(status, code, errors?.map((e) => e.field) ?? [], request_id);
	}
	throw new ApiError(answer.response.status, 'UNREACHABLE');
}

function isProblem(error: unknown): error is Schemas['Problem'] {
	return typeof error === 'object' && error !== null && 'code' in error && 'status' in error;
}
