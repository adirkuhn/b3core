import { vi } from 'vitest';

export type Sent = { method: string; path: string; body: unknown };

/** Replaces the network. Returns the requests that were sent. */
export function answerWith(status: number, body?: unknown): Sent[] {
	const sent: Sent[] = [];
	vi.stubGlobal('fetch', async (request: Request) => {
		const text = await request.text();
		const url = new URL(request.url);
		sent.push({
			method: request.method,
			path: url.pathname + url.search,
			body: text ? JSON.parse(text) : undefined
		});
		return body === undefined ? new Response(null, { status }) : Response.json(body, { status });
	});
	return sent;
}

export const problem = (status: number, code: string, errors?: { field: string; code: string }[]) => ({
	type: 'about:blank',
	title: 'Problem',
	status,
	code,
	request_id: 'r-1',
	errors
});
