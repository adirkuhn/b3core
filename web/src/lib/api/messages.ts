import { ApiError } from './client';

const messages = new Map([
	['INVALID_CREDENTIALS', 'The email or password is wrong.'],
	['TOO_MANY_ATTEMPTS', 'Too many attempts. Wait 15 minutes and try again.'],
	['NOT_AUTHENTICATED', 'Your session has ended. Log in again.'],
	['FORBIDDEN', 'You do not have the right to do this.'],
	['NOT_FOUND', 'This does not exist, or no longer does.'],
	['ALREADY_RESOLVED', 'Somebody has already retried or archived this. Reload the page to see its state.'],
	['ALREADY_QUEUED', 'This job is already queued or running for that day.'],
	['INVALID_JOB_DATE', 'The job cannot run for this day. Choose a past session, at most five years ago.'],
	[
		'ALREADY_DECIDED',
		'You have already executed or ignored this suggestion. Reload the page to see its state.'
	],
	['ALREADY_CLOSED', 'This trade is already closed. Reload the page to see its result.'],
	['WRONG_PASSWORD', 'The current password is wrong.'],
	['EMAIL_TAKEN', 'This email address already belongs to a user.'],
	['TOO_MANY_API_KEYS', 'You have 10 valid keys already. Revoke one first.'],
	['RATE_LIMITED', 'Too many requests. Wait a minute and try again.'],
	['SETUP_REFUSED', 'The setup token is wrong, or the platform is already set up.'],
	['VALIDATION_FAILED', 'The value is not valid. Check it and try again.'],
	['INVALID_PARAMETER', 'The address of this page is not valid. Go back and start again.'],
	['GOOGLE_NOT_CONFIGURED', 'Login with Google is not set up on this platform.'],
	['GOOGLE_REFUSED', 'Google did not confirm the login. Try again.'],
	[
		'GOOGLE_NOT_LINKED',
		'This Google account is not linked to a user. Log in with your password and link it on the account page.'
	],
	['GOOGLE_TAKEN', 'This Google account is already linked to another user.'],
	['UNREACHABLE', 'The server cannot be reached. Try again in a moment.']
]);

const unexpected = 'Something went wrong on the server.';

/** Explains an error code. The code may come from the address, so it is never shown. */
export function messageFor(code: string): string {
	return messages.get(code) ?? unexpected;
}

export function describeError(error: unknown): string {
	if (!(error instanceof ApiError)) return unexpected;
	const message = messages.get(error.code);
	if (message) return message;
	return error.requestId ? `${unexpected} Report it with request ID ${error.requestId}.` : unexpected;
}
