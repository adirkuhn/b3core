import { describe, expect, it, vi } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import { api, ApiError, call } from './client';
import { i18n } from '#lib/i18n/i18n.svelte.ts';
import { describeError, messageFor } from './messages';

describe('call', () => {
	it('returns the data', async () => {
		const sent = answerWith(200, { items: [] });
		expect(await call(api.GET('/api/v1/admin/settings'))).toEqual({ items: [] });
		expect(sent).toEqual([{ method: 'GET', path: '/api/v1/admin/settings', body: undefined }]);
	});

	it('turns a problem into an ApiError', async () => {
		answerWith(400, problem(400, 'VALIDATION_FAILED', [{ field: 'value', code: 'INVALID_VALUE' }]));
		const error = await call(api.GET('/api/v1/session')).catch((e: unknown) => e);
		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({
			status: 400,
			code: 'VALIDATION_FAILED',
			fields: ['value'],
			requestId: 'r-1'
		});
	});

	it('reports an answer that is not from the API', async () => {
		vi.stubGlobal('fetch', async () => new Response('<h1>Bad gateway</h1>', { status: 502 }));
		await expect(call(api.GET('/api/v1/session'))).rejects.toMatchObject({
			status: 502,
			code: 'UNREACHABLE'
		});
	});

	it('reports a lost connection', async () => {
		vi.stubGlobal('fetch', async () => {
			throw new TypeError('failed to fetch');
		});
		await expect(call(api.GET('/api/v1/session'))).rejects.toMatchObject({
			status: 503,
			code: 'UNREACHABLE'
		});
	});
});

describe('messages', () => {
	it('explains known codes and hides unknown ones', () => {
		expect(messageFor('GOOGLE_NOT_LINKED')).toContain('Log in with your password');
		expect(messageFor('<b>x</b>')).not.toContain('<b>');
		expect(messageFor('constructor')).toBe(messageFor('anything'));
		expect(messageFor('idea.buy')).toBe(messageFor('anything'));
	});

	it('speaks Portuguese', () => {
		i18n.set('pt-BR');
		expect(messageFor('WRONG_PASSWORD')).toBe('A senha atual está errada.');
		expect(describeError(new ApiError(500, 'INTERNAL_ERROR', [], 'r-9'))).toBe(
			'Algo deu errado no servidor. Informe o ID de requisição r-9.'
		);
		i18n.set('en');
	});

	it('adds the request ID only to unexpected errors', () => {
		expect(describeError(new ApiError(500, 'INTERNAL_ERROR', [], 'r-9'))).toContain('r-9');
		expect(describeError(new ApiError(401, 'INVALID_CREDENTIALS', [], 'r-9'))).not.toContain('r-9');
	});
});
