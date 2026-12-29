import { nextDelay, pollEvery } from './live';

/**
 * Reads again every 15 seconds, or at the pace asked, while the tab is
 * shown, waiting longer after each failure in a row, and at once when the tab
 * shows again. The function returned stops it.
 */
export function poll<T>(
	read: () => Promise<T>,
	apply: (value: T) => void,
	options: { now?: boolean; every?: number | (() => number) } = {}
): () => void {
	const every = () => (typeof options.every === 'function' ? options.every() : (options.every ?? pollEvery));
	let timer: ReturnType<typeof setTimeout> | undefined;
	let failures = 0;
	let stopped = false;
	const schedule = (wait: number) => {
		clearTimeout(timer);
		if (!stopped && document.visibilityState === 'visible') timer = setTimeout(tick, wait);
	};
	const tick = async () => {
		try {
			const value = await read();
			if (stopped) return;
			apply(value);
			failures = 0;
		} catch {
			failures++;
		}
		schedule(nextDelay(failures, every()));
	};
	const shown = () => {
		if (document.visibilityState === 'visible') schedule(0);
		else clearTimeout(timer);
	};
	document.addEventListener('visibilitychange', shown);
	schedule(options.now ? 0 : nextDelay(0, every()));
	return () => {
		stopped = true;
		clearTimeout(timer);
		document.removeEventListener('visibilitychange', shown);
	};
}
