import { t } from '#lib/i18n/i18n.svelte.ts';
import { ApiError } from './client';

// Only these codes have a text; any other is unexpected.
const known = new Set([
	'INVALID_CREDENTIALS',
	'TOO_MANY_ATTEMPTS',
	'NOT_AUTHENTICATED',
	'FORBIDDEN',
	'NOT_FOUND',
	'ALREADY_RESOLVED',
	'ALREADY_QUEUED',
	'INVALID_JOB_DATE',
	'ALREADY_DECIDED',
	'ALREADY_CLOSED',
	'CLOSED_BY_LEG',
	'LEG_OPEN',
	'NO_LATER_SESSIONS',
	'UNKNOWN_FILE',
	'FILE_TOO_BIG',
	'ALREADY_IMPORTED',
	'TOO_MANY_IMPORTS',
	'WRONG_PASSWORD',
	'EMAIL_TAKEN',
	'TOO_MANY_API_KEYS',
	'RATE_LIMITED',
	'SETUP_REFUSED',
	'VALIDATION_FAILED',
	'INVALID_PARAMETER',
	'GOOGLE_NOT_CONFIGURED',
	'GOOGLE_REFUSED',
	'GOOGLE_NOT_LINKED',
	'GOOGLE_TAKEN',
	'UNREACHABLE',
	'TOO_LITTLE_HISTORY',
	'TOO_MANY_STRATEGIES',
	'TOO_MANY_CUSTOM_STRATEGIES',
	'BUILT_IN_STRATEGY',
	'WATCHLIST_FULL',
	'STOP_REQUIRED',
	'NOT_MANAGED',
	'REALTIME_KEY',
	'REALTIME_KEY_REQUIRED',
	'INVALID_BARS',
	'INVALID_QUOTES',
	'SERVICE_BUSY',
	'NO_LIVE_QUOTE',
	'NO_LIVE_IDEAS',
	'OUTDATED_PRICES',
	'INVALID_LEGS',
	'TELEGRAM_NOT_CONFIGURED'
]);

const text = (code: string) => (known.has(code) ? t(`error.${code}` as Parameters<typeof t>[0]) : undefined);

/** Explains an error code. The code may come from the address, so it is never shown. */
export function messageFor(code: string): string {
	return text(code) ?? t('error.unexpected');
}

export function describeError(error: unknown): string {
	if (!(error instanceof ApiError)) return t('error.unexpected');
	const message = text(error.code);
	if (message) return message;
	return error.requestId ? t('error.request_id', { id: error.requestId }) : t('error.unexpected');
}
