import { error, redirect } from '@sveltejs/kit';
import { ApiError, call, type User } from './client';
import { api } from './client';
import { describeError, messageFor } from './messages';

/** Returns the logged in user, or null for an anonymous visitor. */
export async function findUser(fetch: typeof globalThis.fetch): Promise<User | null> {
	try {
		return await call(api.GET('/api/v1/session', { fetch }));
	} catch (e) {
		if (e instanceof ApiError && e.status === 401) return null;
		return showError(e);
	}
}

/**
 * Guards a page for convenience only. The API checks every request itself.
 */
export function requireUser(user: User | null): User {
	if (!user) redirect(303, '/login');
	return user;
}

export function requireAdmin(user: User): void {
	if (!user.platform_admin) error(403, messageFor('FORBIDDEN'));
}

/** Waits for the data of a page. Shows the login or the error page when it fails. */
export async function loaded<T>(request: Parameters<typeof call<T>>[0]): Promise<T> {
	try {
		return await call(request);
	} catch (e) {
		if (e instanceof ApiError && e.status === 401) redirect(303, '/login');
		return showError(e);
	}
}

/** Like loaded, but what does not exist, such as the statements of a fund, is undefined. */
export async function loadedIfFound<T>(request: Parameters<typeof call<T>>[0]): Promise<T | undefined> {
	try {
		return await call(request);
	} catch (e) {
		if (e instanceof ApiError && e.status === 404) return undefined;
		if (e instanceof ApiError && e.status === 401) redirect(303, '/login');
		return showError(e);
	}
}

function showError(e: unknown): never {
	error(e instanceof ApiError ? e.status : 500, describeError(e));
}
