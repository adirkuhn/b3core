import type { operations } from '#lib/api/schema.d.ts';

type SignalQuery = NonNullable<operations['listSignals']['parameters']['query']>;

const directions = ['bullish', 'bearish'] as const;
const statuses = ['pending', 'confirmed'] as const;
export const setups = [
	'rsi_early_breakout',
	'rsi_divergence',
	'false_breakout',
	'bollinger_reentry'
] as const;
const share = /^[A-Z][A-Z0-9]{3}[0-9]{1,2}$/;

/** The filters of the list of signals, from the address of the page. */
export function signalQuery(params: URLSearchParams): SignalQuery {
	const query: SignalQuery = {};
	const direction = params.get('direction');
	const status = params.get('status');
	const cursor = params.get('cursor');
	const setup = params.get('setup');
	if (setups.some((s) => s === setup)) query.setup = setup as SignalQuery['setup'];
	if (directions.some((d) => d === direction)) query.direction = direction as SignalQuery['direction'];
	if (statuses.some((s) => s === status)) query.status = status as SignalQuery['status'];
	if (cursor) query.cursor = cursor;
	return query;
}

/** Reads the tickers a user typed, without repeats, and what is not a share. */
export function parseTickers(text: string): { tickers: string[]; invalid: string[] } {
	const words = text
		.toUpperCase()
		.split(/[\s,;]+/)
		.filter(Boolean);
	const tickers: string[] = [];
	const invalid: string[] = [];
	for (const w of words) {
		const into = share.test(w) ? tickers : invalid;
		if (!into.includes(w)) into.push(w);
	}
	return { tickers, invalid };
}

/** The link to the bot opens only Telegram. */
export function isTelegramLink(url: string): boolean {
	try {
		const u = new URL(url);
		return u.protocol === 'https:' && u.hostname === 't.me';
	} catch {
		return false;
	}
}
