import { expect, it } from 'vitest';
import { answerWith, problem } from '#lib/testing.ts';
import { api } from './client';
import { findUser, loaded, loadedIfFound, requireAdmin, requireUser } from './load';

const user = {
	id: 'u',
	uri: 'urn:b3lab:user:u',
	tenant_id: 't',
	email: 'ana@example.com',
	role: 'owner' as const,
	platform_admin: false
};

it('finds the current user or nobody', async () => {
	answerWith(200, user);
	expect(await findUser(fetch)).toEqual(user);
	answerWith(401, problem(401, 'NOT_AUTHENTICATED'));
	expect(await findUser(fetch)).toBeNull();
});

it('sends anonymous visitors to the login', () => {
	expect(() => requireUser(null)).toThrow(expect.objectContaining({ status: 303, location: '/login' }));
	expect(requireUser(user)).toBe(user);
});

it('shows the console to platform admins only', () => {
	expect(() => requireAdmin(user)).toThrow(expect.objectContaining({ status: 403 }));
	expect(() => requireAdmin({ ...user, platform_admin: true })).not.toThrow();
});

it('sends the user to the login when the session has ended', async () => {
	answerWith(401, problem(401, 'NOT_AUTHENTICATED'));
	await expect(loaded(api.GET('/api/v1/admin/outbox'))).rejects.toMatchObject({
		status: 303,
		location: '/login'
	});
});

it('shows other errors on the error page', async () => {
	answerWith(404, problem(404, 'NOT_FOUND'));
	await expect(loaded(api.GET('/api/v1/admin/outbox'))).rejects.toMatchObject({ status: 404 });
});

it('leaves out what does not exist when it is optional', async () => {
	answerWith(404, problem(404, 'NOT_FOUND'));
	expect(await loadedIfFound(api.GET('/api/v1/admin/outbox'))).toBeUndefined();
	answerWith(500, problem(500, 'INTERNAL'));
	await expect(loadedIfFound(api.GET('/api/v1/admin/outbox'))).rejects.toMatchObject({ status: 500 });
});
